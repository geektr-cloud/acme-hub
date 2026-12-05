package acmehub_test

import (
	"bytes"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"testing"

	acmehub "github.com/geektr-cloud/acme-hub/integrations/acmehub-sdk"
)

func TestIssueResponseErrors(t *testing.T) {
	tests := []struct {
		name         string
		status       int
		body         string
		token        string
		wantMessage  string
		unwantedText string
	}{
		{
			name:        "structured",
			status:      http.StatusForbidden,
			body:        `{"status":403,"error":"forbidden"}`,
			token:       "secret-token",
			wantMessage: "forbidden",
		},
		{
			name:         "structured redacts token",
			status:       http.StatusForbidden,
			body:         `{"status":403,"error":"bad secret-token"}`,
			token:        "secret-token",
			wantMessage:  "[REDACTED]",
			unwantedText: "secret-token",
		},
		{
			name:         "unstructured redacts token",
			status:       http.StatusInternalServerError,
			body:         "boom secret-token",
			token:        "secret-token",
			wantMessage:  "boom",
			unwantedText: "secret-token",
		},
		{
			name:        "empty body",
			status:      http.StatusBadGateway,
			body:        "",
			token:       "secret-token",
			wantMessage: "Bad Gateway",
		},
		{
			name:        "redirect status is an error",
			status:      http.StatusFound,
			body:        "found",
			token:       "secret-token",
			wantMessage: "found",
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			server := newLoopbackServer(t, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				w.WriteHeader(test.status)
				_, _ = w.Write([]byte(test.body))
			}))
			client := newClient(t)

			_, err := client.Issue(t.Context(), server.URL, test.token, []string{"example.com"})
			if !errors.Is(err, acmehub.ErrUnexpectedStatus) {
				t.Fatalf("error = %v, want ErrUnexpectedStatus", err)
			}
			var apiError *acmehub.APIError
			if !errors.As(err, &apiError) {
				t.Fatalf("error %v is not *APIError", err)
			}
			if apiError.StatusCode != test.status {
				t.Errorf("StatusCode = %d, want %d", apiError.StatusCode, test.status)
			}
			if !strings.Contains(apiError.Message, test.wantMessage) {
				t.Errorf("Message = %q, want substring %q", apiError.Message, test.wantMessage)
			}
			if test.unwantedText != "" && strings.Contains(err.Error(), test.unwantedText) {
				t.Errorf("error leaked credentials: %v", err)
			}
		})
	}
}

func TestIssueBodyLimit(t *testing.T) {
	server := newLoopbackServer(t, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(bytes.Repeat([]byte("x"), (1<<20)+1))
	}))
	client := newClient(t)

	_, err := client.Issue(t.Context(), server.URL, "token", []string{"example.com"})
	if !errors.Is(err, acmehub.ErrResponseTooLarge) {
		t.Fatalf("error = %v, want ErrResponseTooLarge", err)
	}
}

func TestIssueMalformedResponses(t *testing.T) {
	material := makeCertificate(t, certOptions{domains: []string{"example.com"}})
	valid, err := json.Marshal(material.response())
	if err != nil {
		t.Fatalf("marshal valid response: %v", err)
	}

	tests := []struct {
		name    string
		body    string
		wantErr error
	}{
		{name: "empty", body: "", wantErr: acmehub.ErrMalformedResponse},
		{name: "syntax", body: "{", wantErr: acmehub.ErrMalformedResponse},
		{name: "not json", body: "hello", wantErr: acmehub.ErrMalformedResponse},
		{name: "trailing object", body: string(valid) + `{}`, wantErr: acmehub.ErrMalformedResponse},
		{name: "trailing scalar", body: string(valid) + ` null`, wantErr: acmehub.ErrMalformedResponse},
		{name: "null is valid json but no material", body: "null", wantErr: acmehub.ErrInvalidCertificate},
		{name: "valid", body: string(valid)},
		{name: "valid with whitespace", body: string(valid) + "\n\t"},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			server := newLoopbackServer(t, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				_, _ = w.Write([]byte(test.body))
			}))
			client := newClient(t)

			_, err := client.Issue(t.Context(), server.URL, "token", []string{"example.com"})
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
