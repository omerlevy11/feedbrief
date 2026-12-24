package dedup

import (
	"reflect"
	"slices"
	"testing"
)

func trustedAt(source, title, link, published string) Entry {
	e := trusted(source, title, link)
	e.Item.Published = at(published)
	return e
}

func TestGroupRecordsTrustedHosts(t *testing.T) {
	aggregator := entry("HN", "Budget passes", "https://www.news.example/budget?utm_source=hn", at("2026-12-17T11:00:00Z"))
	stories := Group([]Entry{
		trustedAt("BBC", "Budget passes", "https://www.news.example/budget", "2026-12-17T10:00:00Z"),
		aggregator,
	})
	if len(stories) != 1 {
		t.Fatalf("got %d stories, want 1", len(stories))
	}
	if got := stories[0].trustedHosts; !slices.Equal(got, []string{"news.example"}) {
		t.Errorf("TrustedHosts = %v, want [news.example]", got)
	}
}

func TestMergeCombinesMatchedStories(t *testing.T) {
	stories := Group([]Entry{
		trustedAt("Guardian", "Kerch bridge hit by Ukrainian strike", "https://guardian.example/kerch", "2026-12-17T10:00:00Z"),
		trustedAt("BBC", "Unrelated storm story", "https://bbc.example/storm", "2026-12-17T08:00:00Z"),
		trustedAt("BBC", "Ukraine strikes Russian bridge to Crimea", "https://bbc.example/kerch", "2026-12-17T09:00:00Z"),
	})
	if len(stories) != 3 {
		t.Fatalf("Group gave %d stories, want 3 (titles differ)", len(stories))
	}
	kerchGuardian, storm, kerchBBC := stories[0], stories[1], stories[2]

	merged := Merge(stories, [][]string{{kerchGuardian.ID, kerchBBC.ID}})

	if len(merged) != 2 {
		t.Fatalf("got %d stories, want 2: %+v", len(merged), merged)
	}
	k := merged[0]
	if k.ID != kerchBBC.ID || k.Source != "BBC" || k.Title != kerchBBC.Title {
		t.Errorf("lead = %s %q, want the earliest report (BBC)", k.Source, k.Title)
	}
	wantRefs := []Ref{{Source: "Guardian", Title: kerchGuardian.Title, URL: "https://guardian.example/kerch"}}
	if !reflect.DeepEqual(k.AlsoReportedBy, wantRefs) {
		t.Errorf("AlsoReportedBy = %+v, want %+v", k.AlsoReportedBy, wantRefs)
	}
	if k.ConfirmedBy != 2 || !slices.Equal(k.trustedHosts, []string{"bbc.example", "guardian.example"}) {
		t.Errorf("ConfirmedBy = %d, TrustedHosts = %v; want 2 outlets", k.ConfirmedBy, k.trustedHosts)
	}
	if merged[1].ID != storm.ID {
		t.Errorf("second story = %q, want the untouched storm story", merged[1].Title)
	}
}

func TestMergeKeepsOtherReports(t *testing.T) {
	a := Story{ID: "a", Source: "A", Title: "A", URL: "https://a.example/1", Published: at("2026-12-17T09:00:00Z"),
		AlsoReportedBy: []Ref{{Source: "A2", URL: "https://a2.example/1"}}, trustedHosts: []string{"a.example"}, ConfirmedBy: 1}
	b := Story{ID: "b", Source: "B", Title: "B", URL: "https://b.example/1", Published: at("2026-12-17T10:00:00Z"),
		AlsoReportedBy: []Ref{{Source: "A2", URL: "https://a2.example/1"}}, trustedHosts: []string{"b.example"}, ConfirmedBy: 1}

	merged := Merge([]Story{a, b}, [][]string{{"a", "b"}})

	want := []Ref{{Source: "A2", URL: "https://a2.example/1"}, {Source: "B", Title: "B", URL: "https://b.example/1"}}
	if len(merged) != 1 || !reflect.DeepEqual(merged[0].AlsoReportedBy, want) {
		t.Errorf("got %+v, want one story with refs %+v (no duplicate A2)", merged, want)
	}
}

func TestMergeUndatedStoryDoesNotLead(t *testing.T) {
	undated := Story{ID: "u", Source: "U", URL: "https://u.example/1"}
	dated := Story{ID: "d", Source: "D", URL: "https://d.example/1", Published: at("2026-12-17T10:00:00Z")}
	merged := Merge([]Story{undated, dated}, [][]string{{"u", "d"}})
	if len(merged) != 1 || merged[0].ID != "d" {
		t.Errorf("got %+v, want the dated story to lead", merged)
	}
}

func TestMergeIgnoresBadGroups(t *testing.T) {
	stories := []Story{
		{ID: "a", URL: "https://a.example/1"},
		{ID: "b", URL: "https://b.example/1"},
		{ID: "c", URL: "https://c.example/1"},
	}
	merged := Merge(stories, [][]string{
		{"a"},         // one story: nothing to merge
		{"a", "nope"}, // unknown id is dropped, leaving one
		{"b", "b"},    // duplicate id
		{"b", "c"},    // valid
		{"c", "a"},    // c is already taken: a alone is left
	})
	ids := make([]string, len(merged))
	for i, s := range merged {
		ids[i] = s.ID
	}
	if !slices.Equal(ids, []string{"a", "b"}) {
		t.Errorf("ids = %v, want [a b] (only b+c merged)", ids)
	}
}

func TestMergeDoesNotModifyInput(t *testing.T) {
	// a leads and has spare capacity, so appending to its slice in place
	// would write into the caller's array.
	a := Story{ID: "a", URL: "https://a.example/1", Published: at("2026-12-17T09:00:00Z"), AlsoReportedBy: make([]Ref, 0, 4)}
	b := Story{ID: "b", URL: "https://b.example/1", Published: at("2026-12-17T10:00:00Z")}
	in := []Story{a, b}
	Merge(in, [][]string{{"a", "b"}})
	if spare := in[0].AlsoReportedBy[:1]; spare[0] != (Ref{}) {
		t.Errorf("Merge wrote %+v into the input's backing array", spare[0])
	}
}

func TestMergeDedupesTrackingVariants(t *testing.T) {
	a := Story{ID: "a", Source: "A", URL: "https://a.example/1", Published: at("2026-12-17T09:00:00Z"),
		AlsoReportedBy: []Ref{{Source: "C", URL: "https://c.example/x?utm_source=rss"}}}
	b := Story{ID: "b", Source: "B", URL: "https://b.example/1", Published: at("2026-12-17T10:00:00Z"),
		AlsoReportedBy: []Ref{{Source: "C", URL: "https://c.example/x"}}}
	merged := Merge([]Story{a, b}, [][]string{{"a", "b"}})
	if n := len(merged[0].AlsoReportedBy); n != 2 {
		t.Errorf("AlsoReportedBy = %+v, want B and one C (same link once tracking is stripped)", merged[0].AlsoReportedBy)
	}
}

func TestMergeCountsOutletsOnce(t *testing.T) {
	stories := Group([]Entry{
		trustedAt("BBC World", "Kerch bridge hit by Ukrainian strike", "https://www.bbc.example/kerch", "2026-12-17T09:00:00Z"),
		trustedAt("BBC Europe", "Ukraine strikes Russian bridge to Crimea", "https://bbc.example/kerch-2", "2026-12-17T10:00:00Z"),
	})
	merged := Merge(stories, [][]string{{stories[0].ID, stories[1].ID}})
	if merged[0].ConfirmedBy != 1 {
		t.Errorf("ConfirmedBy = %d, want 1: two BBC feeds are one outlet", merged[0].ConfirmedBy)
	}
}

func TestMergeAggregatorDoesNotConfirm(t *testing.T) {
	stories := Group([]Entry{
		trustedAt("BBC", "Kerch bridge hit by Ukrainian strike", "https://bbc.example/kerch", "2026-12-17T09:00:00Z"),
		entry("HN", "Ukraine strikes Russian bridge to Crimea", "https://other.example/kerch", at("2026-12-17T10:00:00Z")),
	})
	merged := Merge(stories, [][]string{{stories[0].ID, stories[1].ID}})
	if merged[0].ConfirmedBy != 1 || len(merged[0].AlsoReportedBy) != 1 {
		t.Errorf("got %+v, want the HN report listed but not counted", merged[0])
	}
}

func TestMergeTakesAnImageWhenTheLeadHasNone(t *testing.T) {
	a := Story{ID: "a", Title: "A", URL: "https://a.example/1", Source: "A", Published: at("2026-12-17T08:00:00Z")}
	b := Story{ID: "b", Title: "B", URL: "https://b.example/1", Source: "B", Published: at("2026-12-17T09:00:00Z"), Image: "https://img.example/b.jpg"}

	merged := Merge([]Story{a, b}, [][]string{{"a", "b"}})

	if len(merged) != 1 || merged[0].ID != "a" || merged[0].Image != "https://img.example/b.jpg" {
		t.Errorf("merged = %+v, want lead a with b's image", merged)
	}
}
