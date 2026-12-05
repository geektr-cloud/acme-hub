package acmehub

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"

	sdk "github.com/geektr-cloud/acme-hub/integrations/acmehub-sdk"
)

// IssueResponse is the certificate material returned by the shared SDK. The
// alias keeps controllers independent of the SDK package name.
type IssueResponse = sdk.Certificate

// Config configures a Kubernetes adapter Client.
type Config struct {
	// AllowedEndpoints restricts which acme-hub origins may be called. Empty
	// allows any endpoint accepted by the shared endpoint policy.
	AllowedEndpoints []string
	// AllowInsecureLoopbackHTTP permits http:// only for localhost and loopback
	// IP literals. It is applied consistently to allowlist parsing, consumer
	// status checks and certificate issuance.
	AllowInsecureLoopbackHTTP bool
	// Proxy is an optional dedicated proxy for acme-hub requests. When nil the
	// SDK keeps the default transport behavior.
	Proxy *url.URL
	// IssueTimeout bounds a single issue request. Zero selects the SDK default.
	IssueTimeout time.Duration
	// HTTPClient is an optional caller-supplied client, intended for tests that
	// need custom TLS roots. The SDK clones it and owns redirect and timeout
	// policy; the caller's client is not mutated.
	HTTPClient *http.Client
}

// Client adapts the shared SDK to Kubernetes. It owns the consumer-side
// AllowedEndpoints and insecure-loopback policy, then delegates the protocol to
// the SDK.
type Client struct {
	client                    *sdk.Client
	allowedEndpoints          []string
	allowInsecureLoopbackHTTP bool
}

// New validates cfg and returns a Client. SDK configuration failures surface
// here instead of on the first Issue call.
func New(cfg Config) (*Client, error) {
	client, err := sdk.New(sdk.Config{
		Timeout:                   cfg.IssueTimeout,
		Proxy:                     cfg.Proxy,
		AllowInsecureLoopbackHTTP: cfg.AllowInsecureLoopbackHTTP,
		HTTPClient:                cfg.HTTPClient,
	})
	if err != nil {
		return nil, fmt.Errorf("acmehub: %w", err)
	}
	return &Client{
		client:                    client,
		allowedEndpoints:          append([]string(nil), cfg.AllowedEndpoints...),
		allowInsecureLoopbackHTTP: cfg.AllowInsecureLoopbackHTTP,
	}, nil
}

// ParseProxy parses ACME_HUB_PROXY. An empty value disables the dedicated
// proxy. The SDK validates the scheme and host when a Client is constructed.
func ParseProxy(raw string) (*url.URL, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil, nil
	}
	u, err := url.Parse(raw)
	if err != nil {
		return nil, fmt.Errorf("parse ACME_HUB_PROXY: %w", err)
	}
	return u, nil
}

// Issue enforces the Kubernetes endpoint allowlist before delegating to the
// SDK. A disallowed endpoint fails without sending a request.
func (c *Client) Issue(ctx context.Context, endpoint, token string, domains []string) (*IssueResponse, error) {
	if err := IsEndpointAllowed(endpoint, c.allowedEndpoints, c.allowInsecureLoopbackHTTP); err != nil {
		return nil, err
	}
	return c.client.Issue(ctx, endpoint, token, domains)
}
