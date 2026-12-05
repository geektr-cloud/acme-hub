package acmehub_test

import (
	"errors"
	"net"
	"testing"
	"time"

	acmehub "github.com/geektr-cloud/acme-hub/integrations/acmehub-sdk"
)

func TestIssueCertificateValidation(t *testing.T) {
	good := makeCertificate(t, certOptions{domains: []string{"example.com"}})
	other := makeCertificate(t, certOptions{domains: []string{"other.example"}})
	expired := makeCertificate(t, certOptions{
		domains:   []string{"example.com"},
		notBefore: time.Now().Add(-2 * time.Hour),
		notAfter:  time.Now().Add(-time.Hour),
	})
	notYetValid := makeCertificate(t, certOptions{
		domains:   []string{"example.com"},
		notBefore: time.Now().Add(time.Hour),
		notAfter:  time.Now().Add(2 * time.Hour),
	})

	tests := []struct {
		name     string
		material testMaterial
		domains  []string
		mutate   func(*testIssueResponse)
		wantErr  error
	}{
		{name: "valid", material: good, domains: []string{"example.com"}},
		{name: "empty chain is accepted", material: good, domains: []string{"example.com"}, mutate: func(response *testIssueResponse) {
			response.Chain = ""
		}},
		{name: "missing private key", material: good, domains: []string{"example.com"}, mutate: func(response *testIssueResponse) {
			response.PrivateKey = ""
		}, wantErr: acmehub.ErrInvalidCertificate},
		{name: "missing certificate", material: good, domains: []string{"example.com"}, mutate: func(response *testIssueResponse) {
			response.Certificate = ""
		}, wantErr: acmehub.ErrInvalidCertificate},
		{name: "missing fullchain", material: good, domains: []string{"example.com"}, mutate: func(response *testIssueResponse) {
			response.Fullchain = ""
		}, wantErr: acmehub.ErrInvalidCertificate},
		{name: "invalid fullchain PEM", material: good, domains: []string{"example.com"}, mutate: func(response *testIssueResponse) {
			response.Fullchain = "not a certificate"
		}, wantErr: acmehub.ErrInvalidCertificate},
		{name: "invalid certificate PEM", material: good, domains: []string{"example.com"}, mutate: func(response *testIssueResponse) {
			response.Certificate = "not a certificate"
		}, wantErr: acmehub.ErrInvalidCertificate},
		{name: "key mismatch", material: good, domains: []string{"example.com"}, mutate: func(response *testIssueResponse) {
			response.PrivateKey = other.privateKeyPEM
		}, wantErr: acmehub.ErrInvalidCertificate},
		{name: "certificate does not match fullchain", material: good, domains: []string{"example.com"}, mutate: func(response *testIssueResponse) {
			response.Certificate = other.certificatePEM
		}, wantErr: acmehub.ErrInvalidCertificate},
		{name: "expired", material: expired, domains: []string{"example.com"}, wantErr: acmehub.ErrInvalidCertificate},
		{name: "not yet valid", material: notYetValid, domains: []string{"example.com"}, wantErr: acmehub.ErrInvalidCertificate},
		{name: "notBefore mismatch", material: good, domains: []string{"example.com"}, mutate: func(response *testIssueResponse) {
			response.NotBefore = good.notBefore.Add(time.Hour).UTC().Format(time.RFC3339Nano)
		}, wantErr: acmehub.ErrInvalidCertificate},
		{name: "notAfter mismatch", material: good, domains: []string{"example.com"}, mutate: func(response *testIssueResponse) {
			response.NotAfter = good.notAfter.Add(time.Hour).UTC().Format(time.RFC3339Nano)
		}, wantErr: acmehub.ErrInvalidCertificate},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			response := test.material.response()
			if test.mutate != nil {
				test.mutate(&response)
			}
			server := newLoopbackServer(t, serveResponse(response, ""))
			client := newClient(t)

			_, err := client.Issue(t.Context(), server.URL, "token", test.domains)
			if test.wantErr == nil {
				if err != nil {
					t.Fatalf("Issue: %v", err)
				}
				return
			}
			if !errors.Is(err, test.wantErr) {
				t.Fatalf("error = %v, want %v", err, test.wantErr)
			}
		})
	}
}

func TestIssueDomainCoverage(t *testing.T) {
	concrete := makeCertificate(t, certOptions{domains: []string{"example.com"}})
	wildcard := makeCertificate(t, certOptions{domains: []string{"*.example.com", "example.com"}})
	wildcardOnly := makeCertificate(t, certOptions{domains: []string{"*.example.com"}})
	anotherWildcard := makeCertificate(t, certOptions{domains: []string{"*.example.org"}})
	ip := makeCertificate(t, certOptions{ips: []net.IP{net.ParseIP("127.0.0.1")}})

	tests := []struct {
		name     string
		material testMaterial
		domains  []string
		wantErr  error
	}{
		{name: "exact", material: concrete, domains: []string{"example.com"}},
		{name: "multiple names", material: wildcard, domains: []string{"example.com", "*.example.com"}},
		{name: "wildcard expands one label", material: wildcardOnly, domains: []string{"api.example.com"}},
		{name: "wildcard exact request", material: wildcardOnly, domains: []string{"*.example.com"}},
		{name: "wildcard does not span labels", material: wildcardOnly, domains: []string{"api.eu.example.com"}, wantErr: acmehub.ErrDomainNotCovered},
		{name: "concrete does not satisfy wildcard request", material: concrete, domains: []string{"*.example.com"}, wantErr: acmehub.ErrDomainNotCovered},
		{name: "wrong apex", material: concrete, domains: []string{"example.org"}, wantErr: acmehub.ErrDomainNotCovered},
		{name: "wrong wildcard", material: anotherWildcard, domains: []string{"*.example.com"}, wantErr: acmehub.ErrDomainNotCovered},
		{name: "one of many missing", material: concrete, domains: []string{"example.com", "example.org"}, wantErr: acmehub.ErrDomainNotCovered},
		{name: "ip address", material: ip, domains: []string{"127.0.0.1"}},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			server := newLoopbackServer(t, serveResponse(test.material.response(), ""))
			client := newClient(t)

			certificate, err := client.Issue(t.Context(), server.URL, "token", test.domains)
			if test.wantErr != nil {
				if !errors.Is(err, test.wantErr) {
					t.Fatalf("error = %v, want %v", err, test.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatalf("Issue: %v", err)
			}
			if certificate == nil {
				t.Fatal("Issue returned a nil certificate")
			}
		})
	}
}
