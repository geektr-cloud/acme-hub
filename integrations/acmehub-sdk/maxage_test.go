package acmehub_test

import (
	"testing"
	"time"
)

func TestIssueParseMaxAge(t *testing.T) {
	material := makeCertificate(t, certOptions{domains: []string{"example.com"}})

	tests := []struct {
		name         string
		cacheControl string
		want         time.Duration
	}{
		{name: "absent", cacheControl: "", want: 0},
		{name: "simple", cacheControl: "max-age=300", want: 5 * time.Minute},
		{name: "with directive", cacheControl: "public, max-age=3600", want: time.Hour},
		{name: "case insensitive name", cacheControl: "MAX-AGE=120", want: 2 * time.Minute},
		{name: "quoted value", cacheControl: `max-age="60"`, want: time.Minute},
		{name: "zero", cacheControl: "max-age=0", want: 0},
		{name: "negative", cacheControl: "max-age=-5", want: 0},
		{name: "invalid", cacheControl: "max-age=abc", want: 0},
		{name: "overflow", cacheControl: "max-age=99999999999999999999", want: 0},
		{name: "no store invalidates", cacheControl: "no-store, max-age=300", want: 0},
		{name: "no cache after max age invalidates", cacheControl: "max-age=300, no-cache", want: 0},
		{name: "no cache alone", cacheControl: "no-cache", want: 0},
		{name: "unrelated directive", cacheControl: "public", want: 0},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			server := newLoopbackServer(t, serveResponse(material.response(), test.cacheControl))
			client := newClient(t)

			certificate, err := client.Issue(t.Context(), server.URL, "token", []string{"example.com"})
			if err != nil {
				t.Fatalf("Issue: %v", err)
			}
			if certificate.MaxAge != test.want {
				t.Fatalf("MaxAge = %s, want %s", certificate.MaxAge, test.want)
			}
		})
	}
}
