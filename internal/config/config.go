// Package config loads and validates the feedbrief feed list.
//
// The config file is JSON:
//
//	{
//	  "feeds": [
//	    {"name": "BBC World", "url": "https://feeds.bbci.co.uk/news/world/rss.xml", "category": "world", "trust": "high"}
//	  ],
//	  "blocked_domains": ["example-untrusted.com"],
//	  "exclude_path_segments": ["opinion"]
//	}
//
// trust is optional and one of high, standard (the default) or low.
// blocked_domains lists sites whose stories are never shown, including
// subdomains; a feed hosted on a blocked domain is a config error.
// exclude_path_segments drops stories whose URL path has one of these
// segments, compared case-insensitively, to keep out sections such as
// opinion columns.
//
// Unknown fields are rejected so that typos fail loudly instead of being
// silently ignored.
package config

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"strings"
)

// Config is the parsed config file.
type Config struct {
	Feeds []Feed `json:"feeds"`
	// BlockedDomains are lowercase bare domains, such as "example.com".
	BlockedDomains []string `json:"blocked_domains,omitempty"`
	// ExcludePathSegments are lowercase URL path segments, such as "opinion".
	ExcludePathSegments []string `json:"exclude_path_segments,omitempty"`
}

// Trust levels for a feed. Parse sets TrustStandard when none is given.
const (
	TrustHigh     = "high"
	TrustStandard = "standard"
	TrustLow      = "low"
)

// Feed is one feed to fetch. Category is optional; "" means none.
type Feed struct {
	Name     string `json:"name"`
	URL      string `json:"url"`
	Category string `json:"category,omitempty"`
	Trust    string `json:"trust,omitempty"`
}

// DefaultPath returns the config path used when --config is not given:
// <user config dir>/feedbrief/config.json.
func DefaultPath() (string, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", fmt.Errorf("find user config dir: %w", err)
	}
	return filepath.Join(dir, "feedbrief", "config.json"), nil
}

// Load reads and validates the config file at path.
func Load(path string) (*Config, error) {
	f, err := os.Open(path) // #nosec G304 -- the path is chosen by the user running the CLI.
	if err != nil {
		return nil, fmt.Errorf("open config: %w", err)
	}
	defer func() { _ = f.Close() }()

	cfg, err := Parse(f)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	return cfg, nil
}

// Parse decodes and validates a config from r. Surrounding whitespace in
// fields is trimmed. All validation problems are reported together.
func Parse(r io.Reader) (*Config, error) {
	dec := json.NewDecoder(r)
	dec.DisallowUnknownFields()

	var cfg Config
	if err := dec.Decode(&cfg); err != nil {
		return nil, fmt.Errorf("decode config: %w", err)
	}
	if dec.More() {
		return nil, errors.New("decode config: trailing data after JSON object")
	}

	for i := range cfg.Feeds {
		f := &cfg.Feeds[i]
		f.Name = strings.TrimSpace(f.Name)
		f.URL = strings.TrimSpace(f.URL)
		f.Category = strings.TrimSpace(f.Category)
		f.Trust = strings.ToLower(strings.TrimSpace(f.Trust))
		if f.Trust == "" {
			f.Trust = TrustStandard
		}
	}
	for i, d := range cfg.BlockedDomains {
		cfg.BlockedDomains[i] = strings.ToLower(strings.TrimSpace(d))
	}
	for i, seg := range cfg.ExcludePathSegments {
		cfg.ExcludePathSegments[i] = strings.ToLower(strings.TrimSpace(seg))
	}

	if err := cfg.validate(); err != nil {
		return nil, err
	}
	return &cfg, nil
}

func (c *Config) validate() error {
	if len(c.Feeds) == 0 {
		return errors.New("config has no feeds")
	}

	var errs []error
	for i, d := range c.BlockedDomains {
		if err := validateDomain(d); err != nil {
			if d == "" {
				errs = append(errs, fmt.Errorf("blocked domain %d: %w", i+1, err))
			} else {
				errs = append(errs, fmt.Errorf("blocked domain %d (%q): %w", i+1, d, err))
			}
		}
	}
	for i, seg := range c.ExcludePathSegments {
		switch {
		case seg == "":
			errs = append(errs, fmt.Errorf("excluded path segment %d: segment is required", i+1))
		case strings.ContainsAny(seg, "/?# "):
			errs = append(errs, fmt.Errorf("excluded path segment %d (%q): must be one path segment without slashes, such as opinion", i+1, seg))
		}
	}

	seen := make(map[string]bool, len(c.Feeds))
	for i, f := range c.Feeds {
		if f.Name == "" {
			errs = append(errs, fmt.Errorf("feed %d: name is required", i+1))
			continue
		}
		label := fmt.Sprintf("feed %d (%q)", i+1, f.Name)

		key := strings.ToLower(f.Name)
		if seen[key] {
			errs = append(errs, fmt.Errorf("%s: duplicate name", label))
		}
		seen[key] = true

		if err := validateURL(f.URL); err != nil {
			errs = append(errs, fmt.Errorf("%s: %w", label, err))
		} else if c.Blocked(f.URL) {
			errs = append(errs, fmt.Errorf("%s: url host %s is blocked", label, hostOf(f.URL)))
		}

		switch f.Trust {
		case TrustHigh, TrustStandard, TrustLow:
		default:
			errs = append(errs, fmt.Errorf("%s: trust must be one of high, standard, low", label))
		}
	}
	return errors.Join(errs...)
}

// Blocked reports whether rawURL's host is a blocked domain or a subdomain of
// one. A URL that cannot be parsed is not blocked; callers validate URLs
// separately.
func (c *Config) Blocked(rawURL string) bool {
	host := hostOf(rawURL)
	if host == "" {
		return false
	}
	for _, d := range c.BlockedDomains {
		if host == d || strings.HasSuffix(host, "."+d) {
			return true
		}
	}
	return false
}

// Excluded reports whether rawURL's path has one of the excluded segments.
// Only whole segments match, so "opinion" excludes /news/opinion/x but not
// /news/opinion-polls. A URL that cannot be parsed is not excluded.
func (c *Config) Excluded(rawURL string) bool {
	if len(c.ExcludePathSegments) == 0 {
		return false
	}
	u, err := url.Parse(rawURL)
	if err != nil {
		return false
	}
	for _, seg := range strings.Split(strings.ToLower(u.Path), "/") {
		for _, ex := range c.ExcludePathSegments {
			if seg == ex {
				return true
			}
		}
	}
	return false
}

// hostOf returns rawURL's lowercase host without port or trailing dot, or ""
// if rawURL cannot be parsed.
func hostOf(rawURL string) string {
	u, err := url.Parse(rawURL)
	if err != nil {
		return ""
	}
	return strings.TrimSuffix(strings.ToLower(u.Hostname()), ".")
}

func validateDomain(d string) error {
	if d == "" {
		return errors.New("domain is required")
	}
	if strings.ContainsAny(d, ":/?#@ ") || strings.HasPrefix(d, ".") || strings.HasSuffix(d, ".") {
		return errors.New("must be a bare domain such as example.com")
	}
	return nil
}

func validateURL(raw string) error {
	if raw == "" {
		return errors.New("url is required")
	}
	u, err := url.Parse(raw)
	if err != nil {
		return fmt.Errorf("invalid url: %w", err)
	}
	if u.Scheme != "http" && u.Scheme != "https" {
		return errors.New("url must use http or https")
	}
	if u.Host == "" {
		return errors.New("url has no host")
	}
	return nil
}
