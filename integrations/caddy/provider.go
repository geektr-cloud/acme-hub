package acmehub

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"fmt"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/caddyserver/caddy/v2"
	"github.com/caddyserver/caddy/v2/caddyconfig/caddyfile"
	"github.com/caddyserver/caddy/v2/modules/caddytls"
	"github.com/caddyserver/certmagic"

	sdk "github.com/geektr-cloud/acme-hub/integrations/acmehub-sdk"
)

func init() {
	caddy.RegisterModule(AcmeHubProvider{})
}

type AcmeHubProvider struct {
	Profile  string `json:"profile,omitempty"`
	DSN      string `json:"dsn,omitempty"`
	Endpoint string `json:"endpoint,omitempty"`
	Token    string `json:"token,omitempty"`

	dsnSet    bool              `json:"-"`
	cfg       ProfileConfig     `json:"-"`
	cache     *certCache        `json:"-"`
	wildcards map[string]string `json:"-"` // suffix → wildcard domain, e.g. ".acmehub.anitya.cn" → "*.acmehub.anitya.cn"
	client    *sdk.Client       `json:"-"`
}

func (p *AcmeHubProvider) UnmarshalJSON(data []byte) error {
	// The alias keeps the normal field decoding without recursing into this
	// method. A raw key map additionally distinguishes an absent DSN from an
	// explicitly empty one, which must not fall through to profile config.
	type providerAlias AcmeHubProvider
	if err := json.Unmarshal(data, (*providerAlias)(p)); err != nil {
		return err
	}

	var fields map[string]json.RawMessage
	if err := json.Unmarshal(data, &fields); err != nil {
		return err
	}
	p.dsnSet = false
	for key := range fields {
		if strings.EqualFold(key, "dsn") {
			p.dsnSet = true
			break
		}
	}
	return nil
}

func (AcmeHubProvider) CaddyModule() caddy.ModuleInfo {
	return caddy.ModuleInfo{
		ID:  "tls.get_certificate.acmehub",
		New: func() caddy.Module { return new(AcmeHubProvider) },
	}
}

func (p *AcmeHubProvider) Provision(ctx caddy.Context) error {
	if err := p.resolveCredentials(); err != nil {
		return err
	}

	client, err := newSDKClient()
	if err != nil {
		return err
	}
	p.client = client
	p.cache = newCertCache()
	p.wildcards = make(map[string]string)
	p.detectWildcards(ctx)
	return nil
}

func (p *AcmeHubProvider) resolveCredentials() error {
	if p.DSN != "" || p.dsnSet {
		cfg, err := expandProfileConfig(ProfileConfig{
			DSN:      p.DSN,
			Endpoint: p.Endpoint,
			Token:    p.Token,
			dsnSet:   true,
		})
		if err != nil {
			return err
		}
		p.cfg = cfg
	} else if p.Endpoint != "" && p.Token != "" {
		p.cfg = ProfileConfig{Endpoint: p.Endpoint, Token: p.Token}
	} else if p.Endpoint != "" || p.Token != "" {
		return fmt.Errorf("acmehub: endpoint and token must both be set or both be empty")
	} else {
		profile := p.Profile
		if profile == "" {
			profile = "default"
		}
		cfg, err := resolveProfile(profile)
		if err != nil {
			return err
		}
		p.cfg = cfg
	}
	return nil
}

// newSDKClient builds the single reusable SDK client for this provider. It
// reads the consumer-side transport policy from the environment; the SDK
// validates proxy schemes/host and their mutual exclusion with the insecure
// loopback exception.
func newSDKClient() (*sdk.Client, error) {
	proxy, err := parseProxy(os.Getenv("ACME_HUB_PROXY"))
	if err != nil {
		return nil, err
	}
	allowInsecure, err := parseEnvBool("ACME_HUB_ALLOW_INSECURE_LOOPBACK_HTTP", os.Getenv("ACME_HUB_ALLOW_INSECURE_LOOPBACK_HTTP"))
	if err != nil {
		return nil, err
	}
	client, err := sdk.New(sdk.Config{
		Timeout:                   sdk.DefaultTimeout,
		Proxy:                     proxy,
		AllowInsecureLoopbackHTTP: allowInsecure,
	})
	if err != nil {
		return nil, fmt.Errorf("acmehub: %w", err)
	}
	return client, nil
}

func (p *AcmeHubProvider) detectWildcards(ctx caddy.Context) {
	tlsApp, err := ctx.App("tls")
	if err != nil {
		return
	}
	app, ok := tlsApp.(*caddytls.TLS)
	if !ok || app == nil || app.Automation == nil {
		return
	}
	for _, policy := range app.Automation.Policies {
		for _, subj := range policy.SubjectsRaw {
			if strings.HasPrefix(subj, "*.") {
				suffix := "." + strings.TrimPrefix(subj, "*.")
				p.wildcards[suffix] = subj
			}
		}
	}
}

func (p *AcmeHubProvider) resolveDomain(sni string) string {
	for suffix, wildcard := range p.wildcards {
		if !strings.HasSuffix(sni, suffix) {
			continue
		}
		prefix := strings.TrimSuffix(sni, suffix)
		if prefix != "" && !strings.Contains(prefix, ".") {
			return wildcard
		}
	}
	return sni
}

func (p *AcmeHubProvider) GetCertificate(ctx context.Context, hello *tls.ClientHelloInfo) (*tls.Certificate, error) {
	name := hello.ServerName
	if name == "" {
		return nil, fmt.Errorf("acmehub: empty SNI")
	}

	if cert, ok := p.cache.Get(name); ok {
		return cert, nil
	}

	cert, maxAge, err := p.fetchCert(ctx, p.resolveDomain(name))
	if err != nil {
		return nil, err
	}

	p.cache.Set(name, cert, maxAge)
	return cert, nil
}

// fetchCert adapts one TLS handshake to an SDK issue call. All endpoint,
// transport, response validation and cache metadata parsing live in the SDK;
// this method only supplies the context and domain, converts the returned
// material into a tls.Certificate and reports it.
func (p *AcmeHubProvider) fetchCert(ctx context.Context, domain string) (*tls.Certificate, time.Duration, error) {
	client := p.client
	if client == nil {
		var err error
		client, err = sdk.New(sdk.Config{Timeout: sdk.DefaultTimeout})
		if err != nil {
			return nil, 0, fmt.Errorf("acmehub: %w", err)
		}
	}

	material, err := client.Issue(ctx, p.cfg.Endpoint, p.cfg.Token, []string{domain})
	if err != nil {
		return nil, 0, err
	}

	tlsCert, err := tls.X509KeyPair([]byte(material.Fullchain), []byte(material.PrivateKey))
	if err != nil {
		return nil, 0, fmt.Errorf("acmehub: x509 key pair: %w", err)
	}

	fmt.Printf("acmehub: fetched certificate for %s | SANs: %v | notAfter: %s\n",
		material.CommonName, material.SANs, material.NotAfter.UTC().Format(time.RFC3339))

	return &tlsCert, material.MaxAge, nil
}

// parseProxy parses ACME_HUB_PROXY into a dedicated proxy URL. An empty value
// disables the proxy. Scheme and host support are validated by the SDK.
func parseProxy(raw string) (*url.URL, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil, nil
	}
	u, err := url.Parse(raw)
	if err != nil {
		return nil, fmt.Errorf("acmehub: parse ACME_HUB_PROXY: %w", err)
	}
	return u, nil
}

// parseEnvBool parses a boolean environment variable. An empty value is false;
// any value that is not a valid boolean is an error so a typo can never
// silently disable a security-relevant exception.
func parseEnvBool(name, raw string) (bool, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return false, nil
	}
	v, err := strconv.ParseBool(raw)
	if err != nil {
		return false, fmt.Errorf("acmehub: %s: parse %q as boolean: %w", name, raw, err)
	}
	return v, nil
}

var (
	_ certmagic.Manager     = (*AcmeHubProvider)(nil)
	_ caddy.Provisioner     = (*AcmeHubProvider)(nil)
	_ caddyfile.Unmarshaler = (*AcmeHubProvider)(nil)
)
