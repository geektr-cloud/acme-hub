package acmehub_test

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"

	acmehub "github.com/geektr-cloud/acme-hub/integrations/acmehub-sdk"
)

func TestIssueRefusesRedirects(t *testing.T) {
	material := makeCertificate(t, certOptions{domains: []string{"example.com"}})
	statuses := []int{
		http.StatusMovedPermanently,
		http.StatusFound,
		http.StatusSeeOther,
		http.StatusTemporaryRedirect,
		http.StatusPermanentRedirect,
	}

	for _, crossOrigin := range []bool{false, true} {
		for _, status := range statuses {
			name := "same-origin"
			if crossOrigin {
				name = "cross-origin"
			}
			t.Run(name+"/"+http.StatusText(status), func(t *testing.T) {
				var sourceHits atomic.Int32
				var targetHits atomic.Int32

				target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					targetHits.Add(1)
					serveResponse(material.response(), "")(w, r)
				}))
				t.Cleanup(target.Close)

				mux := http.NewServeMux()
				mux.HandleFunc("/pki/v1/certificates/issue", func(w http.ResponseWriter, _ *http.Request) {
					location := "/target"
					if crossOrigin {
						location = target.URL + "/target"
					}
					w.Header().Set("Location", location)
					w.WriteHeader(status)
				})
				mux.HandleFunc("/target", func(w http.ResponseWriter, r *http.Request) {
					sourceHits.Add(1)
					serveResponse(material.response(), "")(w, r)
				})
				source := newLoopbackServer(t, mux)

				client := newClient(t)
				_, err := client.Issue(t.Context(), source.URL, "token", []string{"example.com"})
				if !errors.Is(err, acmehub.ErrRedirectBlocked) {
					t.Fatalf("error = %v, want ErrRedirectBlocked", err)
				}
				if sourceHits.Load() != 0 {
					t.Fatalf("same-origin redirect target was contacted")
				}
				if targetHits.Load() != 0 {
					t.Fatalf("cross-origin redirect target was contacted")
				}
			})
		}
	}
}
