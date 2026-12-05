package acmehub

import (
	"fmt"
	"net"
	"net/url"
	"strings"
)

// ParseEndpoint validates and normalizes an acme-hub base endpoint.
//
// The endpoint must be absolute, use https, have a host, and contain no
// userinfo, query or fragment. When allowInsecureLoopbackHTTP is true, http is
// additionally accepted for the exact hostname "localhost" and loopback IP
// literals (127.0.0.0/8 and ::1). Other hostnames are never resolved to decide
// whether plain HTTP is acceptable.
//
// The returned URL has trailing slashes removed from its path and clears the
// obsolete raw path/query/fragment fields. It is a copy suitable for reuse by
// callers that need the same endpoint policy for status checks or allowlists.
func ParseEndpoint(endpoint string, allowInsecureLoopbackHTTP bool) (*url.URL, error) {
	if strings.TrimSpace(endpoint) == "" {
		return nil, fmt.Errorf("%w: endpoint is empty", ErrInvalidEndpoint)
	}
	parsed, err := url.Parse(endpoint)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrInvalidEndpoint, err)
	}
	if parsed.Opaque != "" {
		return nil, fmt.Errorf("%w: endpoint is not a hierarchical URL", ErrInvalidEndpoint)
	}
	if parsed.Scheme != "http" && parsed.Scheme != "https" {
		return nil, fmt.Errorf("%w: unsupported scheme %q (want https)", ErrInvalidEndpoint, parsed.Scheme)
	}
	if parsed.User != nil {
		return nil, fmt.Errorf("%w: userinfo is not allowed", ErrInvalidEndpoint)
	}
	if parsed.RawQuery != "" || parsed.ForceQuery || parsed.Fragment != "" || parsed.RawFragment != "" {
		return nil, fmt.Errorf("%w: query and fragment are not allowed", ErrInvalidEndpoint)
	}
	if parsed.Host == "" || parsed.Hostname() == "" {
		return nil, fmt.Errorf("%w: missing host", ErrInvalidEndpoint)
	}
	if parsed.Path != "" && !strings.HasPrefix(parsed.Path, "/") {
		return nil, fmt.Errorf("%w: path must be absolute", ErrInvalidEndpoint)
	}

	if parsed.Scheme == "http" && !(allowInsecureLoopbackHTTP && isLoopbackHost(parsed.Hostname())) {
		return nil, fmt.Errorf("%w: endpoint must use https: %s", ErrInsecureEndpoint, parsed.Redacted())
	}

	normalized := *parsed
	normalized.Path = strings.TrimRight(normalized.Path, "/")
	normalized.RawPath = ""
	normalized.RawQuery = ""
	normalized.ForceQuery = false
	normalized.Fragment = ""
	normalized.RawFragment = ""
	return &normalized, nil
}

// isLoopbackHost reports whether host is exactly "localhost" or a loopback IP
// literal. It never performs DNS resolution.
func isLoopbackHost(host string) bool {
	if strings.EqualFold(host, "localhost") {
		return true
	}
	ip := net.ParseIP(host)
	if ip == nil {
		return false
	}
	if v4 := ip.To4(); v4 != nil {
		return v4[0] == 127
	}
	return ip.Equal(net.IPv6loopback)
}
