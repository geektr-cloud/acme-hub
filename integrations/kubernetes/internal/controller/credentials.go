package controller

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/geektr-cloud/acme-hub/integrations/acmehub-sdk"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/types"
	"sigs.k8s.io/controller-runtime/pkg/client"
)

var (
	errEmptyEndpoint      = errors.New("endpoint is empty")
	errEmptyToken         = errors.New("token is empty")
	errCredentialConflict = errors.New("dsn cannot be combined with endpoint or token")
)

// loadConsumerCredentials reads either a DSN or the legacy endpoint and token
// from the consumer credential Secret. DSN expansion happens here so all
// callers apply endpoint policy to the resulting origin. Legacy values are
// trimmed for compatibility with file-based secrets; ParseDSN owns DSN rules.
func loadConsumerCredentials(
	ctx context.Context,
	c client.Client,
	namespace, name string,
) (endpoint, token string, err error) {
	secret := &corev1.Secret{}
	key := types.NamespacedName{Namespace: namespace, Name: name}
	if err := c.Get(ctx, key, secret); err != nil {
		return "", "", fmt.Errorf("get consumer credential secret %s: %w", key, err)
	}

	rawDSN, hasDSN := secret.Data["dsn"]
	_, hasEndpoint := secret.Data["endpoint"]
	_, hasToken := secret.Data["token"]
	if hasDSN && (hasEndpoint || hasToken) {
		return "", "", fmt.Errorf("consumer credential secret %s: %w", key, errCredentialConflict)
	}
	if hasDSN {
		config, err := acmehub.ParseDSN(string(rawDSN))
		if err != nil {
			// ParseDSN errors are redacted; never include rawDSN in this error.
			return "", "", fmt.Errorf("consumer credential secret %s: invalid DSN: %w", key, err)
		}
		return config.Endpoint, config.Token, nil
	}

	endpoint = strings.TrimSpace(string(secret.Data["endpoint"]))
	if endpoint == "" {
		return "", "", fmt.Errorf("consumer credential secret %s: %w", key, errEmptyEndpoint)
	}

	token = strings.TrimSpace(string(secret.Data["token"]))
	if token == "" {
		return "", "", fmt.Errorf("consumer credential secret %s: %w", key, errEmptyToken)
	}

	return endpoint, token, nil
}
