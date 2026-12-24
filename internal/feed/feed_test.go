package feed

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

const feedURL = "https://news.example.com/rss.xml"

func parseFixture(t *testing.T, name, base string) ([]Item, error) {
	t.Helper()
	f, err := os.Open(filepath.Join("testdata", name)) // #nosec G304 -- fixture names are constants in this file.
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	return Parse(f, base)
}

func mustTime(t *testing.T, s string) *time.Time {
	t.Helper()
	tm, err := time.Parse(time.RFC3339, s)
	if err != nil {
		t.Fatal(err)
	}
	return &tm
}

func assertItems(t *testing.T, got, want []Item) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("got %d items, want %d: %+v", len(got), len(want), got)
	}
	for i := range want {
		g, w := got[i], want[i]
		if g.Title != w.Title || g.Link != w.Link || g.Summary != w.Summary {
			t.Errorf("item %d = {%q %q %q}, want {%q %q %q}", i, g.Title, g.Link, g.Summary, w.Title, w.Link, w.Summary)
		}
		switch {
		case w.Published == nil && g.Published != nil:
			t.Errorf("item %d published = %v, want nil", i, g.Published)
		case w.Published != nil && (g.Published == nil || !g.Published.Equal(*w.Published)):
			t.Errorf("item %d published = %v, want %v", i, g.Published, w.Published)
		}
	}
}

func TestParseRSS(t *testing.T) {
	got, err := parseFixture(t, "rss.xml", feedURL)
	if err != nil {
		t.Fatalf("Parse() error = %v", err)
	}

	assertItems(t, got, []Item{
		{Title: "Parliament passes budget", Link: "https://news.example.com/2026/12/budget", Summary: "The vote was close.", Published: mustTime(t, "2026-12-17T10:30:00Z")},
		{Title: "Storm hits coast", Link: "https://news.example.com/2026/12/storm", Summary: "Winds reached 120 km/h.", Published: mustTime(t, "2026-12-17T08:00:00Z")},
		{Title: "Guid only", Link: "https://news.example.com/guid-only", Published: mustTime(t, "2026-12-17T04:00:00Z")},
	})
}

func TestParseAtom(t *testing.T) {
	got, err := parseFixture(t, "atom.xml", "https://blog.example.org/feed.atom")
	if err != nil {
		t.Fatalf("Parse() error = %v", err)
	}

	assertItems(t, got, []Item{
		{Title: "Release <v2> is out", Link: "https://blog.example.org/posts/v2", Summary: "Short summary.", Published: mustTime(t, "2026-12-17T07:15:00Z")},
		{Title: "Updated only", Link: "https://blog.example.org/posts/updated", Summary: "Only content.", Published: mustTime(t, "2026-12-16T18:00:00Z")},
	})
}

func TestParseMissingDates(t *testing.T) {
	got, err := parseFixture(t, "missing_dates.xml", feedURL)
	if err != nil {
		t.Fatalf("Parse() error = %v", err)
	}

	assertItems(t, got, []Item{
		{Title: "No date", Link: "https://x.example/a"},
		{Title: "Garbage date", Link: "https://x.example/b"},
	})
}

func TestParseHTMLEntitiesInXML(t *testing.T) {
	got, err := parseFixture(t, "html_entities.xml", feedURL)
	if err != nil {
		t.Fatalf("Parse() error = %v", err)
	}

	assertItems(t, got, []Item{{Title: "Caf\u00e9 opens today \u2014 finally", Link: "https://x.example/cafe"}})
}

func TestParseLatin1(t *testing.T) {
	got, err := parseFixture(t, "latin1.xml", feedURL)
	if err != nil {
		t.Fatalf("Parse() error = %v", err)
	}

	assertItems(t, got, []Item{{Title: "Caf\u00e9 news", Link: "https://x.example/latin"}})
}

func TestParseSanitizesHostileContent(t *testing.T) {
	got, err := parseFixture(t, "hostile.xml", feedURL)
	if err != nil {
		t.Fatalf("Parse() error = %v", err)
	}

	assertItems(t, got, []Item{{
		Title:   "Click here",
		Link:    "https://x.example/evil",
		Summary: "Hidden text",
	}})
}

func TestParseErrors(t *testing.T) {
	tests := []struct {
		fixture string
		wantErr string
	}{
		{"malformed.xml", "parse feed"},
		{"rdf.xml", "unsupported feed format"},
	}
	for _, tt := range tests {
		t.Run(tt.fixture, func(t *testing.T) {
			_, err := parseFixture(t, tt.fixture, feedURL)
			if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
				t.Fatalf("Parse() error = %v, want it to contain %q", err, tt.wantErr)
			}
		})
	}
}

func TestParseNotXML(t *testing.T) {
	for _, in := range []string{"", "<html><body>Not a feed</body></html>", "{\"json\": true}"} {
		if _, err := Parse(strings.NewReader(in), feedURL); err == nil {
			t.Errorf("Parse(%q) error = nil, want error", in)
		}
	}
}

func TestParseUnsupportedCharset(t *testing.T) {
	in := `<?xml version="1.0" encoding="Shift_JIS"?><rss version="2.0"><channel></channel></rss>`

	_, err := Parse(strings.NewReader(in), feedURL)

	if err == nil || !strings.Contains(err.Error(), "Shift_JIS") {
		t.Fatalf("Parse() error = %v, want unsupported charset error", err)
	}
}

func TestParseTruncatesLongSummary(t *testing.T) {
	long := strings.Repeat("word ", 400)
	in := `<rss version="2.0"><channel><item><title>T</title><link>https://x.example/</link><description>` + long + `</description></item></channel></rss>`

	got, err := Parse(strings.NewReader(in), feedURL)
	if err != nil {
		t.Fatalf("Parse() error = %v", err)
	}

	if n := len([]rune(got[0].Summary)); n > SummaryMaxRunes {
		t.Errorf("summary has %d runes, want at most %d", n, SummaryMaxRunes)
	}
	if !strings.HasSuffix(got[0].Summary, "\u2026") {
		t.Errorf("summary %q should end with an ellipsis", got[0].Summary)
	}
}

func TestParseKeepsAParagraphLongSummary(t *testing.T) {
	// Guardian snippets run to about 800 characters; all of it is kept.
	para := strings.TrimSpace(strings.Repeat("Officials said the talks would resume next week. ", 16))
	in := `<rss version="2.0"><channel><item><title>T</title><link>https://x.example/</link><description>` + para + `</description></item></channel></rss>`

	got, err := Parse(strings.NewReader(in), feedURL)
	if err != nil {
		t.Fatalf("Parse() error = %v", err)
	}

	if got[0].Summary != para {
		t.Errorf("summary was cut to %d of %d characters", len([]rune(got[0].Summary)), len([]rune(para)))
	}
}

func TestParseUntitledItem(t *testing.T) {
	in := `<rss version="2.0"><channel><item><link>https://x.example/u</link></item></channel></rss>`

	got, err := Parse(strings.NewReader(in), feedURL)
	if err != nil {
		t.Fatalf("Parse() error = %v", err)
	}

	assertItems(t, got, []Item{{Title: "(untitled)", Link: "https://x.example/u"}})
}

func TestParseRejectsNonHTTPLinks(t *testing.T) {
	in := `<rss version="2.0"><channel>
	  <item><title>JS</title><link>javascript:alert(1)</link></item>
	  <item><title>OK</title><link>https://x.example/ok</link></item>
	</channel></rss>`

	got, err := Parse(strings.NewReader(in), feedURL)
	if err != nil {
		t.Fatalf("Parse() error = %v", err)
	}

	assertItems(t, got, []Item{{Title: "OK", Link: "https://x.example/ok"}})
}

func TestParseDate(t *testing.T) {
	tests := []struct {
		in   string
		want string // RFC 3339, "" for nil
	}{
		{"Thu, 17 Dec 2026 10:30:00 +0000", "2026-12-17T10:30:00Z"},
		{"Thu, 17 Dec 2026 10:30:00 GMT", "2026-12-17T10:30:00Z"},
		{"Thu, 17 Dec 2026 10:30:00 UTC", "2026-12-17T10:30:00Z"},
		{"Thu, 17 Dec 2026 10:30:00 PST", "2026-12-17T18:30:00Z"},
		{"Thu, 17 Dec 2026 10:30:00 EDT", "2026-12-17T14:30:00Z"},
		{"Thu, 7 Dec 2026 10:30:00 +0200", "2026-12-07T08:30:00Z"},
		{"7 Dec 2026 10:30:00 +0200", "2026-12-07T08:30:00Z"},
		{"Thu, 17 Dec 2026 10:30 +0000", "2026-12-17T10:30:00Z"},
		{"Thu, 17 Dec 26 10:30:00 +0000", "2026-12-17T10:30:00Z"},
		{"2026-12-17T10:30:00Z", "2026-12-17T10:30:00Z"},
		{"2026-12-17T10:30:00.123+02:00", "2026-12-17T08:30:00.123Z"},
		{"2026-12-17T10:30:00", "2026-12-17T10:30:00Z"},
		{"2026-12-17", "2026-12-17T00:00:00Z"},
		{"  2026-12-17T10:30:00Z \n", "2026-12-17T10:30:00Z"},
		{"", ""},
		{"yesterday", ""},
	}
	for _, tt := range tests {
		t.Run(tt.in, func(t *testing.T) {
			got := parseDate(tt.in)
			if tt.want == "" {
				if got != nil {
					t.Fatalf("parseDate(%q) = %v, want nil", tt.in, got)
				}
				return
			}
			want, _ := time.Parse(time.RFC3339Nano, tt.want)
			if got == nil || !got.Equal(want) {
				t.Fatalf("parseDate(%q) = %v, want %v", tt.in, got, want)
			}
			if got.Location() != time.UTC {
				t.Errorf("parseDate(%q) location = %v, want UTC", tt.in, got.Location())
			}
		})
	}
}

func TestParseRejectsRawControlCharacters(t *testing.T) {
	in := "<rss version=\"2.0\"><channel><item><title>a\x1b[2Jb</title><link>https://x.example/</link></item></channel></rss>"

	if _, err := Parse(strings.NewReader(in), feedURL); err == nil {
		t.Fatal("Parse() error = nil, want an XML error for a raw ESC byte")
	}
}

func TestParseMediaImages(t *testing.T) {
	const doc = `<?xml version="1.0"?>
<rss version="2.0" xmlns:media="http://search.yahoo.com/mrss/">
<channel>
  <item><title>Thumbnail</title><link>https://x.example/a</link>
    <media:thumbnail width="240" height="135" url="https://img.example/a-240.jpg"/></item>
  <item><title>Widest content</title><link>https://x.example/b</link>
    <media:content width="140" url="https://img.example/b-140.jpg"/>
    <media:content width="460" url="https://img.example/b-460.jpg"/></item>
  <item><title>Not an image</title><link>https://x.example/c</link>
    <media:content medium="video" url="https://img.example/c.mp4"/></item>
  <item><title>Plain http</title><link>https://x.example/d</link>
    <media:thumbnail url="http://img.example/d.jpg"/></item>
  <item><title>Script</title><link>https://x.example/e</link>
    <media:thumbnail url="javascript:alert(1)"/></item>
  <item><title>None</title><link>https://x.example/f</link></item>
</channel></rss>`
	items, err := Parse(strings.NewReader(doc), feedURL)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"https://img.example/a-240.jpg", "https://img.example/b-460.jpg", "", "", "", ""}
	if len(items) != len(want) {
		t.Fatalf("got %d items, want %d", len(items), len(want))
	}
	for i, w := range want {
		if items[i].Image != w {
			t.Errorf("item %d (%s) image = %q, want %q", i, items[i].Title, items[i].Image, w)
		}
	}
}
