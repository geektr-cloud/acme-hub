package acmehub_test

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	acmehub "github.com/geektr-cloud/acme-hub/integrations/acmehub-sdk"
)

func TestParseEndpointPolicy(t *testing.T) {
	tests := []struct {
		name     string
		endpoint string
		allow    bool
		wantPath string
		wantErr  error
	}{
		{name: "https", endpoint: "https://acme.example.com", wantPath: ""},
		{name: "https root slash", endpoint: "https://acme.example.com/", wantPath: ""},
		{name: "https base", endpoint: "https://acme.example.com/base", wantPath: "/base"},
		{name: "https base trailing", endpoint: "https://acme.example.com/base/", wantPath: "/base"},
		{name: "https base double trailing", endpoint: "https://acme.example.com/base//", wantPath: "/base"},
		{name: "https port", endpoint: "https://acme.example.com:8443", wantPath: ""},
		{name: "https ipv6", endpoint: "https://[2001:db8::1]:8443/base/", wantPath: "/base"},
		{name: "http localhost allowed", endpoint: "http://localhost:8080", allow: true},
		{name: "http localhost uppercase", endpoint: "http://LOCALHOST", allow: true},
		{name: "http loopback v4 allowed", endpoint: "http://127.0.0.2", allow: true},
		{name: "http loopback v6 allowed", endpoint: "http://[::1]:8080", allow: true},
		{name: "http rejected", endpoint: "http://acme.example.com", wantErr: acmehub.ErrInsecureEndpoint},
		{name: "http loopback not enabled", endpoint: "http://127.0.0.1", wantErr: acmehub.ErrInsecureEndpoint},
		{name: "http localhost suffix", endpoint: "http://localhost.evil.com", allow: true, wantErr: acmehub.ErrInsecureEndpoint},
		{name: "http resolving name", endpoint: "http://127.0.0.1.nip.io", allow: true, wantErr: acmehub.ErrInsecureEndpoint},
		{name: "http public ip", endpoint: "http://8.8.8.8", allow: true, wantErr: acmehub.ErrInsecureEndpoint},
		{name: "userinfo", endpoint: "https://user:pass@acme.example.com", wantErr: acmehub.ErrInvalidEndpoint},
		{name: "query", endpoint: "https://acme.example.com?x=1", wantErr: acmehub.ErrInvalidEndpoint},
		{name: "fragment", endpoint: "https://acme.example.com#fragment", wantErr: acmehub.ErrInvalidEndpoint},
		{name: "empty", endpoint: "", wantErr: acmehub.ErrInvalidEndpoint},
		{name: "blank", endpoint: "   ", wantErr: acmehub.ErrInvalidEndpoint},
		{name: "relative", endpoint: "acme.example.com/path", wantErr: acmehub.ErrInvalidEndpoint},
		{name: "ftp", endpoint: "ftp://acme.example.com", wantErr: acmehub.ErrInvalidEndpoint},
		{name: "missing host", endpoint: "https://", wantErr: acmehub.ErrInvalidEndpoint},
		{name: "opaque", endpoint: "https:acme.example.com", wantErr: acmehub.ErrInvalidEndpoint},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			endpoint, err := acmehub.ParseEndpoint(test.endpoint, test.allow)
			if test.wantErr != nil {
				if !errors.Is(err, test.wantErr) {
					t.Fatalf("ParseEndpoint(%q) error = %v, want %v", test.endpoint, err, test.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatalf("ParseEndpoint(%q): %v", test.endpoint, err)
			}
			if endpoint.Path != test.wantPath {
				t.Fatalf("path = %q, want %q", endpoint.Path, test.wantPath)
			}
			if endpoint.RawQuery != "" || endpoint.Fragment != "" || endpoint.User != nil {
				t.Fatalf("endpoint not normalized: %+v", endpoint)
			}
		})
	}
}

func TestIssuePathJoining(t *testing.T) {
	material := makeCertificate(t, certOptions{domains: []string{"example.com"}})

	var mu sync.Mutex
	var paths []string
	server := newLoopbackServer(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		paths = append(paths, r.URL.Path)
		mu.Unlock()
		serveResponse(material.response(), "")(w, r)
	}))

	client := newClient(t)
	bases := []struct {
		base string
		want string
	}{
		{base: "", want: "/pki/v1/certificates/issue"},
		{base: "/", want: "/pki/v1/certificates/issue"},
		{base: "/base", want: "/base/pki/v1/certificates/issue"},
		{base: "/base/", want: "/base/pki/v1/certificates/issue"},
		{base: "/base//", want: "/base/pki/v1/certificates/issue"},
	}
	for _, base := range bases {
		if _, err := client.Issue(t.Context(), server.URL+base.base, "token", []string{"example.com"}); err != nil {
			t.Fatalf("Issue with base %q: %v", base.base, err)
		}
	}

	mu.Lock()
	defer mu.Unlock()
	if len(paths) != len(bases) {
		t.Fatalf("got %d requests, want %d", len(paths), len(bases))
	}
	for index, base := range bases {
		if paths[index] != base.want {
			t.Errorf("base %q produced path %q, want %q", base.base, paths[index], base.want)
		}
	}
}

func TestIssueRejectsInsecureEndpointWithoutNetwork(t *testing.T) {
	var hits atomic.Int32
	server := newLoopbackServer(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		http.NotFound(w, r)
	}))

	client, err := acmehub.New(acmehub.Config{})
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	if _, err := client.Issue(t.Context(), server.URL, "token", []string{"example.com"}); !errors.Is(err, acmehub.ErrInsecureEndpoint) {
		t.Fatalf("Issue error = %v, want ErrInsecureEndpoint", err)
	}
	if hits.Load() != 0 {
		t.Fatalf("server was contacted %d times", hits.Load())
	}
}

func TestIssueRejectsEmptyInputWithoutNetwork(t *testing.T) {
	var hits atomic.Int32
	server := newLoopbackServer(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		http.NotFound(w, r)
	}))
	client := newClient(t)

	tests := []struct {
		name    string
		token   string
		domains []string
	}{
		{name: "empty token", token: "", domains: []string{"example.com"}},
		{name: "blank token", token: "  ", domains: []string{"example.com"}},
		{name: "no domains", token: "token", domains: nil},
		{name: "empty domain", token: "token", domains: []string{""}},
		{name: "blank domain", token: "token", domains: []string{" "}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if _, err := client.Issue(t.Context(), server.URL, test.token, test.domains); err == nil {
				t.Fatal("Issue succeeded, want error")
			}
		})
	}
	if hits.Load() != 0 {
		t.Fatalf("server was contacted %d times", hits.Load())
	}
}

func TestIssueRequestShapeAndMaterial(t *testing.T) {
	material := makeCertificate(t, certOptions{domains: []string{"example.com", "*.example.com"}})
	domains := []string{"example.com", "*.example.com"}

	type captured struct {
		method        string
		path          string
		authorization string
		contentType   string
		accept        string
		body          []byte
	}
	received := make(chan captured, 1)
	server := newLoopbackServer(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		received <- captured{
			method:        r.Method,
			path:          r.URL.Path,
			authorization: r.Header.Get("Authorization"),
			contentType:   r.Header.Get("Content-Type"),
			accept:        r.Header.Get("Accept"),
			body:          body,
		}
		serveResponse(material.response(), "")(w, r)
	}))

	client := newClient(t)
	certificate, err := client.Issue(t.Context(), server.URL+"/base/", "secret-token", domains)
	if err != nil {
		t.Fatalf("Issue: %v", err)
	}

	request := <-received
	if request.method != http.MethodPost {
		t.Errorf("method = %q, want POST", request.method)
	}
	if request.path != "/base/pki/v1/certificates/issue" {
		t.Errorf("path = %q", request.path)
	}
	if request.authorization != "Bearer secret-token" {
		t.Errorf("Authorization = %q", request.authorization)
	}
	if request.contentType != "application/json" {
		t.Errorf("Content-Type = %q", request.contentType)
	}
	if request.accept != "application/json" {
		t.Errorf("Accept = %q", request.accept)
	}
	var payload struct {
		Domains []string `json:"domains"`
	}
	if err := json.Unmarshal(request.body, &payload); err != nil {
		t.Fatalf("decode request body: %v", err)
	}
	if len(payload.Domains) != len(domains) {
		t.Fatalf("domains = %v, want %v", payload.Domains, domains)
	}
	for index := range domains {
		if payload.Domains[index] != domains[index] {
			t.Fatalf("domains = %v, want %v", payload.Domains, domains)
		}
	}

	if certificate.CommonName != material.commonName {
		t.Errorf("CommonName = %q, want %q", certificate.CommonName, material.commonName)
	}
	if len(certificate.SANs) != len(material.domains) {
		t.Errorf("SANs = %v", certificate.SANs)
	}
	if certificate.PrivateKey != material.privateKeyPEM {
		t.Error("PrivateKey was not preserved verbatim")
	}
	if certificate.Certificate != material.certificatePEM {
		t.Error("Certificate was not preserved verbatim")
	}
	if certificate.Chain != material.chainPEM {
		t.Error("Chain was not preserved verbatim")
	}
	if certificate.Fullchain != material.fullchainPEM {
		t.Error("Fullchain was not preserved verbatim")
	}
	if !certificate.NotBefore.Equal(material.notBefore) {
		t.Errorf("NotBefore = %s, want %s", certificate.NotBefore, material.notBefore)
	}
	if !certificate.NotAfter.Equal(material.notAfter) {
		t.Errorf("NotAfter = %s, want %s", certificate.NotAfter, material.notAfter)
	}
}

func TestIssueContextCancellation(t *testing.T) {
	material := makeCertificate(t, certOptions{domains: []string{"example.com"}})
	server := newLoopbackServer(t, serveResponse(material.response(), ""))
	client := newClient(t)

	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := client.Issue(ctx, server.URL, "token", []string{"example.com"}); !errors.Is(err, context.Canceled) {
		t.Fatalf("Issue error = %v, want context.Canceled", err)
	}
}

func TestIssueContextDeadline(t *testing.T) {
	material := makeCertificate(t, certOptions{domains: []string{"example.com"}})
	server := newLoopbackServer(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		time.Sleep(200 * time.Millisecond)
		serveResponse(material.response(), "")(w, r)
	}))
	client := newClient(t)

	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Millisecond)
	defer cancel()
	if _, err := client.Issue(ctx, server.URL, "token", []string{"example.com"}); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("Issue error = %v, want context.DeadlineExceeded", err)
	}
}

func TestIssueHonorsConfiguredTimeout(t *testing.T) {
	material := makeCertificate(t, certOptions{domains: []string{"example.com"}})
	server := newLoopbackServer(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		time.Sleep(300 * time.Millisecond)
		serveResponse(material.response(), "")(w, r)
	}))
	client, err := acmehub.New(acmehub.Config{
		Timeout:                   20 * time.Millisecond,
		AllowInsecureLoopbackHTTP: true,
	})
	if err != nil {
		t.Fatalf("New: %v", err)
	}

	if _, err := client.Issue(t.Context(), server.URL, "token", []string{"example.com"}); err == nil {
		t.Fatal("Issue succeeded, want timeout")
	}
}
