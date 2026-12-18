// Package urlnorm normalizes story URLs and derives stable story ids.
//
// Two links that point at the same story often differ in ways that do not
// matter: http versus https, a trailing slash, a #fragment, or tracking
// parameters added by the feed. Normalize removes those differences so that
// equal stories compare equal, and ID turns the result into a short id that
// stays the same across runs.
package urlnorm

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"net/url"
	"strings"
)

// trackingParams are query parameters that identify where a click came from,
// not what the page is. Any parameter starting with "utm_" is also dropped.
var trackingParams = map[string]bool{
	"fbclid": true,
	"gclid":  true,
}

// Normalize returns the canonical form of an absolute http or https URL:
//
//   - scheme becomes https, and scheme and host are lowercased
//   - default ports (:80, :443), user info and the fragment are removed
//   - a trailing slash on the path is removed
//   - utm_*, fbclid and gclid query parameters are removed, and the rest
//     are sorted by name
func Normalize(raw string) (string, error) {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil {
		return "", fmt.Errorf("normalize url: %w", err)
	}
	scheme := strings.ToLower(u.Scheme)
	if scheme != "http" && scheme != "https" {
		return "", fmt.Errorf("normalize url %q: not an http or https url", raw)
	}
	if u.Host == "" {
		return "", errors.New("normalize url: missing host")
	}

	host := strings.ToLower(u.Hostname())
	if port := u.Port(); port != "" && port != "80" && port != "443" {
		host += ":" + port
	}

	query := u.Query()
	for name := range query {
		lower := strings.ToLower(name)
		if strings.HasPrefix(lower, "utm_") || trackingParams[lower] {
			query.Del(name)
		}
	}

	out := url.URL{
		Scheme:   "https",
		Host:     host,
		Path:     strings.TrimRight(u.Path, "/"),
		RawPath:  strings.TrimRight(u.RawPath, "/"),
		RawQuery: query.Encode(), // Encode sorts by key.
	}
	return out.String(), nil
}

// ID returns a stable identifier for a normalized URL: the first 32 hex
// characters (128 bits) of its SHA-256 hash.
func ID(normalized string) string {
	sum := sha256.Sum256([]byte(normalized))
	return hex.EncodeToString(sum[:16])
}
