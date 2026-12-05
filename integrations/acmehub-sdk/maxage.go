package acmehub

import (
	"math"
	"strconv"
	"strings"
	"time"
)

// parseMaxAge extracts Cache-Control max-age. Directive names are matched
// case-insensitively and an unquoted or quoted delta-seconds value is accepted.
//
// The result is zero when the header is absent, when max-age is invalid or
// non-positive, or when no-cache or no-store appears anywhere in the header.
// An invalid max-age fails closed rather than being skipped.
func parseMaxAge(cacheControl string) time.Duration {
	var maxAge time.Duration
	for _, rawDirective := range strings.Split(cacheControl, ",") {
		directive := strings.TrimSpace(rawDirective)
		if directive == "" {
			continue
		}
		name, value, hasValue := strings.Cut(directive, "=")
		switch strings.ToLower(strings.TrimSpace(name)) {
		case "no-cache", "no-store":
			return 0
		case "max-age":
			if !hasValue {
				return 0
			}
			if maxAge != 0 {
				continue
			}
			value = strings.Trim(strings.TrimSpace(value), `"`)
			seconds, err := strconv.ParseInt(value, 10, 64)
			if err != nil || seconds <= 0 {
				return 0
			}
			if seconds > int64(math.MaxInt64/time.Second) {
				return 0
			}
			maxAge = time.Duration(seconds) * time.Second
		}
	}
	return maxAge
}
