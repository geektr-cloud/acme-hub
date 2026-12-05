package acmehub_test

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/json"
	"encoding/pem"
	"math/big"
	"net"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	acmehub "github.com/geektr-cloud/acme-hub/integrations/acmehub-sdk"
)

type certOptions struct {
	domains    []string
	ips        []net.IP
	commonName string
	notBefore  time.Time
	notAfter   time.Time
}

type testMaterial struct {
	commonName     string
	domains        []string
	notBefore      time.Time
	notAfter       time.Time
	privateKeyPEM  string
	certificatePEM string
	chainPEM       string
	fullchainPEM   string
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

func makeCertificate(t *testing.T, options certOptions) testMaterial {
	t.Helper()

	now := time.Now().Truncate(time.Second)
	if len(options.domains) == 0 && len(options.ips) == 0 {
		options.domains = []string{"example.com"}
	}
	if options.commonName == "" {
		if len(options.domains) > 0 {
			options.commonName = options.domains[0]
		} else if len(options.ips) > 0 {
			options.commonName = options.ips[0].String()
		}
	}
	if options.notBefore.IsZero() {
		options.notBefore = now.Add(-time.Hour)
	}
	if options.notAfter.IsZero() {
		options.notAfter = now.Add(24 * time.Hour)
	}

	caKey, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatalf("generate CA key: %v", err)
	}
	caTemplate := &x509.Certificate{
		SerialNumber:          randomSerial(t),
		Subject:               pkix.Name{CommonName: "acmehub test CA"},
		NotBefore:             options.notBefore.Add(-time.Hour),
		NotAfter:              options.notAfter.Add(time.Hour),
		IsCA:                  true,
		BasicConstraintsValid: true,
		KeyUsage:              x509.KeyUsageCertSign | x509.KeyUsageDigitalSignature,
	}
	caDER, err := x509.CreateCertificate(rand.Reader, caTemplate, caTemplate, &caKey.PublicKey, caKey)
	if err != nil {
		t.Fatalf("create CA certificate: %v", err)
	}
	caCert, err := x509.ParseCertificate(caDER)
	if err != nil {
		t.Fatalf("parse CA certificate: %v", err)
	}

	leafKey, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatalf("generate leaf key: %v", err)
	}
	leafTemplate := &x509.Certificate{
		SerialNumber: randomSerial(t),
		Subject:      pkix.Name{CommonName: options.commonName},
		NotBefore:    options.notBefore,
		NotAfter:     options.notAfter,
		DNSNames:     append([]string(nil), options.domains...),
		IPAddresses:  append([]net.IP(nil), options.ips...),
		KeyUsage:     x509.KeyUsageDigitalSignature,
		ExtKeyUsage:  []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
	}
	leafDER, err := x509.CreateCertificate(rand.Reader, leafTemplate, caCert, &leafKey.PublicKey, caKey)
	if err != nil {
		t.Fatalf("create leaf certificate: %v", err)
	}
	keyDER, err := x509.MarshalPKCS8PrivateKey(leafKey)
	if err != nil {
		t.Fatalf("marshal leaf key: %v", err)
	}

	leafPEM := pemString("CERTIFICATE", leafDER)
	chainPEM := pemString("CERTIFICATE", caDER)
	return testMaterial{
		commonName:     options.commonName,
		domains:        append([]string(nil), options.domains...),
		notBefore:      options.notBefore,
		notAfter:       options.notAfter,
		privateKeyPEM:  pemString("PRIVATE KEY", keyDER),
		certificatePEM: leafPEM,
		chainPEM:       chainPEM,
		fullchainPEM:   leafPEM + chainPEM,
	}
}

func (m testMaterial) response() testIssueResponse {
	return testIssueResponse{
		CommonName:  m.commonName,
		SANs:        append([]string(nil), m.domains...),
		PrivateKey:  m.privateKeyPEM,
		Certificate: m.certificatePEM,
		Chain:       m.chainPEM,
		Fullchain:   m.fullchainPEM,
		NotBefore:   m.notBefore.UTC().Format(time.RFC3339Nano),
		NotAfter:    m.notAfter.UTC().Format(time.RFC3339Nano),
	}
}

func pemString(blockType string, der []byte) string {
	return string(pem.EncodeToMemory(&pem.Block{Type: blockType, Bytes: der}))
}

func randomSerial(t *testing.T) *big.Int {
	t.Helper()
	serial, err := rand.Int(rand.Reader, new(big.Int).Lsh(big.NewInt(1), 128))
	if err != nil {
		t.Fatalf("generate serial: %v", err)
	}
	return serial
}

func serveResponse(response testIssueResponse, cacheControl string) http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if cacheControl != "" {
			w.Header().Set("Cache-Control", cacheControl)
		}
		if err := json.NewEncoder(w).Encode(response); err != nil {
			panic(err)
		}
	}
}

func newLoopbackServer(t *testing.T, handler http.Handler) *httptest.Server {
	t.Helper()
	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)
	return server
}

func newClient(t *testing.T) *acmehub.Client {
	t.Helper()
	client, err := acmehub.New(acmehub.Config{AllowInsecureLoopbackHTTP: true})
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	return client
}
