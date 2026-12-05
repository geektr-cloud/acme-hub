package acmehub

import (
	"errors"
	"fmt"
	"net/netip"
	"net/url"
	"os"
	"strconv"
	"strings"
)

const (
	dsnScheme           = "acmehub"
	dsnEnvironment      = "ACMEHUB_DSN"
	debugDSNEnvironment = "ACMEHUB_DEBUG_INSECURE_HTTP_DSN"
	redactedDSNToken    = "xxxxx"
)

var (
	// ErrInvalidDSN reports an ACMEHub DSN that does not satisfy the grammar or
	// endpoint policy. More specific DSN errors wrap this sentinel.
	ErrInvalidDSN = errors.New("acmehub: invalid DSN")

	// ErrDSNNotSet reports that DSNFromEnv could not find ACMEHUB_DSN. An
	// explicitly set but empty variable is instead an ErrInvalidDSN.
	ErrDSNNotSet = errors.New("acmehub: ACMEHUB_DSN is not set")

	// ErrInvalidConsumerID reports a consumer ID that is not a UUID.
	ErrInvalidConsumerID = fmt.Errorf("%w: consumer ID must be a UUID", ErrInvalidDSN)

	// ErrInvalidToken reports an empty token or a token that is not valid URL
	// userinfo percent-encoding. Decoded tokens are never whitespace-trimmed.
	ErrInvalidToken = fmt.Errorf("%w: invalid consumer token", ErrInvalidDSN)

	// ErrInvalidHost reports a missing or malformed service hostname, IP
	// literal, or authority delimiter.
	ErrInvalidHost = fmt.Errorf("%w: invalid service host", ErrInvalidDSN)

	// ErrInvalidPort reports an empty, non-numeric, zero, or out-of-range port.
	ErrInvalidPort = fmt.Errorf("%w: port must be an integer from 1 to 65535", ErrInvalidDSN)

	// ErrInvalidDebugEnvironment reports a value other than empty, true, or
	// false for ACMEHUB_DEBUG_INSECURE_HTTP_DSN. The value is never echoed.
	ErrInvalidDebugEnvironment = fmt.Errorf(
		"%w: ACMEHUB_DEBUG_INSECURE_HTTP_DSN must be empty, true, or false",
		ErrInvalidDSN,
	)
)

// DSNConfig is the neutral credential configuration carried by an ACMEHub DSN.
// ConsumerID is metadata; the PKI protocol continues to authenticate with Token
// alone. Endpoint is a normalized origin suitable for Client.Issue.
//
// Token is secret. String and GoString redact it; EncodeDSN is the explicit
// operation that returns a complete secret-bearing DSN.
type DSNConfig struct {
	ConsumerID string
	Token      string
	Endpoint   string
}

// ParseDSN parses and validates an ACMEHub DSN. Surrounding whitespace on the
// complete input is ignored, but decoded consumer IDs and tokens are preserved
// verbatim. The only accepted scheme is acmehub.
//
// The production mapping is always https://host. For tests only, setting
// ACMEHUB_DEBUG_INSECURE_HTTP_DSN=true maps localhost and loopback IP literals
// to http://host. Empty and false disable that exception; every other value is
// rejected. Non-loopback hosts always use HTTPS.
func ParseDSN(raw string) (*DSNConfig, error) {
	debugHTTP, err := debugDSNHTTPAllowed()
	if err != nil {
		return nil, err
	}
	return parseDSN(raw, debugHTTP)
}

// MustParseDSN is ParseDSN with panic-on-error behavior. The panic error is
// redacted just like an error returned by ParseDSN.
func MustParseDSN(raw string) *DSNConfig {
	config, err := ParseDSN(raw)
	if err != nil {
		panic(err)
	}
	return config
}

// DSNFromEnv reads ACMEHUB_DSN and calls ParseDSN. A missing variable returns
// ErrDSNNotSet; a present but empty or invalid variable returns a parse error.
func DSNFromEnv() (*DSNConfig, error) {
	raw, ok := os.LookupEnv(dsnEnvironment)
	if !ok {
		return nil, ErrDSNNotSet
	}
	return ParseDSN(raw)
}

// EncodeDSN validates config and returns its complete canonical DSN, including
// the token. Treat the result as a secret. Hand-built endpoints are normalized
// and subjected to the same render-and-parse validation as ParseDSN.
func EncodeDSN(config DSNConfig) (string, error) {
	debugHTTP, err := debugDSNHTTPAllowed()
	if err != nil {
		return "", err
	}
	normalized, err := normalizeDSNConfig(config, debugHTTP)
	if err != nil {
		return "", err
	}

	_, authority, ok := strings.Cut(normalized.Endpoint, "://")
	if !ok {
		return "", fmt.Errorf("%w: normalized endpoint has no authority delimiter", ErrInvalidDSN)
	}
	rendered := renderDSN(normalized.ConsumerID, normalized.Token, authority)
	parsed, err := parseDSN(rendered, debugHTTP)
	if err != nil {
		return "", fmt.Errorf("%w: encoded configuration cannot be parsed: %v", ErrInvalidDSN, err)
	}
	if *parsed != normalized {
		return "", fmt.Errorf("%w: encoded configuration does not preserve semantics", ErrInvalidDSN)
	}
	return rendered, nil
}

// String returns a redacted DSN and never mutates config. It remains safe for
// hand-built invalid configurations, including endpoints containing userinfo.
func (config DSNConfig) String() string {
	authority := "invalid"
	if endpoint, err := url.Parse(config.Endpoint); err == nil && endpoint.User == nil {
		if normalized, _, err := normalizeAuthority(endpoint); err == nil {
			authority = normalized
		}
	}
	return renderDSN(config.ConsumerID, redactedDSNToken, authority)
}

// GoString returns the same redacted form as String for %#v formatting.
func (config DSNConfig) GoString() string {
	return config.String()
}

func parseDSN(raw string, debugHTTP bool) (*DSNConfig, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil, fmt.Errorf("%w: input is empty", ErrInvalidDSN)
	}
	if !strings.HasPrefix(raw, dsnScheme+"://") {
		return nil, fmt.Errorf("%w: scheme must be acmehub and use //", ErrInvalidDSN)
	}
	if strings.Contains(raw, "#") {
		return nil, fmt.Errorf("%w: fragments, including empty fragments, are not allowed", ErrInvalidDSN)
	}
	if !isASCIIURI(raw) {
		return nil, fmt.Errorf("%w: raw DSN must contain printable ASCII; use percent-encoding in the token", ErrInvalidDSN)
	}

	rawUserinfo, rawHost, err := splitRawDSNAuthority(raw)
	if err != nil {
		return nil, err
	}
	rawConsumerID, rawToken, _ := strings.Cut(rawUserinfo, ":")
	if !validRawToken(rawToken) {
		return nil, fmt.Errorf("%w: use valid URL userinfo percent-encoding", ErrInvalidToken)
	}
	if err := validateRawDSNPort(rawHost); err != nil {
		return nil, err
	}

	parsed, err := url.Parse(raw)
	if err != nil {
		// net/url errors can quote the complete input, including the token.
		return nil, fmt.Errorf("%w: malformed URI or percent escape", ErrInvalidDSN)
	}
	if parsed.Opaque != "" || parsed.Scheme != dsnScheme {
		return nil, fmt.Errorf("%w: DSN must be hierarchical and use the acmehub scheme", ErrInvalidDSN)
	}
	if parsed.Path != "" || parsed.RawPath != "" {
		return nil, fmt.Errorf("%w: paths, including a root slash, are not allowed", ErrInvalidDSN)
	}
	if parsed.RawQuery != "" || parsed.ForceQuery {
		if _, err := url.ParseQuery(parsed.RawQuery); err != nil {
			return nil, fmt.Errorf("%w: malformed query; queries are not allowed", ErrInvalidDSN)
		}
		return nil, fmt.Errorf("%w: queries, including empty queries, are not allowed", ErrInvalidDSN)
	}
	if parsed.Fragment != "" || parsed.RawFragment != "" {
		return nil, fmt.Errorf("%w: fragments are not allowed", ErrInvalidDSN)
	}
	if parsed.User == nil {
		return nil, fmt.Errorf("%w: consumer ID and token userinfo are required", ErrInvalidDSN)
	}
	if parsed.Host != rawHost {
		return nil, fmt.Errorf("%w: authority contains unsupported escaping", ErrInvalidHost)
	}

	consumerID := parsed.User.Username()
	if rawConsumerID != consumerID || !validUUID(consumerID) {
		return nil, ErrInvalidConsumerID
	}
	token, hasToken := parsed.User.Password()
	if !hasToken {
		return nil, fmt.Errorf("%w: consumer ID and token must be separated by one colon", ErrInvalidDSN)
	}
	if token == "" {
		return nil, fmt.Errorf("%w: token must not be empty", ErrInvalidToken)
	}

	authority, hostname, err := normalizeAuthority(parsed)
	if err != nil {
		return nil, err
	}
	scheme := "https"
	if debugHTTP && isLoopbackHost(hostname) {
		scheme = "http"
	}
	return &DSNConfig{
		ConsumerID: consumerID,
		Token:      token,
		Endpoint:   scheme + "://" + authority,
	}, nil
}

// splitRawDSNAuthority checks delimiters that net/url intentionally accepts in
// userinfo. The actual URI decoding and authority parsing still belong to
// net/url; these raw checks reject extra credentials and ambiguous tokens.
func splitRawDSNAuthority(raw string) (userinfo, host string, err error) {
	rest := strings.TrimPrefix(raw, dsnScheme+"://")
	authority := rest
	if end := strings.IndexAny(rest, "/?"); end >= 0 {
		authority = rest[:end]
	}
	if strings.Count(authority, "@") != 1 {
		return "", "", fmt.Errorf("%w: authority must contain exactly one @ delimiter", ErrInvalidDSN)
	}
	userinfo, host, _ = strings.Cut(authority, "@")
	if strings.Count(userinfo, ":") != 1 {
		return "", "", fmt.Errorf("%w: userinfo must contain exactly one consumer-ID/token colon; percent-encode token colons", ErrInvalidDSN)
	}
	return userinfo, host, nil
}

func normalizeDSNConfig(config DSNConfig, debugHTTP bool) (DSNConfig, error) {
	if !validUUID(config.ConsumerID) {
		return DSNConfig{}, ErrInvalidConsumerID
	}
	if config.Token == "" {
		return DSNConfig{}, fmt.Errorf("%w: token must not be empty", ErrInvalidToken)
	}
	if config.Endpoint == "" {
		return DSNConfig{}, fmt.Errorf("%w: endpoint is empty", ErrInvalidDSN)
	}
	if strings.Contains(config.Endpoint, "#") {
		return DSNConfig{}, fmt.Errorf("%w: endpoint fragments, including empty fragments, are not allowed", ErrInvalidDSN)
	}
	if scheme, rest, ok := strings.Cut(config.Endpoint, "://"); ok && (scheme == "https" || scheme == "http") {
		authority := rest
		if end := strings.IndexAny(authority, "/?"); end >= 0 {
			authority = authority[:end]
		}
		if !strings.Contains(authority, "@") {
			if err := validateRawDSNPort(authority); err != nil {
				return DSNConfig{}, err
			}
		}
	}
	endpoint, err := url.Parse(config.Endpoint)
	if err != nil {
		return DSNConfig{}, fmt.Errorf("%w: malformed endpoint or percent escape", ErrInvalidDSN)
	}
	if endpoint.Opaque != "" || (endpoint.Scheme != "https" && endpoint.Scheme != "http") {
		return DSNConfig{}, fmt.Errorf("%w: endpoint scheme must be https", ErrInvalidDSN)
	}
	if endpoint.User != nil {
		return DSNConfig{}, fmt.Errorf("%w: endpoint userinfo is not allowed", ErrInvalidDSN)
	}
	if endpoint.Path != "" || endpoint.RawPath != "" {
		return DSNConfig{}, fmt.Errorf("%w: endpoint must be an origin without a path", ErrInvalidDSN)
	}
	if endpoint.RawQuery != "" || endpoint.ForceQuery || endpoint.Fragment != "" || endpoint.RawFragment != "" {
		return DSNConfig{}, fmt.Errorf("%w: endpoint query and fragment are not allowed", ErrInvalidDSN)
	}

	authority, hostname, err := normalizeAuthority(endpoint)
	if err != nil {
		return DSNConfig{}, err
	}
	if endpoint.Scheme == "http" && (!debugHTTP || !isLoopbackHost(hostname)) {
		return DSNConfig{}, fmt.Errorf("%w: endpoint must use https", ErrInvalidDSN)
	}
	config.Endpoint = endpoint.Scheme + "://" + authority
	return config, nil
}

// validateRawDSNPort preserves a specific port error even when net/url rejects
// the authority before normalizeAuthority can inspect it. Ambiguous multiple
// colons remain a host/URI error rather than being guessed at as a port.
func validateRawDSNPort(host string) error {
	var rawPort string
	if strings.HasPrefix(host, "[") {
		closing := strings.Index(host, "]")
		if closing < 0 {
			return nil
		}
		remainder := host[closing+1:]
		if !strings.HasPrefix(remainder, ":") {
			return nil
		}
		rawPort = remainder[1:]
	} else {
		if strings.Count(host, ":") != 1 {
			return nil
		}
		_, rawPort, _ = strings.Cut(host, ":")
	}
	_, err := normalizeDSNPort(rawPort)
	return err
}

// normalizeAuthority validates every authority component and returns a
// canonical host[:port] plus the unbracketed canonical hostname for loopback
// policy checks.
func normalizeAuthority(parsed *url.URL) (authority, hostname string, err error) {
	host := parsed.Host
	if host == "" {
		return "", "", fmt.Errorf("%w: host is missing", ErrInvalidHost)
	}
	if strings.ContainsAny(host, "\\/@?#") || strings.Contains(host, "%") {
		return "", "", fmt.Errorf("%w: host contains a forbidden character or escape", ErrInvalidHost)
	}

	bracketed := strings.HasPrefix(host, "[")
	var rawPort string
	var hasPort bool
	if bracketed {
		closing := strings.Index(host, "]")
		if closing < 0 {
			return "", "", fmt.Errorf("%w: IPv6 literal is missing ]", ErrInvalidHost)
		}
		remainder := host[closing+1:]
		switch {
		case remainder == "":
		case strings.HasPrefix(remainder, ":"):
			hasPort = true
			rawPort = remainder[1:]
		default:
			return "", "", fmt.Errorf("%w: unexpected data after bracketed IPv6 literal", ErrInvalidHost)
		}
		hostname = host[1:closing]
	} else {
		if strings.ContainsAny(host, "[]") {
			return "", "", fmt.Errorf("%w: brackets are only valid around IPv6 literals", ErrInvalidHost)
		}
		if strings.Count(host, ":") > 1 {
			return "", "", fmt.Errorf("%w: IPv6 literals must be bracketed", ErrInvalidHost)
		}
		hostname = host
		if colon := strings.LastIndex(host, ":"); colon >= 0 {
			hostname = host[:colon]
			rawPort = host[colon+1:]
			hasPort = true
		}
	}
	if hostname == "" || hostname != parsed.Hostname() {
		return "", "", fmt.Errorf("%w: hostname is missing or malformed", ErrInvalidHost)
	}

	canonicalHostname, err := normalizeDSNHostname(hostname, bracketed)
	if err != nil {
		return "", "", err
	}
	authority = canonicalHostname
	if bracketed {
		authority = "[" + canonicalHostname + "]"
	}
	if hasPort {
		port, err := normalizeDSNPort(rawPort)
		if err != nil {
			return "", "", err
		}
		authority += ":" + port
	}
	return authority, canonicalHostname, nil
}

func normalizeDSNHostname(hostname string, bracketed bool) (string, error) {
	if bracketed {
		address, err := netip.ParseAddr(hostname)
		if err != nil || !address.Is6() || address.Zone() != "" {
			return "", fmt.Errorf("%w: brackets must contain an IPv6 literal without a zone", ErrInvalidHost)
		}
		return address.String(), nil
	}

	if address, err := netip.ParseAddr(hostname); err == nil {
		if !address.Is4() {
			return "", fmt.Errorf("%w: IPv6 literals must be bracketed", ErrInvalidHost)
		}
		return address.String(), nil
	}
	if looksLikeIPv4(hostname) {
		return "", fmt.Errorf("%w: malformed IPv4 literal", ErrInvalidHost)
	}
	return normalizeDNSHostname(hostname)
}

func normalizeDNSHostname(hostname string) (string, error) {
	if hostname == "" || len(hostname) > 254 {
		return "", fmt.Errorf("%w: DNS hostname is empty or too long", ErrInvalidHost)
	}
	trimmed := strings.TrimSuffix(hostname, ".")
	if trimmed == "" || len(trimmed) > 253 {
		return "", fmt.Errorf("%w: DNS hostname is empty or too long", ErrInvalidHost)
	}
	for _, label := range strings.Split(trimmed, ".") {
		if label == "" || len(label) > 63 || label[0] == '-' || label[len(label)-1] == '-' {
			return "", fmt.Errorf("%w: invalid DNS hostname label", ErrInvalidHost)
		}
		for index := 0; index < len(label); index++ {
			char := label[index]
			if (char >= 'a' && char <= 'z') || (char >= 'A' && char <= 'Z') ||
				(char >= '0' && char <= '9') || char == '-' {
				continue
			}
			return "", fmt.Errorf("%w: DNS hostnames allow only ASCII letters, digits, hyphens, and dots", ErrInvalidHost)
		}
	}
	return strings.ToLower(hostname), nil
}

func normalizeDSNPort(raw string) (string, error) {
	if raw == "" {
		return "", ErrInvalidPort
	}
	for index := 0; index < len(raw); index++ {
		if raw[index] < '0' || raw[index] > '9' {
			return "", ErrInvalidPort
		}
	}
	port, err := strconv.ParseUint(raw, 10, 16)
	if err != nil || port == 0 {
		return "", ErrInvalidPort
	}
	return strconv.FormatUint(port, 10), nil
}

func validUUID(value string) bool {
	if len(value) != 36 {
		return false
	}
	for index := 0; index < len(value); index++ {
		switch index {
		case 8, 13, 18, 23:
			if value[index] != '-' {
				return false
			}
		default:
			if !isHex(value[index]) {
				return false
			}
		}
	}
	return true
}

// validRawToken accepts URI unreserved and sub-delimiter bytes literally. All
// other token bytes, including colons, @, whitespace, Unicode, and percent
// itself, use percent-encoding. Empty is checked after decoding.
func validRawToken(raw string) bool {
	for index := 0; index < len(raw); index++ {
		char := raw[index]
		if char == '%' {
			if index+2 >= len(raw) || !isHex(raw[index+1]) || !isHex(raw[index+2]) {
				return false
			}
			index += 2
			continue
		}
		if (char >= 'a' && char <= 'z') || (char >= 'A' && char <= 'Z') ||
			(char >= '0' && char <= '9') || strings.ContainsRune("-._~!$&'()*+,;=", rune(char)) {
			continue
		}
		return false
	}
	return true
}

func isASCIIURI(raw string) bool {
	for index := 0; index < len(raw); index++ {
		if raw[index] <= ' ' || raw[index] > '~' {
			return false
		}
	}
	return true
}

func isHex(char byte) bool {
	return (char >= '0' && char <= '9') || (char >= 'a' && char <= 'f') || (char >= 'A' && char <= 'F')
}

func looksLikeIPv4(host string) bool {
	hasDot := false
	for index := 0; index < len(host); index++ {
		if host[index] == '.' {
			hasDot = true
			continue
		}
		if host[index] < '0' || host[index] > '9' {
			return false
		}
	}
	return hasDot
}

func debugDSNHTTPAllowed() (bool, error) {
	switch os.Getenv(debugDSNEnvironment) {
	case "", "false":
		return false, nil
	case "true":
		return true, nil
	default:
		return false, ErrInvalidDebugEnvironment
	}
}

func renderDSN(consumerID, token, authority string) string {
	rendered := &url.URL{
		Scheme: dsnScheme,
		User:   url.UserPassword(consumerID, token),
		Host:   authority,
	}
	return rendered.String()
}
