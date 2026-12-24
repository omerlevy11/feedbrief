package digest

import (
	"bytes"
	"encoding/json"
	"flag"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/omerlevy11/feedbrief/internal/dedup"
)

var update = flag.Bool("update", false, "rewrite golden files")

var now = time.Date(2026, 12, 18, 9, 0, 0, 0, time.UTC)

func at(s string) *time.Time {
	t, err := time.Parse(time.RFC3339, s)
	if err != nil {
		panic(err)
	}
	return &t
}

func sample() []dedup.Story {
	return []dedup.Story{
		{
			ID:        "2dce0a4c50441bfccfa9caf4b58c3cba",
			Title:     "Parliament passes budget",
			URL:       "https://news.example/budget",
			Source:    "BBC World",
			Category:  "world",
			Published: at("2026-12-17T10:30:00Z"),
			Summary:   "The vote was close.",
			AlsoReportedBy: []dedup.Ref{
				{Source: "Reuters", URL: "https://reuters.example/budget"},
				{Source: "Guardian", URL: "https://guardian.example/budget"},
			},
			ConfirmedBy: 3,
		},
		{
			ID:      "0f1e2d3c4b5a69788796a5b4c3d2e1f0",
			Title:   "Undated post",
			URL:     "https://blog.example/post",
			Source:  "Blog",
			Summary: "",
		},
		{
			ID:          "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa",
			Title:       "Storm hits coast",
			URL:         "https://news.example/storm",
			Source:      "BBC World",
			Category:    "world",
			Published:   at("2026-12-18T07:00:00Z"),
			Summary:     "Winds reached 120 km/h.",
			ConfirmedBy: 1,
		},
	}
}

func titles(stories []dedup.Story) []string {
	var out []string
	for _, s := range stories {
		out = append(out, s.Title)
	}
	return out
}

func TestFilter(t *testing.T) {
	stories := []dedup.Story{
		{Title: "inside", Published: at("2026-12-17T10:00:00Z")},
		{Title: "exactly at cutoff", Published: at("2026-12-17T09:00:00Z")},
		{Title: "too old", Published: at("2026-12-17T08:59:59Z")},
		{Title: "undated", Published: nil},
		{Title: "future", Published: at("2026-12-18T10:00:00Z")},
	}

	got := titles(Filter(stories, now, 24*time.Hour))

	want := []string{"inside", "exactly at cutoff", "undated", "future"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("Filter() = %v, want %v", got, want)
	}
}

func TestSort(t *testing.T) {
	stories := []dedup.Story{
		{Title: "undated A"},
		{Title: "old", Published: at("2026-12-17T01:00:00Z")},
		{Title: "new", Published: at("2026-12-18T01:00:00Z")},
		{Title: "undated B"},
		{Title: "old twin", Published: at("2026-12-17T01:00:00Z")},
	}

	Sort(stories)

	want := []string{"new", "old", "old twin", "undated A", "undated B"}
	if got := titles(stories); !reflect.DeepEqual(got, want) {
		t.Errorf("Sort() = %v, want %v", got, want)
	}
}

func golden(t *testing.T, name string, got []byte) {
	t.Helper()
	path := filepath.Join("testdata", name)
	if *update {
		if err := os.WriteFile(path, got, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	want, err := os.ReadFile(path) // #nosec G304 -- golden file names are constants in this file.
	if err != nil {
		t.Fatalf("read golden file (run with -update to create it): %v", err)
	}
	if !bytes.Equal(got, want) {
		t.Errorf("output does not match %s\n--- got ---\n%s\n--- want ---\n%s", path, got, want)
	}
}

func TestWriteText(t *testing.T) {
	stories := sample()
	Sort(stories)
	var buf bytes.Buffer

	if err := WriteText(&buf, stories, time.UTC); err != nil {
		t.Fatalf("WriteText() error = %v", err)
	}

	golden(t, "digest.txt", buf.Bytes())
}

func TestWriteTextUsesLocation(t *testing.T) {
	jerusalem := time.FixedZone("IST", 2*60*60)
	var buf bytes.Buffer

	if err := WriteText(&buf, sample()[:1], jerusalem); err != nil {
		t.Fatal(err)
	}

	if !strings.Contains(buf.String(), "2026-12-17 12:30 IST") {
		t.Errorf("output %q should show the time in the given location", buf.String())
	}
}

func TestWriteTextShortensLongSummaries(t *testing.T) {
	st := sample()[:1]
	st[0].Summary = strings.Repeat("word ", 100)
	var buf bytes.Buffer

	if err := WriteText(&buf, st, time.UTC); err != nil {
		t.Fatal(err)
	}

	for _, line := range strings.Split(buf.String(), "\n") {
		if strings.HasPrefix(line, "  word") && len([]rune(strings.TrimSpace(line))) > TextSummaryMaxRunes {
			t.Errorf("text summary has %d characters, want at most %d", len([]rune(strings.TrimSpace(line))), TextSummaryMaxRunes)
		}
	}
}

func TestWriteTextEmpty(t *testing.T) {
	var buf bytes.Buffer

	if err := WriteText(&buf, nil, time.UTC); err != nil {
		t.Fatal(err)
	}

	if got := buf.String(); got != "No stories.\n" {
		t.Errorf("WriteText(nil) = %q, want %q", got, "No stories.\n")
	}
}

func TestWriteJSON(t *testing.T) {
	stories := sample()
	Sort(stories)
	var buf bytes.Buffer

	if err := WriteJSON(&buf, stories); err != nil {
		t.Fatalf("WriteJSON() error = %v", err)
	}

	golden(t, "digest.jsonl", buf.Bytes())
}

func TestWriteJSONEmpty(t *testing.T) {
	var buf bytes.Buffer

	if err := WriteJSON(&buf, nil); err != nil {
		t.Fatal(err)
	}

	if buf.Len() != 0 {
		t.Errorf("WriteJSON(nil) = %q, want no output", buf.String())
	}
}

// TestJSONContract pins the output contract from the spec field by field, so
// a change that would break consumers fails here even if golden files are
// regenerated.
func TestJSONContract(t *testing.T) {
	var buf bytes.Buffer
	if err := WriteJSON(&buf, sample()); err != nil {
		t.Fatal(err)
	}

	lines := strings.Split(strings.TrimSuffix(buf.String(), "\n"), "\n")
	if len(lines) != 3 {
		t.Fatalf("got %d lines, want one object per story (3)", len(lines))
	}

	wantKeys := []string{"also_reported_by", "category", "confirmed_by", "id", "image_url", "published_at", "source", "summary", "title", "url"}
	for i, line := range lines {
		var obj map[string]any
		if err := json.Unmarshal([]byte(line), &obj); err != nil {
			t.Fatalf("line %d is not a JSON object: %v", i, err)
		}
		var keys []string
		for k := range obj {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		if !reflect.DeepEqual(keys, wantKeys) {
			t.Errorf("line %d keys = %v, want %v", i, keys, wantKeys)
		}
		for _, k := range []string{"id", "title", "url", "source", "summary"} {
			if _, ok := obj[k].(string); !ok {
				t.Errorf("line %d %s = %#v, want string", i, k, obj[k])
			}
		}
		for _, k := range []string{"category", "published_at", "image_url"} {
			if v := obj[k]; v != nil {
				if _, ok := v.(string); !ok {
					t.Errorf("line %d %s = %#v, want string or null", i, k, v)
				}
			}
		}
		if s, ok := obj["published_at"].(string); ok {
			if _, err := time.Parse(time.RFC3339, s); err != nil {
				t.Errorf("line %d published_at %q is not RFC 3339", i, s)
			}
		}
		if n, ok := obj["confirmed_by"].(float64); !ok || n < 0 || n != float64(int(n)) {
			t.Errorf("line %d confirmed_by = %#v, want a non-negative integer", i, obj["confirmed_by"])
		}
		refs, ok := obj["also_reported_by"].([]any)
		if !ok {
			t.Fatalf("line %d also_reported_by = %#v, want an array (never null)", i, obj["also_reported_by"])
		}
		for _, r := range refs {
			ref, ok := r.(map[string]any)
			if !ok || len(ref) != 2 {
				t.Fatalf("line %d ref = %#v, want {source, url}", i, r)
			}
			if _, ok := ref["source"].(string); !ok {
				t.Errorf("line %d ref source = %#v", i, ref["source"])
			}
			if _, ok := ref["url"].(string); !ok {
				t.Errorf("line %d ref url = %#v", i, ref["url"])
			}
		}
	}

	var undated map[string]any
	if err := json.Unmarshal([]byte(lines[1]), &undated); err != nil {
		t.Fatal(err)
	}
	if undated["image_url"] != nil {
		t.Errorf("story without a picture has image_url %#v, want null", undated["image_url"])
	}
	if undated["category"] != nil || undated["published_at"] != nil {
		t.Errorf("undated story category/published_at = %#v/%#v, want null/null", undated["category"], undated["published_at"])
	}
}

func TestWriteTextShowsConfirmation(t *testing.T) {
	tests := []struct {
		confirmedBy int
		want        string
	}{
		{3, "  Confirmed by 3 independent sources\n"},
		{2, "  Confirmed by 2 independent sources\n"},
		{1, "  Unconfirmed: single source\n"},
		{0, "  Unconfirmed: no trusted source\n"},
	}
	for _, tt := range tests {
		var buf bytes.Buffer
		s := dedup.Story{Title: "t", URL: "https://news.example/t", Source: "s", ConfirmedBy: tt.confirmedBy}
		if err := WriteText(&buf, []dedup.Story{s}, time.UTC); err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(buf.String(), tt.want) {
			t.Errorf("ConfirmedBy %d: output %q should contain %q", tt.confirmedBy, buf.String(), tt.want)
		}
	}
}

func TestSortRanksConfirmedStoriesFirst(t *testing.T) {
	stories := []dedup.Story{
		{Title: "new single", Published: at("2026-12-18T08:00:00Z"), ConfirmedBy: 1},
		{Title: "old triple", Published: at("2026-12-17T08:00:00Z"), ConfirmedBy: 3},
		{Title: "undated double", ConfirmedBy: 2},
		{Title: "new double", Published: at("2026-12-18T07:00:00Z"), ConfirmedBy: 2},
		{Title: "untrusted", Published: at("2026-12-18T08:30:00Z")},
	}

	Sort(stories)

	want := []string{"old triple", "new double", "undated double", "new single", "untrusted"}
	if got := titles(stories); !reflect.DeepEqual(got, want) {
		t.Errorf("Sort() = %v, want %v", got, want)
	}
}

func TestToJSONImage(t *testing.T) {
	got := ToJSON(dedup.Story{ID: "x", Image: "https://img.example/x.jpg"})
	if got.ImageURL == nil || *got.ImageURL != "https://img.example/x.jpg" {
		t.Errorf("ImageURL = %v, want the story image", got.ImageURL)
	}
}
