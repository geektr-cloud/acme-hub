package acmehub_test

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
	"time"

	acmehub "github.com/geektr-cloud/acme-hub/integrations/acmehub-sdk"
)

func TestNewValidation(t *testing.T) {
	parse := func(t *testing.T, raw string) *url.URL {
		t.Helper()
		parsed, err := url.Parse(raw)
		if err != nil {
			t.Fatalf("url.Parse(%q): %v", raw, err)
		}
		return parsed
	}

	tests := []struct {
		name    string
		config  acmehub.Config
		wantErr bool
	}{
		{name: "zero value", config: acmehub.Config{}},
		{name: "explicit 180s", config: acmehub.Config{Timeout: 180 * time.Second}},
		{name: "negative timeout", config: acmehub.Config{Timeout: -time.Second}, wantErr: true},
		{name: "http proxy", config: acmehub.Config{Proxy: parse(t, "http://127.0.0.1:8080")}},
		{name: "https proxy", config: acmehub.Config{Proxy: parse(t, "https://proxy.example.com:8443")}},
		{name: "socks5 proxy", config: acmehub.Config{Proxy: parse(t, "socks5://127.0.0.1:1080")}},
		{name: "socks4 proxy", config: acmehub.Config{Proxy: parse(t, "socks4://127.0.0.1:1080")}, wantErr: true},
		{name: "proxy missing host", config: acmehub.Config{Proxy: parse(t, "http://")}, wantErr: true},
		{name: "insecure loopback with proxy", config: acmehub.Config{
			Proxy:                     parse(t, "http://127.0.0.1:8080"),
			AllowInsecureLoopbackHTTP: true,
		}, wantErr: true},
		{name: "proxy with custom client", config: acmehub.Config{
			Proxy:      parse(t, "http://127.0.0.1:8080"),
			HTTPClient: &http.Client{},
		}, wantErr: true},
		{name: "custom client", config: acmehub.Config{HTTPClient: &http.Client{}}},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			_, err := acmehub.New(test.config)
			if test.wantErr && err == nil {
				t.Fatal("New succeeded, want error")
			}
			if !test.wantErr && err != nil {
				t.Fatalf("New: %v", err)
			}
		})
	}
}

func TestIssueUsesConfiguredProxy(t *testing.T) {
	received := make(chan string, 1)
	proxy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		received <- r.Host
		w.WriteHeader(http.StatusForbidden)
	}))
	t.Cleanup(proxy.Close)

	proxyURL, err := url.Parse(proxy.URL)
	if err != nil {
		t.Fatalf("url.Parse: %v", err)
	}
	client, err := acmehub.New(acmehub.Config{Proxy: proxyURL, Timeout: 5 * time.Second})
	if err != nil {
		t.Fatalf("New: %v", err)
	}

	if _, err := client.Issue(t.Context(), "https://example.com", "token", []string{"example.com"}); err == nil {
		t.Fatal("Issue succeeded, want proxy failure")
	}

	select {
	case host := <-received:
		if host != "example.com:443" {
			t.Fatalf("proxy saw host %q, want example.com:443", host)
		}
	default:
		t.Fatal("configured proxy was not contacted")
	}
}

func TestIssuePreservesCustomHTTPClientTransport(t *testing.T) {
	material := makeCertificate(t, certOptions{domains: []string{"example.com"}})
	server := httptest.NewTLSServer(serveResponse(material.response(), ""))
	t.Cleanup(server.Close)

	original := server.Client()
	original.CheckRedirect = nil
	original.Timeout = 0

	client, err := acmehub.New(acmehub.Config{HTTPClient: original})
	if err != nil {
		t.Fatalf("New: %v", err)
	}

	certificate, err := client.Issue(t.Context(), server.URL, "token", []string{"example.com"})
	if err != nil {
		t.Fatalf("Issue with preserved TLS roots: %v", err)
	}
	if certificate == nil {
		t.Fatal("Issue returned a nil certificate")
	}
	if original.CheckRedirect != nil {
		t.Fatal("New mutated the caller's CheckRedirect")
	}
	if original.Timeout != 0 {
		t.Fatalf("New mutated the caller's Timeout to %s", original.Timeout)
	}
}

func TestCustomHTTPClientStillRefusesRedirects(t *testing.T) {
	var targetHits int
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/target" {
			targetHits++
			w.WriteHeader(http.StatusOK)
			return
		}
		http.Redirect(w, r, "/target", http.StatusFound)
	}))
	t.Cleanup(server.Close)

	original := server.Client()
	client, err := acmehub.New(acmehub.Config{HTTPClient: original})
	if err != nil {
		t.Fatalf("New: %v", err)
	}

	_, err = client.Issue(t.Context(), server.URL, "token", []string{"example.com"})
	if !errors.Is(err, acmehub.ErrRedirectBlocked) {
		t.Fatalf("error = %v, want ErrRedirectBlocked", err)
	}
	if targetHits != 0 {
		t.Fatal("redirect target was contacted")
	}
}
