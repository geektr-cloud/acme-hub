package acmehub

import (
	"fmt"
	"net/url"
	"strconv"
	"strings"

	sdk "github.com/geektr-cloud/acme-hub/integrations/acmehub-sdk"
)

// ParseAllowedEndpoints parses a comma-separated allowlist of origins with the
// same endpoint policy used for issuance. An empty list allows every valid
// endpoint. Paths are not allowed in the allowlist: matching is by scheme,
// host, and port only.
func ParseAllowedEndpoints(raw string, allowInsecureLoopbackHTTP bool) ([]string, error) {
	if strings.TrimSpace(raw) == "" {
		return nil, nil
	}

	seen := map[string]struct{}{}
	allowed := []string{}
	for _, part := range strings.Split(raw, ",") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		u, err := sdk.ParseEndpoint(part, allowInsecureLoopbackHTTP)
		if err != nil {
			return nil, fmt.Errorf("invalid allowed endpoint %q: %w", part, err)
		}
		if u.Path != "" {
			return nil, fmt.Errorf("allowed endpoint %q must be an origin, not a path", part)
		}
		origin := endpointOrigin(u)
		if _, ok := seen[origin]; ok {
			continue
		}
		seen[origin] = struct{}{}
		allowed = append(allowed, origin)
	}
	return allowed, nil
}

// IsEndpointAllowed validates an endpoint with the shared policy and checks it
// against an optional allowlist. The allowlist is a list of origins, so a path
// on the actual endpoint does not change the match.
func IsEndpointAllowed(endpoint string, allowed []string, allowInsecureLoopbackHTTP bool) error {
	u, err := sdk.ParseEndpoint(endpoint, allowInsecureLoopbackHTTP)
	if err != nil {
		return err
	}
	if len(allowed) == 0 {
		return nil
	}

	origin := endpointOrigin(u)
	for _, allowedOrigin := range allowed {
		if origin == allowedOrigin {
			return nil
		}
	}
	return fmt.Errorf("endpoint %q is not in the allowlist", origin)
}

// ParseAllowInsecureLoopbackHTTP parses ACME_HUB_ALLOW_INSECURE_LOOPBACK_HTTP.
// An empty value is false; any value that is not a valid boolean is an error so
// a typo can never silently enable or disable the exception.
func ParseAllowInsecureLoopbackHTTP(raw string) (bool, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return false, nil
	}
	value, err := strconv.ParseBool(raw)
	if err != nil {
		return false, fmt.Errorf("ACME_HUB_ALLOW_INSECURE_LOOPBACK_HTTP: parse %q as boolean: %w", raw, err)
	}
	return value, nil
}

func endpointOrigin(u *url.URL) string {
	return strings.ToLower(u.Scheme + "://" + u.Host)
}
