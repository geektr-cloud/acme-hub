package acmehub

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/json"
	"encoding/pem"
	"errors"
	"math/big"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	sdk "github.com/geektr-cloud/acme-hub/integrations/acmehub-sdk"
)

func TestNewSDKClientEnv(t *testing.T) {
	tests := []struct {
		name    string
		proxy   string
		allow   string
		wantErr bool
	}{
		{name: "empty"},
		{name: "allow true", allow: "true"},
		{name: "allow false", allow: "false"},
		{name: "invalid allow", allow: "not-a-bool", wantErr: true},
		{name: "proxy", proxy: "http://proxy.example:8080"},
		{name: "proxy with insecure exception", proxy: "http://proxy.example:8080", allow: "true", wantErr: true},
		{name: "unsupported proxy scheme", proxy: "ftp://proxy.example", wantErr: true},
		{name: "malformed proxy", proxy: "://bad", wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Setenv("ACME_HUB_PROXY", tt.proxy)
			t.Setenv("ACME_HUB_ALLOW_INSECURE_LOOPBACK_HTTP", tt.allow)
			_, err := newSDKClient()
			if (err != nil) != tt.wantErr {
				t.Fatalf("newSDKClient() error = %v, wantErr %v", err, tt.wantErr)
			}
		})
	}
}

func TestResolveDomainWildcard(t *testing.T) {
	p := &AcmeHubProvider{wildcards: map[string]string{
		".example.com":     "*.example.com",
		".foo.example.com": "*.foo.example.com",
	}}
	tests := []struct {
		sni  string
		want string
	}{
		{sni: "www.example.com", want: "*.example.com"},
		{sni: "example.com", want: "example.com"},
		{sni: "a.b.example.com", want: "a.b.example.com"},
		{sni: "www.foo.example.com", want: "*.foo.example.com"},
		{sni: "other.test", want: "other.test"},
	}
	for _, tt := range tests {
		if got := p.resolveDomain(tt.sni); got != tt.want {
			t.Errorf("resolveDomain(%q) = %q, want %q", tt.sni, got, tt.want)
		}
	}
}

func TestCertCache(t *testing.T) {
	cache := newCertCache()
	cert := &tls.Certificate{}

	if _, ok := cache.Get("example.com"); ok {
		t.Fatal("empty cache returned a certificate")
	}

	cache.Set("example.com", cert, 0)
	if _, ok := cache.Get("example.com"); ok {
		t.Fatal("zero max-age entry was cached")
	}

	cache.Set("example.com", cert, -time.Second)
	if _, ok := cache.Get("example.com"); ok {
		t.Fatal("negative max-age entry was cached")
	}

	cache.Set("example.com", cert, time.Hour)
	if got, ok := cache.Get("example.com"); !ok || got != cert {
		t.Fatal("positive max-age entry was not cached")
	}

	cache.entries["example.com"].expiresAt = time.Now().Add(-time.Millisecond)
	if _, ok := cache.Get("example.com"); ok {
		t.Fatal("expired entry was returned")
	}
}

func TestGetCertificateFetchesAndCaches(t *testing.T) {
	material := makeTestMaterial(t, "example.com")
	var hits atomic.Int32
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/pki/v1/certificates/issue" {
			http.NotFound(w, r)
			return
		}
		if got := r.Header.Get("Authorization"); got != "Bearer test-token" {
			t.Errorf("Authorization = %q, want %q", got, "Bearer test-token")
		}
		hits.Add(1)
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "max-age=3600")
		_ = json.NewEncoder(w).Encode(material.response())
	}))
	defer server.Close()

	client, err := sdk.New(sdk.Config{HTTPClient: server.Client()})
	if err != nil {
		t.Fatalf("sdk.New: %v", err)
	}
	p := &AcmeHubProvider{
		cfg:       ProfileConfig{Endpoint: server.URL, Token: "test-token"},
		cache:     newCertCache(),
		wildcards: map[string]string{},
		client:    client,
	}
	hello := &tls.ClientHelloInfo{ServerName: "example.com"}

	cert, err := p.GetCertificate(context.Background(), hello)
	if err != nil {
		t.Fatalf("GetCertificate: %v", err)
	}
	if cert == nil || len(cert.Certificate) == 0 {
		t.Fatal("GetCertificate returned no certificate material")
	}
	if hits.Load() != 1 {
		t.Fatalf("server hits = %d, want 1", hits.Load())
	}

	// The response max-age must have cached the certificate, so a second
	// handshake succeeds without using the (cancelled) context or network.
	cancelled, cancel := context.WithCancel(context.Background())
	cancel()
	cached, err := p.GetCertificate(cancelled, hello)
	if err != nil {
		t.Fatalf("cached GetCertificate: %v", err)
	}
	if cached == nil || len(cached.Certificate) == 0 {
		t.Fatal("cached GetCertificate returned no certificate material")
	}
	if hits.Load() != 1 {
		t.Fatalf("server hits after cache hit = %d, want 1", hits.Load())
	}
}

func TestGetCertificateContextCancellation(t *testing.T) {
	material := makeTestMaterial(t, "example.com")
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(material.response())
	}))
	defer server.Close()

	client, err := sdk.New(sdk.Config{HTTPClient: server.Client()})
	if err != nil {
		t.Fatalf("sdk.New: %v", err)
	}
	p := &AcmeHubProvider{
		cfg:       ProfileConfig{Endpoint: server.URL, Token: "test-token"},
		cache:     newCertCache(),
		wildcards: map[string]string{},
		client:    client,
	}

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err = p.GetCertificate(ctx, &tls.ClientHelloInfo{ServerName: "example.com"})
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("GetCertificate error = %v, want context.Canceled", err)
	}
}

func TestNilClientFallbackUsesSecurePolicy(t *testing.T) {
	p := &AcmeHubProvider{
		cfg: ProfileConfig{Endpoint: "http://acme.example.com", Token: "test-token"},
	}
	_, _, err := p.fetchCert(context.Background(), "example.com")
	if !errors.Is(err, sdk.ErrInsecureEndpoint) {
		t.Fatalf("fetchCert error = %v, want ErrInsecureEndpoint", err)
	}
}

type testMaterial struct {
	commonName string
	domains    []string
	notBefore  time.Time
	notAfter   time.Time
	privateKey string
	cert       string
	fullchain  string
}

type testIssueResponse struct {
	CommonName  string   `json:"commonName"`
	SANs        []string `json:"sans"`
	PrivateKey  string   `json:"privateKey"`
	Certificate string   `json:"certificate"`
	Chain       string   `json:"chain"`
	Fullchain   string   `json:"fullchain"`
	NotBefore   string   `json:"notBefore"`
	NotAfter    string   `json:"notAfter"`
}

// makeTestMaterial builds a self-signed leaf certificate the SDK accepts.
func makeTestMaterial(t *testing.T, domains ...string) testMaterial {
	t.Helper()

	now := time.Now().UTC().Truncate(time.Second)
	notBefore := now.Add(-time.Hour)
	notAfter := now.Add(24 * time.Hour)

	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatalf("generate key: %v", err)
	}
	serial, err := rand.Int(rand.Reader, new(big.Int).Lsh(big.NewInt(1), 128))
	if err != nil {
		t.Fatalf("generate serial: %v", err)
	}
	template := &x509.Certificate{
		SerialNumber: serial,
		Subject:      pkix.Name{CommonName: domains[0]},
		NotBefore:    notBefore,
		NotAfter:     notAfter,
		DNSNames:     domains,
		KeyUsage:     x509.KeyUsageDigitalSignature,
		ExtKeyUsage:  []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
	}
	der, err := x509.CreateCertificate(rand.Reader, template, template, &key.PublicKey, key)
	if err != nil {
		t.Fatalf("create certificate: %v", err)
	}
	keyDER, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		t.Fatalf("marshal key: %v", err)
	}

	certPEM := string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}))
	return testMaterial{
		commonName: domains[0],
		domains:    domains,
		notBefore:  notBefore,
		notAfter:   notAfter,
		privateKey: string(pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: keyDER})),
		cert:       certPEM,
		fullchain:  certPEM,
	}
}

func (m testMaterial) response() testIssueResponse {
	return testIssueResponse{
		CommonName:  m.commonName,
		SANs:        m.domains,
		PrivateKey:  m.privateKey,
		Certificate: m.cert,
		Chain:       "",
		Fullchain:   m.fullchain,
		NotBefore:   m.notBefore.Format(time.RFC3339Nano),
		NotAfter:    m.notAfter.Format(time.RFC3339Nano),
	}
}
