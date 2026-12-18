package config

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestParseValid(t *testing.T) {
	in := `{
	  "feeds": [
	    {"name": "BBC World", "url": "https://feeds.bbci.co.uk/news/world/rss.xml", "category": "world"},
	    {"name": "Hacker News", "url": "http://news.ycombinator.com/rss"}
	  ]
	}`

	got, err := Parse(strings.NewReader(in))
	if err != nil {
		t.Fatalf("Parse() error = %v", err)
	}

	want := &Config{Feeds: []Feed{
		{Name: "BBC World", URL: "https://feeds.bbci.co.uk/news/world/rss.xml", Category: "world", Trust: TrustStandard},
		{Name: "Hacker News", URL: "http://news.ycombinator.com/rss", Trust: TrustStandard},
	}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("Parse() = %+v, want %+v", got, want)
	}
}

func TestParseTrimsWhitespace(t *testing.T) {
	in := `{"feeds": [{"name": "  BBC  ", "url": " https://example.com/rss ", "category": " world ", "trust": " High "}]}`

	got, err := Parse(strings.NewReader(in))
	if err != nil {
		t.Fatalf("Parse() error = %v", err)
	}

	want := Feed{Name: "BBC", URL: "https://example.com/rss", Category: "world", Trust: TrustHigh}
	if got.Feeds[0] != want {
		t.Errorf("feed = %+v, want %+v", got.Feeds[0], want)
	}
}

func TestParseInvalid(t *testing.T) {
	tests := []struct {
		name    string
		in      string
		wantErr string
	}{
		{"empty input", ``, "decode config"},
		{"malformed JSON", `{"feeds": [`, "decode config"},
		{"unknown top-level field", `{"feeds": [{"name":"a","url":"https://a.com"}], "extra": 1}`, `unknown field "extra"`},
		{"unknown feed field", `{"feeds": [{"name":"a","url":"https://a.com","tags":[]}]}`, `unknown field "tags"`},
		{"trailing data", `{"feeds": [{"name":"a","url":"https://a.com"}]} {}`, "trailing data"},
		{"no feeds", `{"feeds": []}`, "no feeds"},
		{"missing feeds key", `{}`, "no feeds"},
		{"missing name", `{"feeds": [{"url":"https://a.com"}]}`, "feed 1: name is required"},
		{"blank name", `{"feeds": [{"name":"  ","url":"https://a.com"}]}`, "feed 1: name is required"},
		{"missing url", `{"feeds": [{"name":"a"}]}`, `feed 1 ("a"): url is required`},
		{"unsupported scheme", `{"feeds": [{"name":"a","url":"file:///etc/passwd"}]}`, `feed 1 ("a"): url must use http or https`},
		{"no host", `{"feeds": [{"name":"a","url":"https:///rss"}]}`, `feed 1 ("a"): url has no host`},
		{"relative url", `{"feeds": [{"name":"a","url":"/rss"}]}`, `feed 1 ("a"): url must use http or https`},
		{"unparseable url", `{"feeds": [{"name":"a","url":"https://a b.com/%zz"}]}`, `feed 1 ("a"): invalid url`},
		{"unknown trust", `{"feeds": [{"name":"a","url":"https://a.com","trust":"medium"}]}`, `feed 1 ("a"): trust must be one of high, standard, low`},
		{"blank blocked domain", `{"feeds": [{"name":"a","url":"https://a.com"}], "blocked_domains": [" "]}`, `blocked domain 1: domain is required`},
		{"blocked domain with scheme", `{"feeds": [{"name":"a","url":"https://a.com"}], "blocked_domains": ["https://b.com"]}`, `blocked domain 1 ("https://b.com"): must be a bare domain such as example.com`},
		{"blocked domain with path", `{"feeds": [{"name":"a","url":"https://a.com"}], "blocked_domains": ["b.com/news"]}`, `blocked domain 1 ("b.com/news"): must be a bare domain such as example.com`},
		{"feed on blocked domain", `{"feeds": [{"name":"AJ","url":"https://www.aljazeera.com/xml/rss/all.xml"}], "blocked_domains": ["aljazeera.com"]}`, `feed 1 ("AJ"): url host www.aljazeera.com is blocked`},
		{"blank excluded segment", `{"feeds": [{"name":"a","url":"https://a.com"}], "exclude_path_segments": [" "]}`, `excluded path segment 1: segment is required`},
		{"excluded segment with slash", `{"feeds": [{"name":"a","url":"https://a.com"}], "exclude_path_segments": ["/opinion/"]}`, `excluded path segment 1 ("/opinion/"): must be one path segment without slashes, such as opinion`},
		{"duplicate name", `{"feeds": [{"name":"BBC","url":"https://a.com"},{"name":"bbc","url":"https://b.com"}]}`, `feed 2 ("bbc"): duplicate name`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := Parse(strings.NewReader(tt.in))
			if err == nil {
				t.Fatalf("Parse() error = nil, want %q", tt.wantErr)
			}
			if !strings.Contains(err.Error(), tt.wantErr) {
				t.Errorf("Parse() error = %q, want it to contain %q", err, tt.wantErr)
			}
		})
	}
}

func TestParseReportsEveryInvalidFeed(t *testing.T) {
	in := `{"feeds": [{"url":"https://a.com"}, {"name":"b","url":"ftp://b.com"}]}`

	_, err := Parse(strings.NewReader(in))

	if err == nil {
		t.Fatal("Parse() error = nil, want errors for both feeds")
	}
	for _, want := range []string{"feed 1: name is required", `feed 2 ("b"): url must use http or https`} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error %q does not contain %q", err, want)
		}
	}
}

func TestLoad(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.json")
	if err := os.WriteFile(path, []byte(`{"feeds": [{"name":"a","url":"https://a.com/rss"}]}`), 0o600); err != nil {
		t.Fatal(err)
	}

	got, err := Load(path)
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if len(got.Feeds) != 1 || got.Feeds[0].Name != "a" {
		t.Errorf("Load() = %+v", got)
	}
}

func TestLoadMissingFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "missing.json")

	_, err := Load(path)

	if !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("Load() error = %v, want fs.ErrNotExist", err)
	}
	if !strings.Contains(err.Error(), path) {
		t.Errorf("error %q should name the path", err)
	}
}

func TestLoadInvalidFileNamesPath(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.json")
	if err := os.WriteFile(path, []byte(`{"feeds": []}`), 0o600); err != nil {
		t.Fatal(err)
	}

	_, err := Load(path)

	if err == nil || !strings.Contains(err.Error(), path) {
		t.Fatalf("Load() error = %v, want it to name %s", err, path)
	}
}

func TestDefaultPath(t *testing.T) {
	dir, err := os.UserConfigDir()
	if err != nil {
		t.Skipf("no user config dir on this system: %v", err)
	}

	got, err := DefaultPath()
	if err != nil {
		t.Fatalf("DefaultPath() error = %v", err)
	}

	want := filepath.Join(dir, "feedbrief", "config.json")
	if got != want {
		t.Errorf("DefaultPath() = %q, want %q", got, want)
	}
}

func TestParseBlockedDomains(t *testing.T) {
	in := `{"feeds": [{"name":"a","url":"https://a.com/rss"}], "blocked_domains": [" AlJazeera.com ", "aljazeera.net"]}`

	got, err := Parse(strings.NewReader(in))
	if err != nil {
		t.Fatalf("Parse() error = %v", err)
	}

	want := []string{"aljazeera.com", "aljazeera.net"}
	if !reflect.DeepEqual(got.BlockedDomains, want) {
		t.Errorf("BlockedDomains = %q, want %q", got.BlockedDomains, want)
	}
}

func TestBlocked(t *testing.T) {
	cfg := &Config{BlockedDomains: []string{"aljazeera.com"}}

	tests := []struct {
		url  string
		want bool
	}{
		{"https://aljazeera.com/news/1", true},
		{"https://www.aljazeera.com/news/1", true},
		{"https://WWW.AlJazeera.com:443/news/1", true},
		{"https://aljazeera.com./news/1", true},
		{"https://notaljazeera.com/news/1", false},
		{"https://aljazeera.com.example.org/news/1", false},
		{"https://example.com/?ref=aljazeera.com", false},
		{"https://bbc.co.uk/news", false},
		{"not a url %zz", false},
	}
	for _, tt := range tests {
		if got := cfg.Blocked(tt.url); got != tt.want {
			t.Errorf("Blocked(%q) = %v, want %v", tt.url, got, tt.want)
		}
	}
}

func TestBlockedWithNoBlockList(t *testing.T) {
	cfg := &Config{}
	if cfg.Blocked("https://aljazeera.com/") {
		t.Error("Blocked() = true with an empty block list")
	}
}

func TestParseExcludePathSegments(t *testing.T) {
	in := `{"feeds": [{"name":"a","url":"https://a.com/rss"}], "exclude_path_segments": [" Opinion ", "commentisfree"]}`

	got, err := Parse(strings.NewReader(in))
	if err != nil {
		t.Fatalf("Parse() error = %v", err)
	}

	want := []string{"opinion", "commentisfree"}
	if !reflect.DeepEqual(got.ExcludePathSegments, want) {
		t.Errorf("ExcludePathSegments = %q, want %q", got.ExcludePathSegments, want)
	}
}

func TestExcluded(t *testing.T) {
	cfg := &Config{ExcludePathSegments: []string{"opinion", "commentisfree"}}

	tests := []struct {
		url  string
		want bool
	}{
		{"https://www.theguardian.com/commentisfree/2026/dec/18/some-column", true},
		{"https://example.com/news/opinion/why-x", true},
		{"https://example.com/news/Opinion/why-x", true},
		{"https://example.com/opinion", true},
		{"https://example.com/news/opinion-polls-tighten", false},
		{"https://example.com/news/world/story?section=opinion", false},
		{"https://opinion.example.com/story", false},
		{"https://example.com/news/world/story", false},
		{"not a url %zz", false},
	}
	for _, tt := range tests {
		if got := cfg.Excluded(tt.url); got != tt.want {
			t.Errorf("Excluded(%q) = %v, want %v", tt.url, got, tt.want)
		}
	}
}
