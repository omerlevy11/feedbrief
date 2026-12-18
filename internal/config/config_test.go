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
		{Name: "BBC World", URL: "https://feeds.bbci.co.uk/news/world/rss.xml", Category: "world"},
		{Name: "Hacker News", URL: "http://news.ycombinator.com/rss"},
	}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("Parse() = %+v, want %+v", got, want)
	}
}

func TestParseTrimsWhitespace(t *testing.T) {
	in := `{"feeds": [{"name": "  BBC  ", "url": " https://example.com/rss ", "category": " world "}]}`

	got, err := Parse(strings.NewReader(in))
	if err != nil {
		t.Fatalf("Parse() error = %v", err)
	}

	want := Feed{Name: "BBC", URL: "https://example.com/rss", Category: "world"}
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
