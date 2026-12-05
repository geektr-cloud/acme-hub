package acmehub

import (
	"bytes"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"strings"
	"time"
)

// Certificate is the certificate material returned by the issue endpoint,
// together with metadata parsed from the actual leaf certificate.
type Certificate struct {
	// CommonName is the common name reported by the response, falling back to
	// the leaf certificate when absent.
	CommonName string
	// SANs are the subject alternative names reported by the response, falling
	// back to the leaf certificate when absent.
	SANs []string
	// PrivateKey is the raw PEM private key.
	PrivateKey string
	// Certificate is the raw PEM leaf certificate.
	Certificate string
	// Chain is the raw PEM issuer chain.
	Chain string
	// Fullchain is the raw PEM leaf followed by the chain.
	Fullchain string
	// NotBefore is the leaf certificate's validity start.
	NotBefore time.Time
	// NotAfter is the leaf certificate's validity end.
	NotAfter time.Time
	// MaxAge is the response Cache-Control max-age. It is zero when the header
	// is absent, invalid, non-positive, no-cache or no-store. The package does
	// not implement any caching policy.
	MaxAge time.Duration
}

// issueResponse mirrors the JSON contract of POST /pki/v1/certificates/issue.
type issueResponse struct {
	CommonName  string     `json:"commonName"`
	SANs        []string   `json:"sans"`
	PrivateKey  string     `json:"privateKey"`
	Certificate string     `json:"certificate"`
	Chain       string     `json:"chain"`
	Fullchain   string     `json:"fullchain"`
	NotBefore   *time.Time `json:"notBefore"`
	NotAfter    *time.Time `json:"notAfter"`
}

// decodeCertificate decodes and validates an issue response body.
func decodeCertificate(body []byte, cacheControl string, domains []string) (*Certificate, error) {
	response, err := decodeIssueResponse(body)
	if err != nil {
		return nil, err
	}
	certificate, err := validateMaterial(response, domains, time.Now())
	if err != nil {
		return nil, err
	}
	certificate.MaxAge = parseMaxAge(cacheControl)
	return certificate, nil
}

// decodeIssueResponse decodes exactly one JSON object and rejects trailing
// values.
func decodeIssueResponse(body []byte) (*issueResponse, error) {
	if len(bytes.TrimSpace(body)) == 0 {
		return nil, fmt.Errorf("%w: empty body", ErrMalformedResponse)
	}
	var response issueResponse
	decoder := json.NewDecoder(bytes.NewReader(body))
	if err := decoder.Decode(&response); err != nil {
		return nil, fmt.Errorf("%w: %v", ErrMalformedResponse, err)
	}
	var trailing json.RawMessage
	switch err := decoder.Decode(&trailing); {
	case errors.Is(err, io.EOF):
		return &response, nil
	case err != nil:
		return nil, fmt.Errorf("%w: %v", ErrMalformedResponse, err)
	default:
		return nil, fmt.Errorf("%w: trailing JSON value", ErrMalformedResponse)
	}
}

// validateMaterial validates the response body against the requested domains
// and returns raw material plus metadata parsed from the leaf certificate.
func validateMaterial(response *issueResponse, domains []string, now time.Time) (*Certificate, error) {
	switch {
	case strings.TrimSpace(response.Certificate) == "":
		return nil, fmt.Errorf("%w: certificate is empty", ErrInvalidCertificate)
	case strings.TrimSpace(response.Fullchain) == "":
		return nil, fmt.Errorf("%w: fullchain is empty", ErrInvalidCertificate)
	case strings.TrimSpace(response.PrivateKey) == "":
		return nil, fmt.Errorf("%w: private key is empty", ErrInvalidCertificate)
	}

	pair, err := tls.X509KeyPair([]byte(response.Fullchain), []byte(response.PrivateKey))
	if err != nil {
		return nil, fmt.Errorf("%w: fullchain and private key do not form a pair: %v", ErrInvalidCertificate, err)
	}
	if len(pair.Certificate) == 0 {
		return nil, fmt.Errorf("%w: fullchain contains no certificate", ErrInvalidCertificate)
	}
	leaf, err := x509.ParseCertificate(pair.Certificate[0])
	if err != nil {
		return nil, fmt.Errorf("%w: parse leaf certificate: %v", ErrInvalidCertificate, err)
	}

	// The separate certificate field must identify the same leaf as the
	// fullchain; otherwise the raw material is internally inconsistent.
	block, _ := pem.Decode([]byte(response.Certificate))
	if block == nil || block.Type != "CERTIFICATE" {
		return nil, fmt.Errorf("%w: certificate is not a PEM certificate", ErrInvalidCertificate)
	}
	reportedLeaf, err := x509.ParseCertificate(block.Bytes)
	if err != nil {
		return nil, fmt.Errorf("%w: parse certificate field: %v", ErrInvalidCertificate, err)
	}
	if !bytes.Equal(reportedLeaf.Raw, leaf.Raw) {
		return nil, fmt.Errorf("%w: certificate field does not match the fullchain leaf", ErrInvalidCertificate)
	}

	if now.Before(leaf.NotBefore) {
		return nil, fmt.Errorf("%w: certificate is not valid before %s", ErrInvalidCertificate, leaf.NotBefore.UTC().Format(time.RFC3339))
	}
	if !now.Before(leaf.NotAfter) {
		return nil, fmt.Errorf("%w: certificate expired at %s", ErrInvalidCertificate, leaf.NotAfter.UTC().Format(time.RFC3339))
	}

	if response.NotBefore != nil && !response.NotBefore.Equal(leaf.NotBefore) {
		return nil, fmt.Errorf("%w: notBefore in response (%s) does not match the certificate (%s)",
			ErrInvalidCertificate,
			response.NotBefore.UTC().Format(time.RFC3339),
			leaf.NotBefore.UTC().Format(time.RFC3339))
	}
	if response.NotAfter != nil && !response.NotAfter.Equal(leaf.NotAfter) {
		return nil, fmt.Errorf("%w: notAfter in response (%s) does not match the certificate (%s)",
			ErrInvalidCertificate,
			response.NotAfter.UTC().Format(time.RFC3339),
			leaf.NotAfter.UTC().Format(time.RFC3339))
	}

	for _, domain := range domains {
		if err := checkCoverage(leaf, domain); err != nil {
			return nil, fmt.Errorf("%w: %q: %v", ErrDomainNotCovered, domain, err)
		}
	}

	commonName := response.CommonName
	if commonName == "" {
		commonName = leaf.Subject.CommonName
	}
	sans := append([]string(nil), response.SANs...)
	if len(sans) == 0 {
		sans = certificateNames(leaf)
	}

	return &Certificate{
		CommonName:  commonName,
		SANs:        sans,
		PrivateKey:  response.PrivateKey,
		Certificate: response.Certificate,
		Chain:       response.Chain,
		Fullchain:   response.Fullchain,
		NotBefore:   leaf.NotBefore,
		NotAfter:    leaf.NotAfter,
	}, nil
}

// checkCoverage asserts that leaf authorizes domain. Exact wildcard requests
// must match an exact wildcard SAN; normal names use x509.VerifyHostname
// semantics, including single-label wildcard expansion.
func checkCoverage(leaf *x509.Certificate, domain string) error {
	domain = strings.TrimSuffix(strings.TrimSpace(domain), ".")
	if strings.HasPrefix(domain, "*.") {
		for _, san := range leaf.DNSNames {
			if strings.EqualFold(strings.TrimSuffix(san, "."), domain) {
				return nil
			}
		}
		return fmt.Errorf("wildcard name is not an exact SAN")
	}
	return leaf.VerifyHostname(domain)
}

// certificateNames returns leaf DNS names followed by IP SANs.
func certificateNames(leaf *x509.Certificate) []string {
	names := append([]string(nil), leaf.DNSNames...)
	for _, ip := range leaf.IPAddresses {
		names = append(names, ip.String())
	}
	return names
}
