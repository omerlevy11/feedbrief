package urlnorm

import (
	"regexp"
	"testing"
)

func TestNormalize(t *testing.T) {
	tests := []struct {
		name string
		in   string
		want string
	}{
		{"already normal", "https://example.com/news/story", "https://example.com/news/story"},
		{"lowercases scheme and host", "HTTPS://Example.COM/News/Story", "https://example.com/News/Story"},
		{"http and https are the same", "http://example.com/a", "https://example.com/a"},
		{"drops default https port", "https://example.com:443/a", "https://example.com/a"},
		{"drops default http port", "http://example.com:80/a", "https://example.com/a"},
		{"keeps other ports", "https://example.com:8443/a", "https://example.com:8443/a"},
		{"drops fragment", "https://example.com/a#comments", "https://example.com/a"},
		{"drops trailing slash", "https://example.com/a/", "https://example.com/a"},
		{"drops root slash", "https://example.com/", "https://example.com"},
		{"drops utm params", "https://example.com/a?utm_source=rss&utm_medium=feed&UTM_Campaign=x", "https://example.com/a"},
		{"drops fbclid and gclid", "https://example.com/a?fbclid=1&gclid=2", "https://example.com/a"},
		{"keeps meaningful params", "https://example.com/a?id=42&utm_source=rss", "https://example.com/a?id=42"},
		{"sorts params", "https://example.com/a?b=2&a=1", "https://example.com/a?a=1&b=2"},
		{"drops empty query", "https://example.com/a?", "https://example.com/a"},
		{"trims whitespace", "  https://example.com/a  ", "https://example.com/a"},
		{"drops user info", "https://user:pass@example.com/a", "https://example.com/a"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := Normalize(tt.in)
			if err != nil {
				t.Fatalf("Normalize(%q) error = %v", tt.in, err)
			}
			if got != tt.want {
				t.Errorf("Normalize(%q) = %q, want %q", tt.in, got, tt.want)
			}
		})
	}
}

func TestNormalizeErrors(t *testing.T) {
	for _, in := range []string{"", "not a url", "/relative/path", "ftp://example.com/a", "https:///no-host", "https://exa mple.com/%zz"} {
		if got, err := Normalize(in); err == nil {
			t.Errorf("Normalize(%q) = %q, want error", in, got)
		}
	}
}

func TestNormalizeIsIdempotent(t *testing.T) {
	for _, in := range []string{
		"HTTP://Example.com:80/a/?utm_source=x&b=2&a=1#frag",
		"https://example.com/",
		"https://example.com/path%20with%20spaces?q=a+b",
	} {
		once, err := Normalize(in)
		if err != nil {
			t.Fatalf("Normalize(%q) error = %v", in, err)
		}
		twice, err := Normalize(once)
		if err != nil {
			t.Fatalf("Normalize(%q) error = %v", once, err)
		}
		if once != twice {
			t.Errorf("Normalize not idempotent: %q -> %q -> %q", in, once, twice)
		}
	}
}

func TestID(t *testing.T) {
	id := ID("https://example.com/a")

	if !regexp.MustCompile(`^[0-9a-f]{32}$`).MatchString(id) {
		t.Errorf("ID = %q, want 32 lowercase hex characters", id)
	}
	// Pinned so the id stays stable across releases: the JSON output contract
	// promises the same id for the same normalized URL on every run.
	if want := "2dce0a4c50441bfccfa9caf4b58c3cba"; id != want {
		t.Errorf("ID = %q, want %q", id, want)
	}
	if ID("https://example.com/b") == id {
		t.Error("different URLs produced the same ID")
	}
}
