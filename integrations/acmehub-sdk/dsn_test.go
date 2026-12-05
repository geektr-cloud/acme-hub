package acmehub_test

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"os"
	"strings"
	"testing"

	acmehub "github.com/geektr-cloud/acme-hub/integrations/acmehub-sdk"
)

const testConsumerID = "0198f0e5-7c6d-7f2a-8b3c-4d5e6f708192"

func TestParseDSN(t *testing.T) {
	t.Setenv("ACMEHUB_DEBUG_INSECURE_HTTP_DSN", "")
	tests := []struct {
		name  string
		input string
		want  acmehub.DSNConfig
	}{
		{
			name:  "smallest valid DSN",
			input: "acmehub://" + testConsumerID + ":token@acme.geektr.cloud",
			want: acmehub.DSNConfig{
				ConsumerID: testConsumerID,
				Token:      "token",
				Endpoint:   "https://acme.geektr.cloud",
			},
		},
		{
			name:  "hostname and port",
			input: "acmehub://" + testConsumerID + ":token@acme.example.com:8443",
			want: acmehub.DSNConfig{
				ConsumerID: testConsumerID,
				Token:      "token",
				Endpoint:   "https://acme.example.com:8443",
			},
		},
		{
			name:  "port is normalized",
			input: "acmehub://" + testConsumerID + ":token@acme.example.com:08443",
			want: acmehub.DSNConfig{
				ConsumerID: testConsumerID,
				Token:      "token",
				Endpoint:   "https://acme.example.com:8443",
			},
		},
		{
			name:  "IPv4",
			input: "acmehub://" + testConsumerID + ":token@192.0.2.10:443",
			want: acmehub.DSNConfig{
				ConsumerID: testConsumerID,
				Token:      "token",
				Endpoint:   "https://192.0.2.10:443",
			},
		},
		{
			name:  "bracketed IPv6 and port",
			input: "acmehub://" + testConsumerID + ":token@[2001:0db8:0:0:0:0:0:1]:8443",
			want: acmehub.DSNConfig{
				ConsumerID: testConsumerID,
				Token:      "token",
				Endpoint:   "https://[2001:db8::1]:8443",
			},
		},
		{
			name:  "hostname case and root dot are normalized",
			input: "acmehub://" + testConsumerID + ":token@ACME.Example.COM.",
			want: acmehub.DSNConfig{
				ConsumerID: testConsumerID,
				Token:      "token",
				Endpoint:   "https://acme.example.com.",
			},
		},
		{
			name:  "uppercase UUID is preserved",
			input: "acmehub://0198F0E5-7C6D-7F2A-8B3C-4D5E6F708192:token@acme.example.com",
			want: acmehub.DSNConfig{
				ConsumerID: "0198F0E5-7C6D-7F2A-8B3C-4D5E6F708192",
				Token:      "token",
				Endpoint:   "https://acme.example.com",
			},
		},
		{
			name:  "outer whitespace only is trimmed",
			input: " \t\r\nacmehub://" + testConsumerID + ":%20token%20@acme.example.com\n",
			want: acmehub.DSNConfig{
				ConsumerID: testConsumerID,
				Token:      " token ",
				Endpoint:   "https://acme.example.com",
			},
		},
		{
			name:  "whitespace only decoded token is nonempty",
			input: "acmehub://" + testConsumerID + ":%20%09@acme.example.com",
			want: acmehub.DSNConfig{
				ConsumerID: testConsumerID,
				Token:      " \t",
				Endpoint:   "https://acme.example.com",
			},
		},
		{
			name:  "plus is userinfo not query encoding",
			input: "acmehub://" + testConsumerID + ":a+b@acme.example.com",
			want: acmehub.DSNConfig{
				ConsumerID: testConsumerID,
				Token:      "a+b",
				Endpoint:   "https://acme.example.com",
			},
		},
		{
			name:  "reserved and Unicode token",
			input: "acmehub://" + testConsumerID + ":p%40ss%3Aword%2F%3F%23%20%25%E4%B8%AD%E6%96%87@acme.example.com",
			want: acmehub.DSNConfig{
				ConsumerID: testConsumerID,
				Token:      "p@ss:word/?# %中文",
				Endpoint:   "https://acme.example.com",
			},
		},
		{
			name:  "lowercase percent hex and arbitrary bytes",
			input: "acmehub://" + testConsumerID + ":%00%ff%2f@acme.example.com",
			want: acmehub.DSNConfig{
				ConsumerID: testConsumerID,
				Token:      string([]byte{0, 0xff, '/'}),
				Endpoint:   "https://acme.example.com",
			},
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got, err := acmehub.ParseDSN(test.input)
			if err != nil {
				t.Fatalf("ParseDSN: %v", err)
			}
			if *got != test.want {
				t.Fatalf("ParseDSN = %#v, want %#v", *got, test.want)
			}
		})
	}
}

func TestParseDSNErrors(t *testing.T) {
	t.Setenv("ACMEHUB_DEBUG_INSECURE_HTTP_DSN", "")
	prefix := "acmehub://" + testConsumerID + ":token@"
	tests := []struct {
		name  string
		input string
		want  error
	}{
		{name: "empty", input: "", want: acmehub.ErrInvalidDSN},
		{name: "whitespace only", input: " \t\n", want: acmehub.ErrInvalidDSN},
		{name: "not a URI", input: "not a DSN", want: acmehub.ErrInvalidDSN},
		{name: "alternate scheme", input: "https://" + testConsumerID + ":token@acme.example.com", want: acmehub.ErrInvalidDSN},
		{name: "uppercase scheme is not canonical", input: "ACMEHUB://" + testConsumerID + ":token@acme.example.com", want: acmehub.ErrInvalidDSN},
		{name: "missing slashes", input: "acmehub:" + testConsumerID + ":token@acme.example.com", want: acmehub.ErrInvalidDSN},
		{name: "opaque URI", input: "acmehub:opaque", want: acmehub.ErrInvalidDSN},
		{name: "missing host", input: prefix, want: acmehub.ErrInvalidHost},
		{name: "missing userinfo", input: "acmehub://acme.example.com", want: acmehub.ErrInvalidDSN},
		{name: "missing at delimiter", input: "acmehub://" + testConsumerID + ":tokenacme.example.com", want: acmehub.ErrInvalidDSN},
		{name: "extra at delimiter", input: "acmehub://" + testConsumerID + ":token@extra@acme.example.com", want: acmehub.ErrInvalidDSN},
		{name: "missing token colon", input: "acmehub://" + testConsumerID + "@acme.example.com", want: acmehub.ErrInvalidDSN},
		{name: "extra raw token colon", input: "acmehub://" + testConsumerID + ":token:extra@acme.example.com", want: acmehub.ErrInvalidDSN},
		{name: "empty consumer ID", input: "acmehub://:token@acme.example.com", want: acmehub.ErrInvalidConsumerID},
		{name: "empty token", input: "acmehub://" + testConsumerID + ":@acme.example.com", want: acmehub.ErrInvalidToken},
		{name: "consumer ID is not UUID", input: "acmehub://not-a-uuid:token@acme.geektr.cloud", want: acmehub.ErrInvalidConsumerID},
		{name: "consumer ID has misplaced hyphen", input: "acmehub://0198f0e57-c6d-7f2a-8b3c-4d5e6f708192:token@acme.example.com", want: acmehub.ErrInvalidConsumerID},
		{name: "consumer ID has nonhex digit", input: "acmehub://0198f0e5-7c6d-7f2a-8b3c-4d5e6f70819g:token@acme.example.com", want: acmehub.ErrInvalidConsumerID},
		{name: "consumer ID decoded space is not trimmed", input: "acmehub://%20" + testConsumerID + ":token@acme.example.com", want: acmehub.ErrInvalidConsumerID},
		{name: "percent encoded consumer ID is not literal UUID", input: "acmehub://%30" + testConsumerID[1:] + ":token@acme.example.com", want: acmehub.ErrInvalidConsumerID},
		{name: "malformed token percent escape", input: "acmehub://" + testConsumerID + ":bad%zz@acme.example.com", want: acmehub.ErrInvalidToken},
		{name: "truncated token percent escape", input: "acmehub://" + testConsumerID + ":bad%A@acme.example.com", want: acmehub.ErrInvalidToken},
		{name: "bare token percent", input: "acmehub://" + testConsumerID + ":bad%@acme.example.com", want: acmehub.ErrInvalidToken},
		{name: "raw token whitespace", input: "acmehub://" + testConsumerID + ":bad token@acme.example.com", want: acmehub.ErrInvalidDSN},
		{name: "raw token Unicode", input: "acmehub://" + testConsumerID + ":令牌@acme.example.com", want: acmehub.ErrInvalidDSN},
		{name: "root path", input: prefix + "acme.example.com/", want: acmehub.ErrInvalidDSN},
		{name: "unexpected path", input: prefix + "acme.example.com/pki/v1", want: acmehub.ErrInvalidDSN},
		{name: "malformed path escape", input: prefix + "acme.example.com/%zz", want: acmehub.ErrInvalidDSN},
		{name: "unknown query", input: prefix + "acme.example.com?unknown=value", want: acmehub.ErrInvalidDSN},
		{name: "empty query", input: prefix + "acme.example.com?", want: acmehub.ErrInvalidDSN},
		{name: "malformed query escape", input: prefix + "acme.example.com?x=%zz", want: acmehub.ErrInvalidDSN},
		{name: "semicolon query", input: prefix + "acme.example.com?x=1;y=2", want: acmehub.ErrInvalidDSN},
		{name: "fragment", input: prefix + "acme.example.com#fragment", want: acmehub.ErrInvalidDSN},
		{name: "empty fragment", input: prefix + "acme.example.com#", want: acmehub.ErrInvalidDSN},
		{name: "DNS underscore", input: prefix + "bad_host.example.com", want: acmehub.ErrInvalidHost},
		{name: "DNS empty label", input: prefix + "bad..example.com", want: acmehub.ErrInvalidHost},
		{name: "DNS leading hyphen", input: prefix + "-bad.example.com", want: acmehub.ErrInvalidHost},
		{name: "DNS trailing label hyphen", input: prefix + "bad-.example.com", want: acmehub.ErrInvalidHost},
		{name: "malformed IPv4", input: prefix + "999.1.1.1", want: acmehub.ErrInvalidHost},
		{name: "IPv4 leading zero", input: prefix + "127.000.0.1", want: acmehub.ErrInvalidHost},
		{name: "host backslash", input: prefix + "bad\\host", want: acmehub.ErrInvalidDSN},
		{name: "host malformed percent escape", input: prefix + "bad%zz", want: acmehub.ErrInvalidDSN},
		{name: "unbracketed IPv6", input: prefix + "2001:db8::1", want: acmehub.ErrInvalidDSN},
		{name: "unterminated IPv6", input: prefix + "[2001:db8::1", want: acmehub.ErrInvalidDSN},
		{name: "empty IPv6 brackets", input: prefix + "[]", want: acmehub.ErrInvalidDSN},
		{name: "bracketed IPv4", input: prefix + "[127.0.0.1]", want: acmehub.ErrInvalidDSN},
		{name: "IPv6 zone", input: prefix + "[fe80::1%25eth0]", want: acmehub.ErrInvalidDSN},
		{name: "data after IPv6 bracket", input: prefix + "[::1]junk", want: acmehub.ErrInvalidDSN},
		{name: "empty port", input: prefix + "acme.example.com:", want: acmehub.ErrInvalidPort},
		{name: "empty IPv6 port", input: prefix + "[::1]:", want: acmehub.ErrInvalidPort},
		{name: "nonnumeric port", input: prefix + "acme.example.com:https", want: acmehub.ErrInvalidPort},
		{name: "negative port", input: prefix + "acme.example.com:-1", want: acmehub.ErrInvalidPort},
		{name: "plus port", input: prefix + "acme.example.com:+443", want: acmehub.ErrInvalidPort},
		{name: "zero port", input: prefix + "acme.example.com:0", want: acmehub.ErrInvalidPort},
		{name: "port above range", input: prefix + "acme.example.com:65536", want: acmehub.ErrInvalidPort},
		{name: "overflowing port", input: prefix + "acme.example.com:999999999999999999999", want: acmehub.ErrInvalidPort},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			config, err := acmehub.ParseDSN(test.input)
			if err == nil {
				t.Fatalf("ParseDSN succeeded with %#v, want error", config)
			}
			if !errors.Is(err, test.want) {
				t.Fatalf("error = %v, want errors.Is(_, %v)", err, test.want)
			}
			if !errors.Is(err, acmehub.ErrInvalidDSN) {
				t.Fatalf("error = %v, want ErrInvalidDSN classification", err)
			}
		})
	}
}

func TestDSNTokenEncodingUsesURLUserinfo(t *testing.T) {
	t.Setenv("ACMEHUB_DEBUG_INSECURE_HTTP_DSN", "")
	tokens := []string{
		"simple",
		" p@ss:word ",
		"/?#[]\\",
		"%",
		"中文",
		"\x00",
		string([]byte{0xff, 0xfe, ':', '@'}),
	}
	for _, token := range tokens {
		t.Run(fmt.Sprintf("%q", token), func(t *testing.T) {
			input := (&url.URL{
				Scheme: "acmehub",
				User:   url.UserPassword(testConsumerID, token),
				Host:   "acme.example.com",
			}).String()
			config, err := acmehub.ParseDSN(input)
			if err != nil {
				t.Fatalf("ParseDSN(%q): %v", input, err)
			}
			if config.Token != token {
				t.Fatalf("Token = %q, want %q", config.Token, token)
			}
		})
	}
}

func TestDSNFromEnv(t *testing.T) {
	t.Setenv("ACMEHUB_DEBUG_INSECURE_HTTP_DSN", "")
	t.Setenv("ACMEHUB_DSN", "placeholder")
	if err := os.Unsetenv("ACMEHUB_DSN"); err != nil {
		t.Fatal(err)
	}
	if _, err := acmehub.DSNFromEnv(); !errors.Is(err, acmehub.ErrDSNNotSet) {
		t.Fatalf("missing env error = %v, want ErrDSNNotSet", err)
	}

	t.Run("present and valid", func(t *testing.T) {
		t.Setenv("ACMEHUB_DSN", "acmehub://"+testConsumerID+":token@acme.example.com")
		config, err := acmehub.DSNFromEnv()
		if err != nil {
			t.Fatalf("DSNFromEnv: %v", err)
		}
		if config.Endpoint != "https://acme.example.com" || config.Token != "token" {
			t.Fatalf("DSNFromEnv = %#v", config)
		}
	})

	t.Run("present but empty is not missing", func(t *testing.T) {
		t.Setenv("ACMEHUB_DSN", "")
		_, err := acmehub.DSNFromEnv()
		if !errors.Is(err, acmehub.ErrInvalidDSN) {
			t.Fatalf("error = %v, want ErrInvalidDSN", err)
		}
		if errors.Is(err, acmehub.ErrDSNNotSet) {
			t.Fatalf("empty variable was reported as missing: %v", err)
		}
	})
}

func TestDSNDebugEnvironment(t *testing.T) {
	input := func(host string) string {
		return "acmehub://" + testConsumerID + ":token@" + host
	}
	tests := []struct {
		name         string
		value        string
		unset        bool
		host         string
		wantEndpoint string
		wantErr      error
	}{
		{name: "missing disables", unset: true, host: "localhost:8080", wantEndpoint: "https://localhost:8080"},
		{name: "empty disables", value: "", host: "127.0.0.1:8080", wantEndpoint: "https://127.0.0.1:8080"},
		{name: "false disables", value: "false", host: "[::1]:8080", wantEndpoint: "https://[::1]:8080"},
		{name: "true enables localhost", value: "true", host: "LOCALHOST:8080", wantEndpoint: "http://localhost:8080"},
		{name: "true enables loopback IPv4 range", value: "true", host: "127.0.0.2", wantEndpoint: "http://127.0.0.2"},
		{name: "true enables loopback IPv6", value: "true", host: "[0:0:0:0:0:0:0:1]", wantEndpoint: "http://[::1]"},
		{name: "nonloopback hostname stays HTTPS", value: "true", host: "acme.example.com", wantEndpoint: "https://acme.example.com"},
		{name: "localhost suffix stays HTTPS", value: "true", host: "localhost.evil.com", wantEndpoint: "https://localhost.evil.com"},
		{name: "public IPv4 stays HTTPS", value: "true", host: "192.0.2.1", wantEndpoint: "https://192.0.2.1"},
		{name: "public IPv6 stays HTTPS", value: "true", host: "[2001:db8::1]", wantEndpoint: "https://[2001:db8::1]"},
		{name: "numeric one is invalid", value: "1", host: "localhost", wantErr: acmehub.ErrInvalidDebugEnvironment},
		{name: "uppercase true is invalid", value: "TRUE", host: "localhost", wantErr: acmehub.ErrInvalidDebugEnvironment},
		{name: "yes is invalid", value: "yes", host: "acme.example.com", wantErr: acmehub.ErrInvalidDebugEnvironment},
		{name: "whitespace is invalid", value: " ", host: "localhost", wantErr: acmehub.ErrInvalidDebugEnvironment},
		{name: "padded true is invalid", value: " true", host: "localhost", wantErr: acmehub.ErrInvalidDebugEnvironment},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Setenv("ACMEHUB_DEBUG_INSECURE_HTTP_DSN", test.value)
			if test.unset {
				if err := os.Unsetenv("ACMEHUB_DEBUG_INSECURE_HTTP_DSN"); err != nil {
					t.Fatal(err)
				}
			}
			config, err := acmehub.ParseDSN(input(test.host))
			if test.wantErr != nil {
				if !errors.Is(err, test.wantErr) {
					t.Fatalf("error = %v, want %v", err, test.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatalf("ParseDSN: %v", err)
			}
			if config.Endpoint != test.wantEndpoint {
				t.Fatalf("Endpoint = %q, want %q", config.Endpoint, test.wantEndpoint)
			}
		})
	}
}

func TestDSNRoundTrip(t *testing.T) {
	t.Setenv("ACMEHUB_DEBUG_INSECURE_HTTP_DSN", "")
	tests := []struct {
		name   string
		config acmehub.DSNConfig
	}{
		{
			name: "minimal",
			config: acmehub.DSNConfig{
				ConsumerID: testConsumerID,
				Token:      "token",
				Endpoint:   "https://acme.geektr.cloud",
			},
		},
		{
			name: "arbitrary token and IPv6 port",
			config: acmehub.DSNConfig{
				ConsumerID: testConsumerID,
				Token:      " p@ss:word/?#%中文\x00 ",
				Endpoint:   "https://[2001:db8::1]:8443",
			},
		},
		{
			name: "noncanonical hand-built endpoint is normalized",
			config: acmehub.DSNConfig{
				ConsumerID: testConsumerID,
				Token:      "token",
				Endpoint:   "https://ACME.Example.COM:08443",
			},
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			encoded, err := acmehub.EncodeDSN(test.config)
			if err != nil {
				t.Fatalf("EncodeDSN: %v", err)
			}
			got, err := acmehub.ParseDSN(encoded)
			if err != nil {
				t.Fatalf("ParseDSN(EncodeDSN): %v", err)
			}
			want := test.config
			if test.name == "noncanonical hand-built endpoint is normalized" {
				want.Endpoint = "https://acme.example.com:8443"
			}
			if *got != want {
				t.Fatalf("round trip = %#v, want %#v", *got, want)
			}
		})
	}

	t.Run("debug loopback HTTP", func(t *testing.T) {
		t.Setenv("ACMEHUB_DEBUG_INSECURE_HTTP_DSN", "true")
		want := acmehub.DSNConfig{
			ConsumerID: testConsumerID,
			Token:      "token",
			Endpoint:   "http://[::1]:8080",
		}
		encoded, err := acmehub.EncodeDSN(want)
		if err != nil {
			t.Fatalf("EncodeDSN: %v", err)
		}
		got, err := acmehub.ParseDSN(encoded)
		if err != nil {
			t.Fatalf("ParseDSN: %v", err)
		}
		if *got != want {
			t.Fatalf("round trip = %#v, want %#v", *got, want)
		}
	})
}

func TestDSNRedaction(t *testing.T) {
	t.Setenv("ACMEHUB_DEBUG_INSECURE_HTTP_DSN", "")
	const secret = "supersecret"
	config := acmehub.MustParseDSN("acmehub://" + testConsumerID + ":" + secret + "@acme.example.com")
	original := *config
	for name, rendered := range map[string]string{
		"String":           config.String(),
		"GoString":         config.GoString(),
		"fmt percent v":    fmt.Sprintf("%v", config),
		"fmt percent plus": fmt.Sprintf("%+v", *config),
		"fmt percent hash": fmt.Sprintf("%#v", config),
		"value hash":       fmt.Sprintf("%#v", *config),
	} {
		if strings.Contains(rendered, secret) {
			t.Errorf("%s contains token: %q", name, rendered)
		}
		if !strings.Contains(rendered, "xxxxx") {
			t.Errorf("%s has no redaction marker: %q", name, rendered)
		}
	}
	if *config != original {
		t.Fatal("redaction mutated DSNConfig")
	}
	encoded, err := acmehub.EncodeDSN(*config)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(encoded, secret) {
		t.Fatal("EncodeDSN did not preserve the token")
	}

	invalid := acmehub.DSNConfig{
		ConsumerID: testConsumerID,
		Token:      "top-secret",
		Endpoint:   "https://user:nested-secret@example.com",
	}
	invalidBefore := invalid
	rendered := invalid.String()
	if strings.Contains(rendered, "top-secret") || strings.Contains(rendered, "nested-secret") {
		t.Fatalf("String leaked credentials from invalid config: %q", rendered)
	}
	if invalid != invalidBefore {
		t.Fatal("String mutated invalid config")
	}
}

func TestEncodeDSNRejectsInvalidConfig(t *testing.T) {
	t.Setenv("ACMEHUB_DEBUG_INSECURE_HTTP_DSN", "")
	valid := acmehub.DSNConfig{
		ConsumerID: testConsumerID,
		Token:      "supersecret",
		Endpoint:   "https://acme.example.com",
	}
	tests := []struct {
		name   string
		mutate func(*acmehub.DSNConfig)
		want   error
	}{
		{name: "consumer ID", mutate: func(c *acmehub.DSNConfig) { c.ConsumerID = "not-a-uuid" }, want: acmehub.ErrInvalidConsumerID},
		{name: "empty token", mutate: func(c *acmehub.DSNConfig) { c.Token = "" }, want: acmehub.ErrInvalidToken},
		{name: "missing endpoint", mutate: func(c *acmehub.DSNConfig) { c.Endpoint = "" }, want: acmehub.ErrInvalidDSN},
		{name: "alternate endpoint scheme", mutate: func(c *acmehub.DSNConfig) { c.Endpoint = "acmehub://acme.example.com" }, want: acmehub.ErrInvalidDSN},
		{name: "public HTTP", mutate: func(c *acmehub.DSNConfig) { c.Endpoint = "http://acme.example.com" }, want: acmehub.ErrInvalidDSN},
		{name: "loopback HTTP without debug", mutate: func(c *acmehub.DSNConfig) { c.Endpoint = "http://localhost:8080" }, want: acmehub.ErrInvalidDSN},
		{name: "endpoint path", mutate: func(c *acmehub.DSNConfig) { c.Endpoint = "https://acme.example.com/" }, want: acmehub.ErrInvalidDSN},
		{name: "endpoint query", mutate: func(c *acmehub.DSNConfig) { c.Endpoint = "https://acme.example.com?x=1" }, want: acmehub.ErrInvalidDSN},
		{name: "endpoint fragment", mutate: func(c *acmehub.DSNConfig) { c.Endpoint = "https://acme.example.com#" }, want: acmehub.ErrInvalidDSN},
		{name: "endpoint userinfo", mutate: func(c *acmehub.DSNConfig) { c.Endpoint = "https://user:password@acme.example.com" }, want: acmehub.ErrInvalidDSN},
		{name: "host whitespace", mutate: func(c *acmehub.DSNConfig) { c.Endpoint = "https://bad host" }, want: acmehub.ErrInvalidDSN},
		{name: "host backslash", mutate: func(c *acmehub.DSNConfig) { c.Endpoint = "https://bad\\host" }, want: acmehub.ErrInvalidDSN},
		{name: "host malformed escape", mutate: func(c *acmehub.DSNConfig) { c.Endpoint = "https://bad%host" }, want: acmehub.ErrInvalidDSN},
		{name: "host underscore", mutate: func(c *acmehub.DSNConfig) { c.Endpoint = "https://bad_host" }, want: acmehub.ErrInvalidHost},
		{name: "unbracketed IPv6", mutate: func(c *acmehub.DSNConfig) { c.Endpoint = "https://::1" }, want: acmehub.ErrInvalidDSN},
		{name: "empty port", mutate: func(c *acmehub.DSNConfig) { c.Endpoint = "https://acme.example.com:" }, want: acmehub.ErrInvalidPort},
		{name: "empty IPv6 port", mutate: func(c *acmehub.DSNConfig) { c.Endpoint = "https://[::1]:" }, want: acmehub.ErrInvalidPort},
		{name: "nonnumeric port", mutate: func(c *acmehub.DSNConfig) { c.Endpoint = "https://acme.example.com:https" }, want: acmehub.ErrInvalidPort},
		{name: "zero port", mutate: func(c *acmehub.DSNConfig) { c.Endpoint = "https://acme.example.com:0" }, want: acmehub.ErrInvalidPort},
		{name: "port above range", mutate: func(c *acmehub.DSNConfig) { c.Endpoint = "https://acme.example.com:65536" }, want: acmehub.ErrInvalidPort},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			config := valid
			test.mutate(&config)
			encoded, err := acmehub.EncodeDSN(config)
			if err == nil {
				t.Fatalf("EncodeDSN succeeded with %q, want error", encoded)
			}
			if !errors.Is(err, test.want) {
				t.Fatalf("error = %v, want errors.Is(_, %v)", err, test.want)
			}
			if strings.Contains(err.Error(), valid.Token) {
				t.Fatalf("EncodeDSN error leaked token: %v", err)
			}
		})
	}

	t.Run("public HTTP remains invalid with debug enabled", func(t *testing.T) {
		t.Setenv("ACMEHUB_DEBUG_INSECURE_HTTP_DSN", "true")
		config := valid
		config.Endpoint = "http://acme.example.com"
		if _, err := acmehub.EncodeDSN(config); !errors.Is(err, acmehub.ErrInvalidDSN) {
			t.Fatalf("error = %v, want ErrInvalidDSN", err)
		}
	})

	t.Run("invalid debug environment", func(t *testing.T) {
		t.Setenv("ACMEHUB_DEBUG_INSECURE_HTTP_DSN", "yes")
		if _, err := acmehub.EncodeDSN(valid); !errors.Is(err, acmehub.ErrInvalidDebugEnvironment) {
			t.Fatalf("error = %v, want ErrInvalidDebugEnvironment", err)
		}
	})
}

func TestDSNErrorsDoNotLeakSecrets(t *testing.T) {
	t.Setenv("ACMEHUB_DEBUG_INSECURE_HTTP_DSN", "")
	const secret = "supersecret"
	inputs := []string{
		"acmehub://" + testConsumerID + ":" + secret + "@acme.example.com:",
		"acmehub://" + testConsumerID + ":" + secret + "%zz@acme.example.com",
		"acmehub://" + testConsumerID + ":" + secret + "@acme.example.com?unknown=value",
		"acmehub://" + testConsumerID + ":" + secret + "@acme.example.com#fragment",
		"acmehub://" + testConsumerID + ":" + secret + "@bad%zz",
	}
	for _, input := range inputs {
		_, err := acmehub.ParseDSN(input)
		if err == nil {
			t.Fatalf("ParseDSN(%q) unexpectedly succeeded", input)
		}
		if strings.Contains(err.Error(), secret) || strings.Contains(err.Error(), input) {
			t.Fatalf("error leaked raw DSN or token: %v", err)
		}
	}

	t.Setenv("ACMEHUB_DSN", inputs[0])
	if _, err := acmehub.DSNFromEnv(); strings.Contains(err.Error(), secret) {
		t.Fatalf("DSNFromEnv error leaked token: %v", err)
	}
}

func TestMustParseDSN(t *testing.T) {
	t.Setenv("ACMEHUB_DEBUG_INSECURE_HTTP_DSN", "")
	config := acmehub.MustParseDSN("acmehub://" + testConsumerID + ":token@acme.example.com")
	if config.ConsumerID != testConsumerID {
		t.Fatalf("ConsumerID = %q", config.ConsumerID)
	}

	defer func() {
		recovered := recover()
		if recovered == nil {
			t.Fatal("MustParseDSN did not panic")
		}
		if strings.Contains(fmt.Sprint(recovered), "supersecret") {
			t.Fatalf("panic leaked token: %v", recovered)
		}
	}()
	acmehub.MustParseDSN("acmehub://not-a-uuid:supersecret@acme.example.com")
}

func checkDSNIssueSignature(func(context.Context, string, string, []string) (*acmehub.Certificate, error)) {
}

func TestDSNClientCompatibility(t *testing.T) {
	t.Setenv("ACMEHUB_DEBUG_INSECURE_HTTP_DSN", "")
	config := acmehub.MustParseDSN("acmehub://" + testConsumerID + ":token@acme.example.com")
	client, err := acmehub.New(acmehub.Config{})
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	// Compile-time conversion proves the neutral fields still map directly to
	// the existing Issue signature. Deliberately do not invoke a network call.
	checkDSNIssueSignature(client.Issue)
	if config.Endpoint == "" || config.Token == "" {
		t.Fatal("DSNConfig did not map to Client.Issue")
	}
}

// TestREADMEExamples covers literal DSNs used by README prose, error rows, and
// SDK mapping in addition to the executable Example functions.
func TestREADMEExamples(t *testing.T) {
	t.Setenv("ACMEHUB_DEBUG_INSECURE_HTTP_DSN", "")
	config, err := acmehub.ParseDSN("acmehub://" + testConsumerID + ":s3cr3t@acme.geektr.cloud")
	if err != nil {
		t.Fatal(err)
	}
	if config.Endpoint != "https://acme.geektr.cloud" || config.Token != "s3cr3t" {
		t.Fatalf("README config = %#v", config)
	}
	if config.String() != "acmehub://"+testConsumerID+":xxxxx@acme.geektr.cloud" {
		t.Fatalf("README redaction = %q", config.String())
	}

	if _, err := acmehub.ParseDSN("acmehub://not-a-uuid:token@acme.geektr.cloud"); !errors.Is(err, acmehub.ErrInvalidConsumerID) {
		t.Fatalf("README consumer-ID error = %v", err)
	}
	if _, err := acmehub.ParseDSN("acmehub://" + testConsumerID + ":@acme.geektr.cloud"); !errors.Is(err, acmehub.ErrInvalidToken) {
		t.Fatalf("README token error = %v", err)
	}
	if _, err := acmehub.ParseDSN("acmehub://" + testConsumerID + ":token@bad_host"); !errors.Is(err, acmehub.ErrInvalidHost) {
		t.Fatalf("README host error = %v", err)
	}
	if _, err := acmehub.ParseDSN("acmehub://" + testConsumerID + ":token@acme.geektr.cloud:"); !errors.Is(err, acmehub.ErrInvalidPort) {
		t.Fatalf("README port error = %v", err)
	}
	if _, err := acmehub.ParseDSN("https://" + testConsumerID + ":token@acme.geektr.cloud"); !errors.Is(err, acmehub.ErrInvalidDSN) {
		t.Fatalf("README scheme error = %v", err)
	}
}

func FuzzParseDSN(f *testing.F) {
	for _, seed := range []string{
		"acmehub://" + testConsumerID + ":token@acme.example.com",
		"acmehub://" + testConsumerID + ":p%40ss@[::1]:8443",
		"acmehub://" + testConsumerID + ":bad%zz@acme.example.com",
		"acmehub://" + testConsumerID + ":token@acme.example.com#",
		"",
	} {
		f.Add(seed)
	}
	f.Fuzz(func(t *testing.T, input string) {
		t.Setenv("ACMEHUB_DEBUG_INSECURE_HTTP_DSN", "")
		config, err := acmehub.ParseDSN(input)
		if err == nil && config == nil {
			t.Fatal("ParseDSN returned a nil config without an error")
		}
	})
}
