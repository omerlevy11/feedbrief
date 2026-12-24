package dedup

import (
	"reflect"
	"testing"
	"time"

	"github.com/omerlevy11/feedbrief/internal/feed"
	"github.com/omerlevy11/feedbrief/internal/urlnorm"
)

func at(s string) *time.Time {
	t, err := time.Parse(time.RFC3339, s)
	if err != nil {
		panic(err)
	}
	return &t
}

func entry(source, title, link string, published *time.Time) Entry {
	return Entry{Source: source, Item: feed.Item{Title: title, Link: link, Published: published}}
}

func TestGroupKeepsDistinctStories(t *testing.T) {
	stories := Group([]Entry{
		entry("BBC", "Parliament passes the annual budget", "https://bbc.example/budget", at("2026-12-17T10:00:00Z")),
		entry("BBC", "Storm floods coastal towns overnight", "https://bbc.example/storm", at("2026-12-17T11:00:00Z")),
	})

	if len(stories) != 2 {
		t.Fatalf("got %d stories, want 2: %+v", len(stories), stories)
	}
	for _, s := range stories {
		if len(s.AlsoReportedBy) != 0 {
			t.Errorf("story %q has also_reported_by %v, want none", s.Title, s.AlsoReportedBy)
		}
	}
}

func TestGroupByNormalizedURL(t *testing.T) {
	stories := Group([]Entry{
		entry("BBC", "Budget passes", "https://news.example/budget?utm_source=rss", at("2026-12-17T10:00:00Z")),
		entry("Reuters", "Lawmakers approve spending plan", "http://NEWS.example/budget/#top", at("2026-12-17T09:00:00Z")),
	})

	if len(stories) != 1 {
		t.Fatalf("got %d stories, want 1: %+v", len(stories), stories)
	}
	s := stories[0]
	if s.Source != "Reuters" {
		t.Errorf("lead source = %q, want the earliest report (Reuters)", s.Source)
	}
	want := []Ref{{Source: "BBC", Title: "Budget passes", URL: "https://news.example/budget?utm_source=rss"}}
	if !reflect.DeepEqual(s.AlsoReportedBy, want) {
		t.Errorf("AlsoReportedBy = %+v, want %+v", s.AlsoReportedBy, want)
	}
}

func TestRefKeepsReportText(t *testing.T) {
	lead := entry("Reuters", "Lawmakers approve spending plan", "https://news.example/budget", at("2026-12-17T09:00:00Z"))
	other := entry("BBC", "Budget passes", "https://news.example/budget?utm_source=rss", at("2026-12-17T10:00:00Z"))
	other.Item.Summary = "The vote was 52 to 48."

	stories := Group([]Entry{lead, other})
	if len(stories) != 1 || len(stories[0].AlsoReportedBy) != 1 {
		t.Fatalf("got %+v, want one story with one other report", stories)
	}
	ref := stories[0].AlsoReportedBy[0]
	if ref.Title != "Budget passes" || ref.Summary != "The vote was 52 to 48." {
		t.Errorf("ref = %+v, want the BBC report's title and summary", ref)
	}
}

func TestGroupBySimilarTitle(t *testing.T) {
	stories := Group([]Entry{
		entry("BBC", "Earthquake of magnitude 7.1 strikes southern Japan", "https://bbc.example/quake", at("2026-12-17T10:00:00Z")),
		entry("Guardian", "Magnitude 7.1 earthquake strikes southern Japan", "https://guardian.example/japan-quake", at("2026-12-17T10:05:00Z")),
		entry("Reuters", "Oil prices fall as demand weakens", "https://reuters.example/oil", at("2026-12-17T10:10:00Z")),
	})

	if len(stories) != 2 {
		t.Fatalf("got %d stories, want 2: %+v", len(stories), stories)
	}
	quake := stories[0]
	if quake.Source != "BBC" || len(quake.AlsoReportedBy) != 1 || quake.AlsoReportedBy[0].Source != "Guardian" {
		t.Errorf("quake story = %+v, want BBC lead with Guardian in also_reported_by", quake)
	}
}

func TestGroupDoesNotMergeShortTitles(t *testing.T) {
	stories := Group([]Entry{
		entry("BBC", "Live updates", "https://bbc.example/live-1", nil),
		entry("CNN", "Live updates", "https://cnn.example/live-2", nil),
	})

	if len(stories) != 2 {
		t.Fatalf("got %d stories, want 2 (short titles should not match on title alone)", len(stories))
	}
}

func TestGroupDoesNotMergeLowSimilarity(t *testing.T) {
	stories := Group([]Entry{
		entry("BBC", "Japan earthquake damages roads in Kyushu", "https://bbc.example/a", nil),
		entry("CNN", "Japan election results announced in Tokyo", "https://cnn.example/b", nil),
	})

	if len(stories) != 2 {
		t.Fatalf("got %d stories, want 2", len(stories))
	}
}

func TestGroupLeadChoice(t *testing.T) {
	tests := []struct {
		name       string
		entries    []Entry
		wantSource string
	}{
		{
			name: "earliest dated wins",
			entries: []Entry{
				entry("A", "t", "https://x.example/s", at("2026-12-17T12:00:00Z")),
				entry("B", "t", "https://x.example/s", at("2026-12-17T08:00:00Z")),
			},
			wantSource: "B",
		},
		{
			name: "dated beats undated",
			entries: []Entry{
				entry("A", "t", "https://x.example/s", nil),
				entry("B", "t", "https://x.example/s", at("2026-12-17T08:00:00Z")),
			},
			wantSource: "B",
		},
		{
			name: "ties go to input order",
			entries: []Entry{
				entry("A", "t", "https://x.example/s", at("2026-12-17T08:00:00Z")),
				entry("B", "t", "https://x.example/s", at("2026-12-17T08:00:00Z")),
			},
			wantSource: "A",
		},
		{
			name: "all undated go to input order",
			entries: []Entry{
				entry("A", "t", "https://x.example/s", nil),
				entry("B", "t", "https://x.example/s", nil),
			},
			wantSource: "A",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			stories := Group(tt.entries)
			if len(stories) != 1 {
				t.Fatalf("got %d stories, want 1", len(stories))
			}
			if stories[0].Source != tt.wantSource {
				t.Errorf("lead source = %q, want %q", stories[0].Source, tt.wantSource)
			}
		})
	}
}

func TestGroupDropsExactRepeats(t *testing.T) {
	stories := Group([]Entry{
		entry("BBC", "Budget passes", "https://bbc.example/budget", nil),
		entry("BBC", "Budget passes", "https://bbc.example/budget/", nil),
	})

	if len(stories) != 1 || len(stories[0].AlsoReportedBy) != 0 {
		t.Fatalf("stories = %+v, want one story with no also_reported_by", stories)
	}
}

func TestGroupStoryFields(t *testing.T) {
	e := Entry{
		Source:   "BBC",
		Category: "world",
		Item: feed.Item{
			Title:     "Budget passes",
			Link:      "http://bbc.example/budget?utm_source=rss",
			Summary:   "The vote was close.",
			Published: at("2026-12-17T10:00:00Z"),
		},
	}

	stories := Group([]Entry{e})

	norm, err := urlnorm.Normalize(e.Item.Link)
	if err != nil {
		t.Fatal(err)
	}
	want := Story{
		ID:        urlnorm.ID(norm),
		Title:     "Budget passes",
		URL:       "http://bbc.example/budget?utm_source=rss",
		Source:    "BBC",
		Category:  "world",
		Published: e.Item.Published,
		Summary:   "The vote was close.",
	}
	if len(stories) != 1 || !reflect.DeepEqual(stories[0], want) {
		t.Errorf("stories = %+v, want [%+v]", stories, want)
	}
}

func TestGroupKeepsFirstAppearanceOrder(t *testing.T) {
	stories := Group([]Entry{
		entry("A", "First story about something", "https://x.example/1", nil),
		entry("A", "Second story about another thing", "https://x.example/2", nil),
		entry("B", "First story about something", "https://y.example/1", nil),
		entry("B", "Third story on a new topic", "https://y.example/3", nil),
	})

	var got []string
	for _, s := range stories {
		got = append(got, s.URL)
	}
	want := []string{"https://x.example/1", "https://x.example/2", "https://y.example/3"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("story order = %v, want %v", got, want)
	}
}

func TestGroupEmpty(t *testing.T) {
	if got := Group(nil); len(got) != 0 {
		t.Errorf("Group(nil) = %+v, want empty", got)
	}
}

func TestTitleSimilarity(t *testing.T) {
	tests := []struct {
		a, b string
		want float64
	}{
		{"Magnitude 7.1 earthquake strikes Japan", "Earthquake of magnitude 7.1 strikes Japan", 1},
		{"The cat sat", "A dog ran", 0},
		{"Oil prices fall sharply today", "Oil prices rise sharply today", 4.0 / 6.0},
	}
	for _, tt := range tests {
		got := jaccard(titleTokens(tt.a), titleTokens(tt.b))
		if diff := got - tt.want; diff > 1e-9 || diff < -1e-9 {
			t.Errorf("jaccard(%q, %q) = %v, want %v", tt.a, tt.b, got, tt.want)
		}
	}
}

func trusted(source, title, link string) Entry {
	e := entry(source, title, link, nil)
	e.Trusted = true
	return e
}

func TestGroupConfirmedBy(t *testing.T) {
	const title = "Magnitude 7.1 earthquake strikes southern Japan"
	tests := []struct {
		name    string
		entries []Entry
		want    int
	}{
		{
			name:    "one trusted source",
			entries: []Entry{trusted("World Desk", title, "https://world.example/quake")},
			want:    1,
		},
		{
			name:    "only untrusted sources",
			entries: []Entry{entry("Aggregator", title, "https://world.example/quake", nil)},
			want:    0,
		},
		{
			name: "two trusted outlets",
			entries: []Entry{
				trusted("World Desk", title, "https://world.example/quake"),
				trusted("Wire", title, "https://wire.example/asia/quake"),
			},
			want: 2,
		},
		{
			name: "two feeds of one outlet count once",
			entries: []Entry{
				trusted("World Desk", title, "https://www.world.example/quake"),
				trusted("World Desk Asia", title, "https://world.example/asia/quake-update"),
				trusted("Wire", title, "https://wire.example/asia/quake"),
			},
			want: 2,
		},
		{
			name: "untrusted reports do not count",
			entries: []Entry{
				trusted("World Desk", title, "https://world.example/quake"),
				entry("Aggregator", title, "https://blog.example/quake", nil),
			},
			want: 1,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			stories := Group(tt.entries)
			if len(stories) != 1 {
				t.Fatalf("got %d stories, want 1", len(stories))
			}
			if got := stories[0].ConfirmedBy; got != tt.want {
				t.Errorf("ConfirmedBy = %d, want %d", got, tt.want)
			}
		})
	}
}

func TestGroupImageComesFromLeadOrAnotherReport(t *testing.T) {
	withImage := func(e Entry, img string) Entry { e.Item.Image = img; return e }
	stories := Group([]Entry{
		withImage(entry("A", "Quake strikes coastal city overnight", "https://a.example/q", at("2026-12-17T08:00:00Z")), ""),
		withImage(entry("B", "Quake strikes coastal city overnight", "https://b.example/q", at("2026-12-17T09:00:00Z")), "https://img.example/b.jpg"),
		withImage(entry("C", "Markets close higher after rate news", "https://c.example/m", at("2026-12-17T07:00:00Z")), "https://img.example/c.jpg"),
	})
	if len(stories) != 2 {
		t.Fatalf("got %d stories, want 2", len(stories))
	}
	for _, s := range stories {
		want := map[string]string{"A": "https://img.example/b.jpg", "C": "https://img.example/c.jpg"}[s.Source]
		if s.Image != want {
			t.Errorf("%s story image = %q, want %q", s.Source, s.Image, want)
		}
	}
}
