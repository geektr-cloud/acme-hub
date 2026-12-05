package acmehub

import (
	"errors"
	"fmt"
)

// Sentinel errors returned by Client.Issue and ParseEndpoint. Callers can use
// errors.Is to classify failures without depending on message text.
var (
	// ErrInvalidEndpoint reports a malformed endpoint URL.
	ErrInvalidEndpoint = errors.New("acmehub: invalid endpoint")

	// ErrInsecureEndpoint reports an http:// endpoint that is not an allowed
	// loopback address.
	ErrInsecureEndpoint = errors.New("acmehub: insecure endpoint")

	// ErrRedirectBlocked reports a server response that attempted a redirect.
	// Redirects are never followed, including same-origin redirects.
	ErrRedirectBlocked = errors.New("acmehub: redirect blocked")

	// ErrResponseTooLarge reports a response body larger than 1 MiB.
	ErrResponseTooLarge = errors.New("acmehub: response body too large")

	// ErrUnexpectedStatus reports a non-2xx response status.
	ErrUnexpectedStatus = errors.New("acmehub: unexpected response status")

	// ErrMalformedResponse reports an unreadable issue response body.
	ErrMalformedResponse = errors.New("acmehub: malformed response")

	// ErrInvalidCertificate reports missing, inconsistent, mismatched or
	// temporally invalid certificate material.
	ErrInvalidCertificate = errors.New("acmehub: invalid certificate material")

	// ErrDomainNotCovered reports certificate material that does not cover one
	// of the requested domains.
	ErrDomainNotCovered = errors.New("acmehub: requested domain not covered")
)

// APIError describes a non-2xx issue endpoint response. StatusCode is the HTTP
// status and Message is the server-provided error text, or a truncated body
// when the response is not structured JSON. Message never contains the bearer
// token passed to Issue.
type APIError struct {
	StatusCode int
	Message    string
}

// Error implements error.
func (e *APIError) Error() string {
	return fmt.Sprintf("acmehub: issue endpoint returned %d: %s", e.StatusCode, e.Message)
}

// Unwrap lets callers match APIError values with errors.Is(err,
// ErrUnexpectedStatus).
func (e *APIError) Unwrap() error {
	return ErrUnexpectedStatus
}
