package acmehub

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"sync/atomic"
	"testing"
	"time"

	"github.com/geektr-cloud/acme-hub/integrations/kubernetes/internal/testutil"
)

func TestParseProxy(t *testing.T) {
	tests := []struct {
		name    string
		raw     string
		want    string
		wantErr bool
	}{
		{name: "empty", raw: ""},
		{name: "http", raw: "http://proxy.example:8080", want: "http://proxy.example:8080"},
		{name: "https", raw: "https://user:pass@proxy.example:8443", want: "https://user:pass@proxy.example:8443"},
		{name: "socks5", raw: "socks5://proxy.example:1080", want: "socks5://proxy.example:1080"},
		{name: "malformed", raw: "://bad", wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := ParseProxy(tt.raw)
			if (err != nil) != tt.wantErr {
				t.Fatalf("ParseProxy() error = %v, wantErr %v", err, tt.wantErr)
			}
			if tt.wantErr {
				return
			}
			if tt.want == "" {
				if got != nil {
					t.Fatalf("ParseProxy() = %v, want nil", got)
				}
				return
			}
			if got == nil || got.String() != tt.want {
				t.Fatalf("ParseProxy() = %v, want %s", got, tt.want)
			}
		})
	}
}

func TestParseAllowInsecureLoopbackHTTP(t *testing.T) {
	tests := []struct {
		name    string
		raw     string
		want    bool
		wantErr bool
	}{
		{name: "empty", raw: ""},
		{name: "spaces", raw: "   "},
		{name: "true", raw: "true", want: true},
		{name: "1", raw: "1", want: true},
		{name: "false", raw: "false"},
		{name: "0", raw: "0"},
		{name: "invalid", raw: "yes-please", wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := ParseAllowInsecureLoopbackHTTP(tt.raw)
			if (err != nil) != tt.wantErr {
				t.Fatalf("ParseAllowInsecureLoopbackHTTP() error = %v, wantErr %v", err, tt.wantErr)
			}
			if got != tt.want {
				t.Fatalf("ParseAllowInsecureLoopbackHTTP() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestEndpointPolicy(t *testing.T) {
	tests := []struct {
		name          string
		endpoint      string
		allowInsecure bool
		wantErr       bool
	}{
		{name: "https", endpoint: "https://acme.example.com"},
		{name: "https with path", endpoint: "https://acme.example.com/pki/v1/certificates/issue"},
		{name: "http rejected by default", endpoint: "http://acme.example.com", wantErr: true},
		{name: "http localhost rejected by default", endpoint: "http://localhost:8080", wantErr: true},
		{name: "http loopback v4 rejected by default", endpoint: "http://127.0.0.1:8080", wantErr: true},
		{name: "http loopback v6 rejected by default", endpoint: "http://[::1]:8080", wantErr: true},
		{name: "http localhost allowed by policy", endpoint: "http://localhost:8080", allowInsecure: true},
		{name: "http loopback v4 allowed by policy", endpoint: "http://127.0.0.1:8080", allowInsecure: true},
		{name: "http loopback v6 allowed by policy", endpoint: "http://[::1]:8080", allowInsecure: true},
		{name: "http other host still rejected", endpoint: "http://acme.example.com", allowInsecure: true, wantErr: true},
		{name: "http localhost lookalike rejected", endpoint: "http://localhost.example.com", allowInsecure: true, wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if err := IsEndpointAllowed(tt.endpoint, nil, tt.allowInsecure); (err != nil) != tt.wantErr {
				t.Fatalf("IsEndpointAllowed(%q, allowInsecure=%v) error = %v, wantErr %v",
					tt.endpoint, tt.allowInsecure, err, tt.wantErr)
			}
		})
	}
}

func TestAllowedEndpoints(t *testing.T) {
	allowed, err := ParseAllowedEndpoints(
		"https://a.example, https://b.example:8443, https://a.example/, http://localhost:8080, http://127.0.0.1:8080",
		true,
	)
	if err != nil {
		t.Fatal(err)
	}
	if len(allowed) != 4 {
		t.Fatalf("allowed = %v, want 4 deduplicated origins", allowed)
	}
	for _, endpoint := range []string{
		"https://a.example",
		"https://a.example/pki/v1/certificates/issue",
		"https://b.example:8443",
		"http://localhost:8080/pki/v1/certificates/issue",
		"http://127.0.0.1:8080",
	} {
		if err := IsEndpointAllowed(endpoint, allowed, true); err != nil {
			t.Errorf("IsEndpointAllowed(%q) = %v", endpoint, err)
		}
	}
	if err := IsEndpointAllowed("https://c.example", allowed, true); err == nil {
		t.Fatal("expected endpoint outside allowlist to fail")
	}
	if err := IsEndpointAllowed("https://a.example:8443", allowed, true); err == nil {
		t.Fatal("expected mismatched port to fail")
	}
	if err := IsEndpointAllowed("http://localhost:8080", allowed, false); err == nil {
		t.Fatal("expected insecure endpoint to fail when the flag is off")
	}
	if err := IsEndpointAllowed("https://c.example", nil, false); err != nil {
		t.Fatalf("empty allowlist rejected HTTPS endpoint: %v", err)
	}
	if err := IsEndpointAllowed("http://c.example", nil, false); err == nil {
		t.Fatal("empty allowlist rejected the HTTPS policy")
	}
	if _, err := ParseAllowedEndpoints("https://a.example/path", false); err == nil {
		t.Fatal("expected allowlist path to be rejected")
	}
	if _, err := ParseAllowedEndpoints("http://localhost:8080", false); err == nil {
		t.Fatal("expected insecure allowlist entry to be rejected when the flag is off")
	}
}

func TestNewValidatesConfig(t *testing.T) {
	proxy, err := url.Parse("http://proxy.example:8080")
	if err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		name    string
		cfg     Config
		wantErr bool
	}{
		{name: "default"},
		{name: "timeout", cfg: Config{IssueTimeout: 30 * time.Second}},
		{name: "insecure loopback", cfg: Config{AllowInsecureLoopbackHTTP: true}},
		{name: "proxy", cfg: Config{Proxy: proxy}},
		{name: "negative timeout", cfg: Config{IssueTimeout: -time.Second}, wantErr: true},
		{
			name:    "proxy with insecure loopback",
			cfg:     Config{Proxy: proxy, AllowInsecureLoopbackHTTP: true},
			wantErr: true,
		},
		{
			name:    "proxy with custom client",
			cfg:     Config{Proxy: proxy, HTTPClient: &http.Client{}},
			wantErr: true,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if _, err := New(tt.cfg); (err != nil) != tt.wantErr {
				t.Fatalf("New() error = %v, wantErr %v", err, tt.wantErr)
			}
		})
	}
}

func TestIssueRejectsEndpointOutsideAllowlist(t *testing.T) {
	var hits atomic.Int32
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
	}))
	defer server.Close()

	client, err := New(Config{
		AllowedEndpoints: []string{"https://other.example"},
		HTTPClient:       server.Client(),
	})
	if err != nil {
		t.Fatal(err)
	}

	if _, err := client.Issue(context.Background(), server.URL, "token", []string{"example.com"}); err == nil {
		t.Fatal("expected allowlist rejection")
	}
	if hits.Load() != 0 {
		t.Fatalf("disallowed endpoint made %d network calls", hits.Load())
	}
}

func TestIssueDelegatesToSDK(t *testing.T) {
	fullchain, privateKey, notBefore, notAfter, err := testutil.Certificate([]string{"example.com"})
	if err != nil {
		t.Fatal(err)
	}

	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			t.Errorf("expected POST, got %s", r.Method)
		}
		if r.URL.Path != "/pki/v1/certificates/issue" {
			t.Errorf("unexpected path: %s", r.URL.Path)
		}
		if r.Header.Get("Authorization") != "Bearer test-token" {
			t.Errorf("unexpected auth header: %s", r.Header.Get("Authorization"))
		}

		var body map[string]any
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Errorf("decode body: %v", err)
		}
		domains, ok := body["domains"].([]any)
		if !ok || len(domains) != 1 || domains[0] != "example.com" {
			t.Errorf("unexpected domains: %v", body["domains"])
		}

		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "max-age=3600")
		if err := json.NewEncoder(w).Encode(map[string]any{
			"commonName":  "example.com",
			"sans":        []string{"example.com"},
			"privateKey":  privateKey,
			"certificate": fullchain,
			"chain":       fullchain,
			"fullchain":   fullchain,
			"notBefore":   notBefore.Format(time.RFC3339),
			"notAfter":    notAfter.Format(time.RFC3339),
		}); err != nil {
			t.Errorf("encode response: %v", err)
		}
	}))
	defer server.Close()

	client, err := New(Config{
		AllowedEndpoints: []string{server.URL},
		HTTPClient:       server.Client(),
		IssueTimeout:     30 * time.Second,
	})
	if err != nil {
		t.Fatal(err)
	}

	resp, err := client.Issue(context.Background(), server.URL, "test-token", []string{"example.com"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if resp.CommonName != "example.com" {
		t.Errorf("expected commonName example.com, got %s", resp.CommonName)
	}
	if resp.Fullchain != fullchain {
		t.Error("fullchain mismatch")
	}
	if !resp.NotBefore.Equal(notBefore) || !resp.NotAfter.Equal(notAfter) {
		t.Errorf("validity mismatch: got %v..%v, want %v..%v",
			resp.NotBefore, resp.NotAfter, notBefore, notAfter)
	}
	if resp.MaxAge != time.Hour {
		t.Errorf("MaxAge = %v, want %v", resp.MaxAge, time.Hour)
	}
}
