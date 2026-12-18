// Package config loads and validates the feedbrief feed list.
//
// The config file is JSON:
//
//	{
//	  "feeds": [
//	    {"name": "BBC World", "url": "https://feeds.bbci.co.uk/news/world/rss.xml", "category": "world"}
//	  ]
//	}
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
}

// Feed is one feed to fetch. Category is optional; "" means none.
type Feed struct {
	Name     string `json:"name"`
	URL      string `json:"url"`
	Category string `json:"category,omitempty"`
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
		}
	}
	return errors.Join(errs...)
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
