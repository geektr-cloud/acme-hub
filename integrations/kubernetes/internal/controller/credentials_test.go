package controller

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/geektr-cloud/acme-hub/integrations/acmehub-sdk"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"

	acmev1alpha1 "github.com/geektr-cloud/acme-hub/integrations/kubernetes/api/v1alpha1"
)

const testDSNConsumerID = "0198f0e5-7c6d-7f2a-8b3c-4d5e6f708192"

func TestLoadConsumerCredentials(t *testing.T) {
	t.Setenv("ACMEHUB_DEBUG_INSECURE_HTTP_DSN", "")

	tests := []struct {
		name         string
		data         map[string][]byte
		wantEndpoint string
		wantToken    string
	}{
		{
			name: "DSN",
			data: map[string][]byte{
				"dsn": []byte("  acmehub://" + testDSNConsumerID + ":dsn-token@ACME.EXAMPLE.COM:08443\n"),
			},
			wantEndpoint: "https://acme.example.com:8443",
			wantToken:    "dsn-token",
		},
		{
			name: "DSN percent-encoded token",
			data: map[string][]byte{
				"dsn": []byte("acmehub://" + testDSNConsumerID + ":colon%3Aat%40@acme.example.com"),
			},
			wantEndpoint: "https://acme.example.com",
			wantToken:    "colon:at@",
		},
		{
			name: "legacy endpoint and token",
			data: map[string][]byte{
				"endpoint": []byte("  https://legacy.example.com\n"),
				"token":    []byte("  legacy-token\n"),
			},
			wantEndpoint: "https://legacy.example.com",
			wantToken:    "legacy-token",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c := newCredentialTestClient(t, &corev1.Secret{
				ObjectMeta: metav1.ObjectMeta{Namespace: "default", Name: "credentials"},
				Data:       tt.data,
			})

			endpoint, token, err := loadConsumerCredentials(context.Background(), c, "default", "credentials")
			if err != nil {
				t.Fatalf("loadConsumerCredentials() error = %v", err)
			}
			if endpoint != tt.wantEndpoint || token != tt.wantToken {
				t.Fatalf(
					"loadConsumerCredentials() = (%q, %q), want (%q, %q)",
					endpoint,
					token,
					tt.wantEndpoint,
					tt.wantToken,
				)
			}
		})
	}
}

func TestLoadConsumerCredentialsRejectsConflictsWithoutLeakingSecrets(t *testing.T) {
	rawDSN := "acmehub://" + testDSNConsumerID + ":dsn-secret@acme.example.com"
	legacyToken := "legacy-secret"
	tests := []struct {
		name string
		data map[string][]byte
	}{
		{
			name: "DSN and endpoint",
			data: map[string][]byte{
				"dsn":      []byte(rawDSN),
				"endpoint": []byte("https://legacy.example.com"),
			},
		},
		{
			name: "DSN and token",
			data: map[string][]byte{
				"dsn":   []byte(rawDSN),
				"token": []byte(legacyToken),
			},
		},
		{
			name: "DSN and legacy pair",
			data: map[string][]byte{
				"dsn":      []byte(rawDSN),
				"endpoint": []byte("https://legacy.example.com"),
				"token":    []byte(legacyToken),
			},
		},
		{
			name: "empty legacy key still conflicts",
			data: map[string][]byte{
				"dsn":      []byte(rawDSN),
				"endpoint": nil,
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c := newCredentialTestClient(t, &corev1.Secret{
				ObjectMeta: metav1.ObjectMeta{Namespace: "default", Name: "credentials"},
				Data:       tt.data,
			})

			_, _, err := loadConsumerCredentials(context.Background(), c, "default", "credentials")
			if !errors.Is(err, errCredentialConflict) {
				t.Fatalf("loadConsumerCredentials() error = %v, want credential conflict", err)
			}
			assertErrorRedacted(t, err, rawDSN, "dsn-secret", legacyToken)
		})
	}
}

func TestLoadConsumerCredentialsMissingValues(t *testing.T) {
	tests := []struct {
		name    string
		data    map[string][]byte
		wantErr error
	}{
		{name: "missing all", wantErr: errEmptyEndpoint},
		{
			name:    "endpoint only",
			data:    map[string][]byte{"endpoint": []byte("https://acme.example.com")},
			wantErr: errEmptyToken,
		},
		{
			name:    "token only",
			data:    map[string][]byte{"token": []byte("legacy-token")},
			wantErr: errEmptyEndpoint,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c := newCredentialTestClient(t, &corev1.Secret{
				ObjectMeta: metav1.ObjectMeta{Namespace: "default", Name: "credentials"},
				Data:       tt.data,
			})

			_, _, err := loadConsumerCredentials(context.Background(), c, "default", "credentials")
			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("loadConsumerCredentials() error = %v, want %v", err, tt.wantErr)
			}
		})
	}
}

func TestLoadConsumerCredentialsInvalidDSNIsRedacted(t *testing.T) {
	t.Setenv("ACMEHUB_DEBUG_INSECURE_HTTP_DSN", "")
	rawDSN := "acmehub://not-a-uuid:invalid-dsn-secret@acme.example.com"
	c := newCredentialTestClient(t, &corev1.Secret{
		ObjectMeta: metav1.ObjectMeta{Namespace: "default", Name: "credentials"},
		Data:       map[string][]byte{"dsn": []byte(rawDSN)},
	})

	_, _, err := loadConsumerCredentials(context.Background(), c, "default", "credentials")
	if !errors.Is(err, acmehub.ErrInvalidDSN) {
		t.Fatalf("loadConsumerCredentials() error = %v, want ErrInvalidDSN", err)
	}
	assertErrorRedacted(t, err, rawDSN, "invalid-dsn-secret")
}

func TestResolveConsumerAppliesAllowlistAfterDSNExpansion(t *testing.T) {
	t.Setenv("ACMEHUB_DEBUG_INSECURE_HTTP_DSN", "")
	c := newCredentialTestClient(t,
		&corev1.Secret{
			ObjectMeta: metav1.ObjectMeta{Namespace: "default", Name: "credentials"},
			Data: map[string][]byte{
				"dsn": []byte("acmehub://" + testDSNConsumerID + ":dsn-token@ACME.EXAMPLE.COM:08443"),
			},
		},
		&acmev1alpha1.ACMEHubConsumer{
			ObjectMeta: metav1.ObjectMeta{Namespace: "default", Name: "consumer"},
			Spec: acmev1alpha1.ACMEHubConsumerSpec{
				SecretRef: acmev1alpha1.SecretReference{Name: "credentials"},
			},
		},
	)
	cert := &acmev1alpha1.ACMEHubCertificate{
		ObjectMeta: metav1.ObjectMeta{Namespace: "default", Name: "certificate"},
		Spec: acmev1alpha1.ACMEHubCertificateSpec{
			ConsumerRef: acmev1alpha1.ConsumerReference{Kind: "ACMEHubConsumer", Name: "consumer"},
		},
	}
	reconciler := &ACMEHubCertificateReconciler{
		Client:           c,
		AllowedEndpoints: []string{"https://acme.example.com:8443"},
	}

	endpoint, token, err := reconciler.resolveConsumer(context.Background(), cert)
	if err != nil {
		t.Fatalf("resolveConsumer() error = %v", err)
	}
	if endpoint != "https://acme.example.com:8443" || token != "dsn-token" {
		t.Fatalf("resolveConsumer() = (%q, %q), want expanded DSN credentials", endpoint, token)
	}

	reconciler.AllowedEndpoints = []string{"https://other.example.com"}
	_, _, err = reconciler.resolveConsumer(context.Background(), cert)
	if err == nil || !strings.Contains(err.Error(), "not in the allowlist") {
		t.Fatalf("resolveConsumer() with expanded endpoint outside allowlist error = %v", err)
	}
	assertErrorRedacted(t, err, "dsn-token")
}

func newCredentialTestClient(t *testing.T, objects ...client.Object) client.Client {
	t.Helper()
	scheme := runtime.NewScheme()
	if err := corev1.AddToScheme(scheme); err != nil {
		t.Fatal(err)
	}
	if err := acmev1alpha1.AddToScheme(scheme); err != nil {
		t.Fatal(err)
	}
	return fake.NewClientBuilder().WithScheme(scheme).WithObjects(objects...).Build()
}

func assertErrorRedacted(t *testing.T, err error, secrets ...string) {
	t.Helper()
	if err == nil {
		t.Fatal("expected an error")
	}
	for _, secret := range secrets {
		if strings.Contains(err.Error(), secret) {
			t.Errorf("error contains secret material: %v", err)
		}
	}
}
