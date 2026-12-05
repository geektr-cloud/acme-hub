// Package acmehub is a small, standard-library-only client for acme-hub's
// certificate issue endpoint.
//
// The only operation is Client.Issue, which performs a JSON
// POST /pki/v1/certificates/issue and returns validated Certificate Material.
// The package owns ACMEHub DSN parsing, encoding and redaction, endpoint policy,
// the dedicated proxy, redirect refusal, bounded HTTP/error handling,
// certificate validation and Cache-Control max-age parsing. DSNFromEnv reads
// ACMEHUB_DSN, and the DSN parser recognizes the test-only
// ACMEHUB_DEBUG_INSECURE_HTTP_DSN exception; New and Client.Issue do not read
// environment variables. The package does not retry, renew, cache, stream SSE or
// consume the list/lookup endpoints; those decisions belong to each consumer.
package acmehub

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// DefaultTimeout bounds a single issue request when Config.Timeout is zero.
// Cold issuance includes DNS-01 propagation and CA validation and can exceed
// 60s.
const DefaultTimeout = 120 * time.Second

// maxResponseBytes bounds the issue response body. A response larger than this
// fails with ErrResponseTooLarge.
const maxResponseBytes = 1 << 20

// issuePath is appended to the normalized endpoint base path.
const issuePath = "/pki/v1/certificates/issue"

// Config configures a Client. The zero value is usable: HTTPS-only, the default
// transport with its environment proxy behavior, and DefaultTimeout.
type Config struct {
	// Timeout bounds each issue request. Zero selects DefaultTimeout. Negative
	// values are rejected.
	Timeout time.Duration

	// Proxy is an optional dedicated proxy for every request. Supported schemes
	// are http, https and socks5. When nil, the transport keeps its default
	// proxy behavior (http.ProxyFromEnvironment). Proxy cannot be combined with
	// AllowInsecureLoopbackHTTP or HTTPClient.
	Proxy *url.URL

	// AllowInsecureLoopbackHTTP permits http:// endpoints, but only when the
	// host is exactly "localhost" or a loopback IP literal (127.0.0.0/8 or
	// ::1). It never permits plain HTTP to other hosts and cannot be combined
	// with Proxy.
	AllowInsecureLoopbackHTTP bool

	// HTTPClient is an optional caller-supplied client, intended for tests
	// that need custom TLS roots or transports. Its Transport (including any
	// TLS configuration) is preserved by cloning. Redirects and the configured
	// timeout are always enforced on the clone; the caller's client is not
	// mutated. HTTPClient cannot be combined with Proxy.
	HTTPClient *http.Client
}

// Client issues certificates through acme-hub. It is safe for concurrent use
// and holds only immutable policy and an HTTP client.
type Client struct {
	httpClient                *http.Client
	allowInsecureLoopbackHTTP bool
}

// New validates cfg and returns a Client. Invalid proxies, negative timeouts
// and conflicting configuration fail here rather than on the first Issue call.
func New(cfg Config) (*Client, error) {
	timeout := cfg.Timeout
	if timeout < 0 {
		return nil, fmt.Errorf("acmehub: negative timeout %s", timeout)
	}
	if timeout == 0 {
		timeout = DefaultTimeout
	}
	if cfg.AllowInsecureLoopbackHTTP && cfg.Proxy != nil {
		return nil, errors.New("acmehub: AllowInsecureLoopbackHTTP cannot be combined with a proxy")
	}
	if cfg.Proxy != nil {
		if err := validateProxy(cfg.Proxy); err != nil {
			return nil, err
		}
		if cfg.HTTPClient != nil {
			return nil, errors.New("acmehub: Proxy and HTTPClient are mutually exclusive")
		}
	}

	var httpClient *http.Client
	if cfg.HTTPClient != nil {
		// Copy the caller's client so policy changes never leak back.
		clone := *cfg.HTTPClient
		clone.Timeout = timeout
		clone.CheckRedirect = refuseRedirect
		clone.Transport = cloneTransport(cfg.HTTPClient.Transport)
		httpClient = &clone
	} else {
		transport, ok := cloneTransport(http.DefaultTransport).(*http.Transport)
		if !ok {
			return nil, errors.New("acmehub: default transport is not an *http.Transport")
		}
		if cfg.Proxy != nil {
			transport.Proxy = http.ProxyURL(cfg.Proxy)
		}
		httpClient = &http.Client{
			Timeout:       timeout,
			Transport:     transport,
			CheckRedirect: refuseRedirect,
		}
	}

	return &Client{
		httpClient:                httpClient,
		allowInsecureLoopbackHTTP: cfg.AllowInsecureLoopbackHTTP,
	}, nil
}

// Issue requests certificate material for domains from the acme-hub instance at
// endpoint. The request carries ctx for cancellation and deadlines; Issue never
// substitutes a background context. token is sent as a Bearer credential and is
// never included in returned errors.
//
// domains must be non-empty and every entry must be non-blank. Both normal DNS
// names and exact wildcard requests such as "*.example.com" are accepted.
//
// The returned Certificate preserves the raw material from the response and
// contains metadata parsed from the actual leaf certificate. Every requested
// domain must be covered by that leaf.
func (c *Client) Issue(ctx context.Context, endpoint, token string, domains []string) (*Certificate, error) {
	if ctx == nil {
		return nil, errors.New("acmehub: nil context")
	}
	if strings.TrimSpace(token) == "" {
		return nil, errors.New("acmehub: empty token")
	}
	if len(domains) == 0 {
		return nil, errors.New("acmehub: no domains requested")
	}
	for _, domain := range domains {
		if strings.TrimSpace(domain) == "" {
			return nil, errors.New("acmehub: empty domain requested")
		}
	}

	base, err := ParseEndpoint(endpoint, c.allowInsecureLoopbackHTTP)
	if err != nil {
		return nil, err
	}
	issueURL := *base
	issueURL.Path += issuePath

	payload, err := json.Marshal(struct {
		Domains []string `json:"domains"`
	}{Domains: domains})
	if err != nil {
		return nil, fmt.Errorf("acmehub: encode request: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, issueURL.String(), bytes.NewReader(payload))
	if err != nil {
		return nil, fmt.Errorf("acmehub: build request: %w", err)
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("acmehub: issue request: %w", err)
	}
	defer resp.Body.Close()

	body, err := readBounded(resp.Body)
	if err != nil {
		return nil, err
	}

	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		return nil, newAPIError(resp.StatusCode, body, token)
	}

	return decodeCertificate(body, resp.Header.Get("Cache-Control"), domains)
}

// readBounded reads at most maxResponseBytes and reports overflow explicitly.
func readBounded(r io.Reader) ([]byte, error) {
	body, err := io.ReadAll(io.LimitReader(r, maxResponseBytes+1))
	if err != nil {
		return nil, fmt.Errorf("acmehub: read response: %w", err)
	}
	if len(body) > maxResponseBytes {
		return nil, fmt.Errorf("%w: limit is %d bytes", ErrResponseTooLarge, maxResponseBytes)
	}
	return body, nil
}

// refuseRedirect is installed on every client. It deliberately returns a real
// error rather than http.ErrUseLastResponse so a redirect can never be
// mistaken for a successful response, even on the same origin.
func refuseRedirect(req *http.Request, _ []*http.Request) error {
	return fmt.Errorf("%w: refusing to follow %s %s", ErrRedirectBlocked, req.Method, req.URL.Redacted())
}

// cloneTransport preserves the supplied transport (including TLS settings and
// default proxy behavior) without mutating it. A nil transport uses a clone of
// http.DefaultTransport. A custom RoundTripper is reused as-is; it is owned by
// the caller and must be safe for concurrent use, like any http.RoundTripper.
func cloneTransport(rt http.RoundTripper) http.RoundTripper {
	if rt == nil {
		rt = http.DefaultTransport
	}
	if transport, ok := rt.(*http.Transport); ok {
		return transport.Clone()
	}
	return rt
}

// validateProxy enforces the supported proxy schemes and a non-empty host.
func validateProxy(proxy *url.URL) error {
	switch proxy.Scheme {
	case "http", "https", "socks5":
	default:
		return fmt.Errorf("acmehub: unsupported proxy scheme %q (want http, https or socks5)", proxy.Scheme)
	}
	if proxy.Host == "" || proxy.Hostname() == "" {
		return errors.New("acmehub: proxy is missing a host")
	}
	return nil
}

// newAPIError classifies a non-2xx response. Structured {status,error} bodies
// are preferred; anything else becomes a truncated, redacted summary.
func newAPIError(status int, body []byte, token string) error {
	message := ""
	var structured struct {
		Status int    `json:"status"`
		Error  string `json:"error"`
	}
	if json.Unmarshal(body, &structured) == nil {
		message = strings.TrimSpace(structured.Error)
	}
	if message == "" {
		message = summarize(body)
	}
	if token != "" {
		message = strings.ReplaceAll(message, token, "[REDACTED]")
	}
	if message == "" {
		message = http.StatusText(status)
	}
	return &APIError{StatusCode: status, Message: message}
}

// summarize trims a response body for inclusion in an error message.
func summarize(body []byte) string {
	text := strings.TrimSpace(string(body))
	const maxRunes = 512
	runes := []rune(text)
	if len(runes) > maxRunes {
		return string(runes[:maxRunes]) + "..."
	}
	return text
}
