package cmd

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/spf13/viper"

	acmehub "github.com/geektr-cloud/acme-hub/integrations/acmehub-sdk"
)

const (
	testConsumerID = "0198f0e5-7c6d-7f2a-8b3c-4d5e6f708192"
	testToken      = "s3cr3t"
	testDSN        = "acmehub://" + testConsumerID + ":" + testToken + "@acme.geektr.cloud"
)

// resetViper gives each test a clean global viper so loadConfig reads only what
// the test sets.
func resetViper(t *testing.T, values map[string]string) {
	t.Helper()
	viper.Reset()
	t.Cleanup(viper.Reset)
	t.Setenv("ACMEHUB_DSN", "")
	t.Setenv("ACMEHUB_ENDPOINT", "")
	t.Setenv("ACMEHUB_TOKEN", "")
	t.Setenv("ACMEHUB_DEBUG_INSECURE_HTTP_DSN", "")
	t.Setenv("ACME_HUB_PROXY", "")
	t.Setenv("ACME_HUB_ALLOW_INSECURE_LOOPBACK_HTTP", "")
	for key, value := range values {
		viper.Set(key, value)
	}
}

func TestParseEnvBool(t *testing.T) {
	tests := []struct {
		name    string
		raw     string
		want    bool
		wantErr bool
	}{
		{name: "empty is false", raw: ""},
		{name: "whitespace is false", raw: "  "},
		{name: "one", raw: "1", want: true},
		{name: "true", raw: "true", want: true},
		{name: "TRUE", raw: "TRUE", want: true},
		{name: "zero", raw: "0"},
		{name: "false", raw: "false"},
		{name: "invalid", raw: "yes", wantErr: true},
		{name: "garbage", raw: "maybe", wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := parseEnvBool("ACME_HUB_ALLOW_INSECURE_LOOPBACK_HTTP", tt.raw)
			if (err != nil) != tt.wantErr {
				t.Fatalf("parseEnvBool(%q) error = %v, wantErr %v", tt.raw, err, tt.wantErr)
			}
			if tt.wantErr {
				return
			}
			if got != tt.want {
				t.Errorf("parseEnvBool(%q) = %v, want %v", tt.raw, got, tt.want)
			}
		})
	}
}

func TestParseProxyEmptyDisablesProxy(t *testing.T) {
	proxy, err := parseProxy("")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if proxy != nil {
		t.Fatalf("proxy = %v, want nil", proxy)
	}
}

func TestLoadConfigBuildsReusableClient(t *testing.T) {
	resetViper(t, map[string]string{
		"endpoint": "https://acme.geektr.cloud/",
		"token":    "consumer-token",
		"domains":  "example.com, *.example.com",
	})
	t.Setenv("ACME_HUB_PROXY", "")
	t.Setenv("ACME_HUB_ALLOW_INSECURE_LOOPBACK_HTTP", "")

	cfg, err := loadConfig()
	if err != nil {
		t.Fatalf("loadConfig: %v", err)
	}
	if cfg.Client == nil {
		t.Fatal("Client is nil")
	}
	if cfg.Endpoint != "https://acme.geektr.cloud" {
		t.Errorf("Endpoint = %q, want trailing slash trimmed", cfg.Endpoint)
	}
	if cfg.Token != "consumer-token" {
		t.Errorf("Token = %q", cfg.Token)
	}
	if len(cfg.Domains) != 2 {
		t.Errorf("Domains = %v, want 2 entries", cfg.Domains)
	}
	if cfg.Proxy != nil {
		t.Errorf("Proxy = %v, want nil", cfg.Proxy)
	}
}

func TestLoadConfigPropagatesProxy(t *testing.T) {
	resetViper(t, map[string]string{"endpoint": "https://acme.geektr.cloud", "token": "t"})
	t.Setenv("ACME_HUB_PROXY", "socks5://proxy.example:1080")
	t.Setenv("ACME_HUB_ALLOW_INSECURE_LOOPBACK_HTTP", "")

	cfg, err := loadConfig()
	if err != nil {
		t.Fatalf("loadConfig: %v", err)
	}
	if cfg.Proxy == nil || cfg.Proxy.String() != "socks5://proxy.example:1080" {
		t.Fatalf("Proxy = %v, want socks5://proxy.example:1080", cfg.Proxy)
	}
	if cfg.Client == nil {
		t.Fatal("Client is nil")
	}
}

func TestLoadConfigRejectsUnsupportedProxyScheme(t *testing.T) {
	resetViper(t, map[string]string{"endpoint": "https://acme.geektr.cloud", "token": "t"})
	t.Setenv("ACME_HUB_PROXY", "ftp://proxy.example:2121")
	t.Setenv("ACME_HUB_ALLOW_INSECURE_LOOPBACK_HTTP", "")

	if _, err := loadConfig(); err == nil {
		t.Fatal("expected error for unsupported proxy scheme")
	}
}

func TestLoadConfigRejectsMalformedProxy(t *testing.T) {
	resetViper(t, map[string]string{"endpoint": "https://acme.geektr.cloud", "token": "t"})
	t.Setenv("ACME_HUB_PROXY", "://bad")
	t.Setenv("ACME_HUB_ALLOW_INSECURE_LOOPBACK_HTTP", "")

	if _, err := loadConfig(); err == nil {
		t.Fatal("expected error for malformed proxy URL")
	}
}

func TestLoadConfigRejectsProxyWithInsecureLoopback(t *testing.T) {
	resetViper(t, map[string]string{"endpoint": "http://127.0.0.1:8787", "token": "t"})
	t.Setenv("ACME_HUB_PROXY", "http://proxy.example:8080")
	t.Setenv("ACME_HUB_ALLOW_INSECURE_LOOPBACK_HTTP", "true")

	if _, err := loadConfig(); err == nil {
		t.Fatal("expected error for proxy combined with the insecure loopback exception")
	}
}

func TestLoadConfigRejectsInvalidInsecureBool(t *testing.T) {
	resetViper(t, map[string]string{"endpoint": "https://acme.geektr.cloud", "token": "t"})
	t.Setenv("ACME_HUB_PROXY", "")
	t.Setenv("ACME_HUB_ALLOW_INSECURE_LOOPBACK_HTTP", "yes")

	if _, err := loadConfig(); err == nil {
		t.Fatal("expected error for invalid boolean")
	}
}

func TestLoadConfigRejectsConflictingHooks(t *testing.T) {
	resetViper(t, map[string]string{
		"endpoint":  "https://acme.geektr.cloud",
		"token":     "t",
		"post_exec": "true",
		"post_run":  "true",
	})
	t.Setenv("ACME_HUB_PROXY", "")
	t.Setenv("ACME_HUB_ALLOW_INSECURE_LOOPBACK_HTTP", "")

	if _, err := loadConfig(); err == nil {
		t.Fatal("expected error for post_exec + post_run")
	}
}

func TestLoadConfigDSNFromEnvironment(t *testing.T) {
	resetViper(t, map[string]string{"domains": "example.com"})
	viper.SetEnvPrefix("ACMEHUB")
	viper.AutomaticEnv()
	t.Setenv("ACMEHUB_DSN", testDSN)

	cfg, err := loadConfig()
	if err != nil {
		t.Fatalf("loadConfig: %v", err)
	}
	requireTestDSNConfig(t, cfg)
	if len(cfg.Domains) != 1 || cfg.Domains[0] != "example.com" {
		t.Errorf("Domains = %v, want the independently configured domain", cfg.Domains)
	}
}

func TestLoadConfigDSNFromConfigFile(t *testing.T) {
	resetViper(t, nil)
	viper.SetConfigType("yaml")
	config := "dsn: \"" + testDSN + "\"\n" +
		"domains: \"example.com,*.example.com\"\n" +
		"post_exec: \"systemctl reload nginx\"\n"
	if err := viper.ReadConfig(strings.NewReader(config)); err != nil {
		t.Fatalf("ReadConfig: %v", err)
	}

	cfg, err := loadConfig()
	if err != nil {
		t.Fatalf("loadConfig: %v", err)
	}
	requireTestDSNConfig(t, cfg)
	if len(cfg.Domains) != 2 {
		t.Errorf("Domains = %v, want 2 entries", cfg.Domains)
	}
	if cfg.PostExec != "systemctl reload nginx" {
		t.Errorf("PostExec = %q, want the independently configured hook", cfg.PostExec)
	}
}

func requireTestDSNConfig(t *testing.T, cfg *Config) {
	t.Helper()
	if cfg.Endpoint != "https://acme.geektr.cloud" {
		t.Errorf("Endpoint = %q, want https://acme.geektr.cloud", cfg.Endpoint)
	}
	if cfg.Token != testToken {
		t.Errorf("Token = %q, want the DSN token", cfg.Token)
	}
	if cfg.Client == nil {
		t.Fatal("Client is nil")
	}
}

func TestLoadConfigRejectsDSNLegacyCredentialConflicts(t *testing.T) {
	tests := []struct {
		name        string
		values      map[string]string
		legacyToken string
	}{
		{
			name:   "endpoint",
			values: map[string]string{"dsn": testDSN, "endpoint": "https://legacy.example.com"},
		},
		{
			name:        "token",
			values:      map[string]string{"dsn": testDSN, "token": "legacy-token"},
			legacyToken: "legacy-token",
		},
		{
			name: "endpoint and token",
			values: map[string]string{
				"dsn":      testDSN,
				"endpoint": "https://legacy.example.com",
				"token":    "legacy-token",
			},
			legacyToken: "legacy-token",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			resetViper(t, tt.values)

			_, err := loadConfig()
			if err == nil {
				t.Fatal("expected a credential configuration conflict")
			}
			message := err.Error()
			if !strings.Contains(message, "dsn cannot be combined with endpoint or token") {
				t.Errorf("error = %q, want a clear conflict", message)
			}
			for _, secret := range []string{testDSN, testToken, tt.legacyToken} {
				if secret != "" && strings.Contains(message, secret) {
					t.Errorf("error leaks credential material %q", secret)
				}
			}
		})
	}
}

func TestLoadConfigDSNErrorsAreRedacted(t *testing.T) {
	const secret = "token-that-must-not-leak"
	tests := []struct {
		name string
		dsn  string
	}{
		{
			name: "invalid consumer ID",
			dsn:  "acmehub://not-a-uuid:" + secret + "@acme.geektr.cloud",
		},
		{
			name: "invalid token percent escape",
			dsn:  "acmehub://" + testConsumerID + ":" + secret + "%ZZ@acme.geektr.cloud",
		},
		{
			name: "unsupported scheme",
			dsn:  "https://" + testConsumerID + ":" + secret + "@acme.geektr.cloud",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			resetViper(t, map[string]string{"dsn": tt.dsn})

			_, err := loadConfig()
			if !errors.Is(err, acmehub.ErrInvalidDSN) {
				t.Fatalf("loadConfig error = %v, want ErrInvalidDSN", err)
			}
			message := err.Error()
			if !strings.Contains(message, "parse dsn:") {
				t.Errorf("error = %q, want DSN context", message)
			}
			if strings.Contains(message, tt.dsn) || strings.Contains(message, secret) {
				t.Errorf("error leaks the raw DSN or token: %q", message)
			}
		})
	}
}

func TestLoadConfigLegacyHalfPairStillFailsAtIssue(t *testing.T) {
	tests := []struct {
		name   string
		values map[string]string
	}{
		{
			name:   "endpoint without token",
			values: map[string]string{"endpoint": "https://acme.geektr.cloud"},
		},
		{
			name:   "token without endpoint",
			values: map[string]string{"token": "consumer-token"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			resetViper(t, tt.values)

			cfg, err := loadConfig()
			if err != nil {
				t.Fatalf("loadConfig: %v", err)
			}
			if _, err := cfg.Client.Issue(context.Background(), cfg.Endpoint, cfg.Token, []string{"example.com"}); err == nil {
				t.Fatal("expected the existing SDK validation to reject a half-configured legacy credential pair")
			}
		})
	}
}

func TestLoadConfigDSNExpansionKeepsLoopbackPolicy(t *testing.T) {
	resetViper(t, map[string]string{
		"dsn": "acmehub://" + testConsumerID + ":" + testToken + "@127.0.0.1:8443",
	})
	t.Setenv("ACMEHUB_DEBUG_INSECURE_HTTP_DSN", "true")

	cfg, err := loadConfig()
	if err != nil {
		t.Fatalf("loadConfig: %v", err)
	}
	if cfg.Endpoint != "http://127.0.0.1:8443" {
		t.Fatalf("Endpoint = %q, want the test-only loopback HTTP expansion", cfg.Endpoint)
	}
	_, err = cfg.Client.Issue(context.Background(), cfg.Endpoint, cfg.Token, []string{"example.com"})
	if !errors.Is(err, acmehub.ErrInsecureEndpoint) {
		t.Fatalf("Issue error = %v, want ErrInsecureEndpoint without the consumer loopback exception", err)
	}
}
