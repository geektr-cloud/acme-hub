package acmehub

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/caddyserver/caddy/v2"
	"github.com/caddyserver/caddy/v2/caddyconfig/caddyfile"
	sdk "github.com/geektr-cloud/acme-hub/integrations/acmehub-sdk"
)

const testConsumerID = "0198f0e5-7c6d-7f2a-8b3c-4d5e6f708192"

func makeTestDSN(host, token string) string {
	return fmt.Sprintf("acmehub://%s:%s@%s", testConsumerID, token, host)
}

func requireProfileConfig(t *testing.T, cfg ProfileConfig, endpoint, token string) {
	t.Helper()
	if cfg.Endpoint != endpoint || cfg.Token != token {
		t.Fatalf("config = {Endpoint:%q Token:%q}, want {Endpoint:%q Token:%q}", cfg.Endpoint, cfg.Token, endpoint, token)
	}
	if cfg.DSN != "" {
		t.Fatal("resolved config retained the raw DSN")
	}
}

func resetConfigEnv(t *testing.T) {
	t.Helper()
	for _, name := range []string{
		"CADDY_ACMEHUB_DSN",
		"CADDY_ACMEHUB_ENDPOINT",
		"CADDY_ACMEHUB_TOKEN",
		"CADDY_ACMEHUB_DEFAULT_DSN",
		"CADDY_ACMEHUB_DEFAULT_ENDPOINT",
		"CADDY_ACMEHUB_DEFAULT_TOKEN",
		"CADDY_ACMEHUB_PROD_DSN",
		"CADDY_ACMEHUB_PROD_ENDPOINT",
		"CADDY_ACMEHUB_PROD_TOKEN",
	} {
		unsetEnvForTest(t, name)
	}
	t.Setenv("ACME_HUB_PROXY", "")
	t.Setenv("ACME_HUB_ALLOW_INSECURE_LOOPBACK_HTTP", "")
	t.Setenv("ACMEHUB_DEBUG_INSECURE_HTTP_DSN", "")
}

func unsetEnvForTest(t *testing.T, name string) {
	t.Helper()
	old, ok := os.LookupEnv(name)
	if err := os.Unsetenv(name); err != nil {
		t.Fatalf("unset %s: %v", name, err)
	}
	t.Cleanup(func() {
		if ok {
			_ = os.Setenv(name, old)
		} else {
			_ = os.Unsetenv(name)
		}
	})
}

func writeConfigYAML(t *testing.T, contents string) {
	t.Helper()
	root := t.TempDir()
	t.Setenv("HOME", root)
	t.Setenv("XDG_DATA_HOME", root)
	path := filepath.Join(caddy.AppDataDir(), "acmehub.yaml")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("create config directory: %v", err)
	}
	if err := os.WriteFile(path, []byte(contents), 0o600); err != nil {
		t.Fatalf("write acmehub.yaml: %v", err)
	}
}

func resolveCredentialsForTest(t *testing.T, provider *AcmeHubProvider) error {
	t.Helper()
	t.Setenv("ACMEHUB_DEBUG_INSECURE_HTTP_DSN", "")
	return provider.resolveCredentials()
}

func requireRedactedError(t *testing.T, err error, values ...string) {
	t.Helper()
	if err == nil {
		t.Fatal("expected an error")
	}
	message := fmt.Sprintf("%+v", err)
	for _, value := range values {
		if value != "" && strings.Contains(message, value) {
			t.Fatalf("error exposed sensitive config %q: %s", value, message)
		}
	}
}

func TestProviderJSONDSN(t *testing.T) {
	t.Run("valid nonempty DSN", func(t *testing.T) {
		resetConfigEnv(t)
		raw := makeTestDSN("AcME.Geektr.Cloud:08443", "json%20token")
		var provider AcmeHubProvider
		if err := json.Unmarshal([]byte(fmt.Sprintf(`{"dsn":%q}`, raw)), &provider); err != nil {
			t.Fatalf("decode provider JSON: %v", err)
		}
		if err := resolveCredentialsForTest(t, &provider); err != nil {
			t.Fatalf("resolveCredentials: %v", err)
		}
		requireProfileConfig(t, provider.cfg, "https://acme.geektr.cloud:8443", "json token")
	})

	t.Run("absent DSN retains legacy behavior", func(t *testing.T) {
		resetConfigEnv(t)
		var provider AcmeHubProvider
		if err := json.Unmarshal([]byte(`{"endpoint":"https://acme.geektr.cloud","token":"legacy-token"}`), &provider); err != nil {
			t.Fatalf("decode provider JSON: %v", err)
		}
		if err := resolveCredentialsForTest(t, &provider); err != nil {
			t.Fatalf("resolveCredentials: %v", err)
		}
		requireProfileConfig(t, provider.cfg, "https://acme.geektr.cloud", "legacy-token")
	})

	t.Run("explicit empty DSN does not fall through", func(t *testing.T) {
		resetConfigEnv(t)
		t.Setenv("CADDY_ACMEHUB_DEFAULT_DSN", makeTestDSN("valid.example.com", "lower-token"))
		var provider AcmeHubProvider
		if err := json.Unmarshal([]byte(`{"dsn":""}`), &provider); err != nil {
			t.Fatalf("decode provider JSON: %v", err)
		}
		err := resolveCredentialsForTest(t, &provider)
		if !errors.Is(err, sdk.ErrInvalidDSN) {
			t.Fatalf("resolveCredentials error = %v, want ErrInvalidDSN", err)
		}
		requireRedactedError(t, err, "lower-token")
	})

	t.Run("explicit empty DSN conflicts with legacy fields", func(t *testing.T) {
		resetConfigEnv(t)
		var provider AcmeHubProvider
		if err := json.Unmarshal([]byte(`{"dsn":"","endpoint":"https://legacy.example.com","token":"legacy-secret"}`), &provider); err != nil {
			t.Fatalf("decode provider JSON: %v", err)
		}
		err := resolveCredentialsForTest(t, &provider)
		requireRedactedError(t, err, "legacy-secret")
		if !strings.Contains(err.Error(), "cannot be combined") {
			t.Fatalf("error = %v, want conflict", err)
		}
	})

	t.Run("malformed DSN error is redacted", func(t *testing.T) {
		resetConfigEnv(t)
		raw := makeTestDSN("bad_host", "json-secret")
		var provider AcmeHubProvider
		if err := json.Unmarshal([]byte(fmt.Sprintf(`{"dsn":%q}`, raw)), &provider); err != nil {
			t.Fatalf("decode provider JSON: %v", err)
		}
		err := resolveCredentialsForTest(t, &provider)
		if !errors.Is(err, sdk.ErrInvalidDSN) {
			t.Fatalf("resolveCredentials error = %v, want ErrInvalidDSN", err)
		}
		requireRedactedError(t, err, raw, "json-secret")
	})
}

func TestCaddyfileInlineDSNOverridesProfile(t *testing.T) {
	resetConfigEnv(t)
	t.Setenv("CADDY_ACMEHUB_PROD_ENDPOINT", "https://profile.example.com")
	t.Setenv("CADDY_ACMEHUB_PROD_TOKEN", "profile-token")
	raw := makeTestDSN("acme.geektr.cloud", "inline-token")
	dispenser := caddyfile.NewTestDispenser("acmehub @prod {\n\tdsn " + raw + "\n}")
	var provider AcmeHubProvider
	if err := provider.UnmarshalCaddyfile(dispenser); err != nil {
		t.Fatalf("UnmarshalCaddyfile: %v", err)
	}
	if provider.Profile != "prod" {
		t.Fatalf("Profile = %q, want prod", provider.Profile)
	}
	if err := resolveCredentialsForTest(t, &provider); err != nil {
		t.Fatalf("Provision: %v", err)
	}
	requireProfileConfig(t, provider.cfg, "https://acme.geektr.cloud", "inline-token")
}

func TestProviderJSONProfileEnvDSN(t *testing.T) {
	resetConfigEnv(t)
	t.Setenv("CADDY_ACMEHUB_PROD_DSN", makeTestDSN("acme.geektr.cloud", "profile-token"))
	var provider AcmeHubProvider
	if err := json.Unmarshal([]byte(`{"profile":"prod"}`), &provider); err != nil {
		t.Fatalf("decode provider JSON: %v", err)
	}
	if err := resolveCredentialsForTest(t, &provider); err != nil {
		t.Fatalf("Provision: %v", err)
	}
	requireProfileConfig(t, provider.cfg, "https://acme.geektr.cloud", "profile-token")
}

func TestDefaultDSNSourcePrecedence(t *testing.T) {
	resetConfigEnv(t)
	writeConfigYAML(t, "dsn: "+makeTestDSN("top.example.com", "top-token")+"\n"+
		"default:\n  dsn: "+makeTestDSN("default-yaml.example.com", "default-yaml-token")+"\n")
	t.Setenv("CADDY_ACMEHUB_DEFAULT_DSN", makeTestDSN("default-env.example.com", "default-env-token"))
	t.Setenv("CADDY_ACMEHUB_DSN", makeTestDSN("bare-env.example.com", "bare-env-token"))

	cfg, err := resolveProfile("default")
	if err != nil {
		t.Fatalf("resolve bare env: %v", err)
	}
	requireProfileConfig(t, cfg, "https://bare-env.example.com", "bare-env-token")

	unsetEnvForTest(t, "CADDY_ACMEHUB_DSN")
	cfg, err = resolveProfile("")
	if err != nil {
		t.Fatalf("resolve DEFAULT env: %v", err)
	}
	requireProfileConfig(t, cfg, "https://default-env.example.com", "default-env-token")

	unsetEnvForTest(t, "CADDY_ACMEHUB_DEFAULT_DSN")
	cfg, err = resolveProfile("default")
	if err != nil {
		t.Fatalf("resolve top-level YAML: %v", err)
	}
	requireProfileConfig(t, cfg, "https://top.example.com", "top-token")

	writeConfigYAML(t, "default:\n  dsn: "+makeTestDSN("default-yaml.example.com", "default-yaml-token")+"\n")
	cfg, err = resolveProfile("default")
	if err != nil {
		t.Fatalf("resolve default YAML: %v", err)
	}
	requireProfileConfig(t, cfg, "https://default-yaml.example.com", "default-yaml-token")
}

func TestNamedProfileDSNSourcePrecedence(t *testing.T) {
	resetConfigEnv(t)
	writeConfigYAML(t, "prod:\n  dsn: "+makeTestDSN("yaml.example.com", "yaml-token")+"\n")
	t.Setenv("CADDY_ACMEHUB_PROD_DSN", makeTestDSN("env.example.com", "env-token"))

	cfg, err := resolveProfile("prod")
	if err != nil {
		t.Fatalf("resolve env profile: %v", err)
	}
	requireProfileConfig(t, cfg, "https://env.example.com", "env-token")

	unsetEnvForTest(t, "CADDY_ACMEHUB_PROD_DSN")
	cfg, err = resolveProfile("prod")
	if err != nil {
		t.Fatalf("resolve YAML profile: %v", err)
	}
	requireProfileConfig(t, cfg, "https://yaml.example.com", "yaml-token")
}

func TestMalformedHigherPriorityDSNDoesNotFallThrough(t *testing.T) {
	resetConfigEnv(t)
	raw := makeTestDSN("bad_host", "malformed-secret")
	t.Setenv("CADDY_ACMEHUB_DSN", raw)
	t.Setenv("CADDY_ACMEHUB_DEFAULT_DSN", makeTestDSN("valid.example.com", "lower-token"))

	_, err := resolveProfile("default")
	if !errors.Is(err, sdk.ErrInvalidDSN) {
		t.Fatalf("resolveProfile error = %v, want ErrInvalidDSN", err)
	}
	requireRedactedError(t, err, raw, "malformed-secret", "lower-token")

	provider := AcmeHubProvider{Profile: "default", DSN: raw}
	err = resolveCredentialsForTest(t, &provider)
	if !errors.Is(err, sdk.ErrInvalidDSN) {
		t.Fatalf("Provision error = %v, want ErrInvalidDSN", err)
	}
	requireRedactedError(t, err, raw, "malformed-secret", "lower-token")
}

func TestDSNConflictsAreRedacted(t *testing.T) {
	t.Run("inline JSON", func(t *testing.T) {
		resetConfigEnv(t)
		raw := makeTestDSN("acme.geektr.cloud", "inline-secret")
		provider := AcmeHubProvider{DSN: raw, Endpoint: "https://legacy.example.com", Token: "legacy-secret"}
		err := resolveCredentialsForTest(t, &provider)
		requireRedactedError(t, err, raw, "inline-secret", "legacy-secret")
		if !strings.Contains(err.Error(), "cannot be combined") {
			t.Fatalf("error = %v, want conflict", err)
		}
	})

	t.Run("environment", func(t *testing.T) {
		resetConfigEnv(t)
		raw := makeTestDSN("acme.geektr.cloud", "env-secret")
		t.Setenv("CADDY_ACMEHUB_DSN", raw)
		t.Setenv("CADDY_ACMEHUB_TOKEN", "legacy-secret")
		_, err := resolveProfile("default")
		requireRedactedError(t, err, raw, "env-secret", "legacy-secret")
	})

	t.Run("YAML profile", func(t *testing.T) {
		resetConfigEnv(t)
		raw := makeTestDSN("acme.geektr.cloud", "yaml-secret")
		writeConfigYAML(t, "prod:\n  dsn: "+raw+"\n  token: legacy-secret\n")
		_, err := resolveProfile("prod")
		requireRedactedError(t, err, raw, "yaml-secret", "legacy-secret")
	})
}

func TestExplicitlyEmptyDSNIsMalformed(t *testing.T) {
	t.Run("environment", func(t *testing.T) {
		resetConfigEnv(t)
		t.Setenv("CADDY_ACMEHUB_DSN", "")
		t.Setenv("CADDY_ACMEHUB_DEFAULT_DSN", makeTestDSN("valid.example.com", "lower-token"))
		_, err := resolveProfile("default")
		if !errors.Is(err, sdk.ErrInvalidDSN) {
			t.Fatalf("resolveProfile error = %v, want ErrInvalidDSN", err)
		}
	})

	t.Run("YAML", func(t *testing.T) {
		resetConfigEnv(t)
		writeConfigYAML(t, "dsn: \"\"\ndefault:\n  dsn: "+makeTestDSN("valid.example.com", "lower-token")+"\n")
		_, err := resolveProfile("default")
		if !errors.Is(err, sdk.ErrInvalidDSN) {
			t.Fatalf("resolveProfile error = %v, want ErrInvalidDSN", err)
		}
	})

	t.Run("Caddyfile", func(t *testing.T) {
		resetConfigEnv(t)
		t.Setenv("CADDY_ACMEHUB_DEFAULT_DSN", makeTestDSN("valid.example.com", "lower-token"))
		var provider AcmeHubProvider
		if err := provider.UnmarshalCaddyfile(caddyfile.NewTestDispenser("acmehub {\n\tdsn \"\"\n}")); err != nil {
			t.Fatalf("UnmarshalCaddyfile: %v", err)
		}
		err := resolveCredentialsForTest(t, &provider)
		if !errors.Is(err, sdk.ErrInvalidDSN) {
			t.Fatalf("Provision error = %v, want ErrInvalidDSN", err)
		}
	})
}

func TestLegacyEndpointTokenConfigRemainsCompatible(t *testing.T) {
	t.Run("inline JSON", func(t *testing.T) {
		resetConfigEnv(t)
		var provider AcmeHubProvider
		if err := json.Unmarshal([]byte(`{"endpoint":"https://acme.geektr.cloud","token":"legacy-token"}`), &provider); err != nil {
			t.Fatalf("decode provider JSON: %v", err)
		}
		if err := resolveCredentialsForTest(t, &provider); err != nil {
			t.Fatalf("Provision: %v", err)
		}
		requireProfileConfig(t, provider.cfg, "https://acme.geektr.cloud", "legacy-token")
	})

	t.Run("partial env retains fallback", func(t *testing.T) {
		resetConfigEnv(t)
		t.Setenv("CADDY_ACMEHUB_ENDPOINT", "https://ignored-incomplete.example.com")
		t.Setenv("CADDY_ACMEHUB_DEFAULT_ENDPOINT", "https://default.example.com")
		t.Setenv("CADDY_ACMEHUB_DEFAULT_TOKEN", "default-token")
		cfg, err := resolveProfile("default")
		if err != nil {
			t.Fatalf("resolveProfile: %v", err)
		}
		requireProfileConfig(t, cfg, "https://default.example.com", "default-token")
	})

	t.Run("YAML", func(t *testing.T) {
		resetConfigEnv(t)
		writeConfigYAML(t, "prod:\n  endpoint: https://yaml.example.com\n  token: yaml-token\n")
		cfg, err := resolveProfile("prod")
		if err != nil {
			t.Fatalf("resolveProfile: %v", err)
		}
		requireProfileConfig(t, cfg, "https://yaml.example.com", "yaml-token")
	})
}
