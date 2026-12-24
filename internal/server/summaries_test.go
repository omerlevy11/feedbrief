package server

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/omerlevy11/feedbrief/internal/dedup"
	"github.com/omerlevy11/feedbrief/internal/digest"
	"github.com/omerlevy11/feedbrief/internal/feed"
	"github.com/omerlevy11/feedbrief/internal/summarize"
)

// countingSummarizer wraps summarize.Fake, counts calls and can fail.
type countingSummarizer struct {
	mu        sync.Mutex
	detail    int
	brief     int
	err       error
	failTopic string
	during    func(ctx context.Context) // runs inside each call
	match     int
	groups    [][]int
	matchIn   []summarize.Report
	topics    []string
	inputs    [][][]summarize.Report
}

func (c *countingSummarizer) Detail(ctx context.Context, reports []summarize.Report) (string, error) {
	c.mu.Lock()
	c.detail++
	err, during := c.err, c.during
	c.mu.Unlock()
	if during != nil {
		during(ctx)
	}
	if ctx.Err() != nil {
		return "", ctx.Err()
	}
	if err != nil {
		return "", err
	}
	return summarize.Fake{}.Detail(ctx, reports)
}

func (c *countingSummarizer) Brief(ctx context.Context, topic string, stories [][]summarize.Report) (string, error) {
	c.mu.Lock()
	c.brief++
	c.topics = append(c.topics, topic)
	c.inputs = append(c.inputs, stories)
	err := c.err
	if topic == c.failTopic {
		err = errors.New("boom")
	}
	c.mu.Unlock()
	if err != nil {
		return "", err
	}
	return summarize.Fake{}.Brief(ctx, topic, stories)
}

func (c *countingSummarizer) Match(ctx context.Context, stories []summarize.Report) ([][]int, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.match++
	c.matchIn = stories
	if c.err != nil {
		return nil, c.err
	}
	return c.groups, nil
}

// fakeClock is a settable clock for tests.
type fakeClock struct {
	mu sync.Mutex
	t  time.Time
}

func (c *fakeClock) now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.t
}

func (c *fakeClock) add(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.t = c.t.Add(d)
}

func summaryStore() *Store {
	st := &Store{}
	st.Set(Snapshot{
		UpdatedAt: time.Date(2026, 12, 18, 9, 0, 0, 0, time.UTC),
		Stories: []dedup.Story{
			{
				ID: "quake", Title: "Quake strikes Japan", URL: "https://a.example/quake", Source: "Desk",
				Summary: "A strong quake hit.", Category: "world", ConfirmedBy: 2,
				AlsoReportedBy: []dedup.Ref{{Source: "Wire", Title: "Japan quake", Summary: "Magnitude 6.", URL: "https://b.example/quake"}},
			},
			{ID: "chips", Title: "New chip factory opens", URL: "https://b.example/chips", Source: "Tech", Category: "tech", ConfirmedBy: 1},
			{ID: "misc", Title: "Uncategorized note", URL: "https://c.example/misc", Source: "Blog"},
		},
	})
	return st
}

func newTestSummaries(s summarize.Summarizer, maxCalls int) (*Summaries, *fakeClock) {
	return newTestSummariesTTL(s, maxCalls, 24*time.Hour)
}

func newTestSummariesTTL(s summarize.Summarizer, maxCalls int, ttl time.Duration) (*Summaries, *fakeClock) {
	clock := &fakeClock{t: time.Date(2026, 12, 18, 10, 0, 0, 0, time.UTC)}
	return NewSummaries(s, maxCalls, ttl, clock.now), clock
}

type detailBody struct {
	ID          string `json:"id"`
	Detail      string `json:"detail"`
	GeneratedAt string `json:"generated_at"`
	Reports     []struct {
		Source  string `json:"source"`
		Title   string `json:"title"`
		Summary string `json:"summary"`
		URL     string `json:"url"`
	} `json:"reports"`
}

func TestDetail(t *testing.T) {
	sum := &countingSummarizer{}
	s, _ := newTestSummaries(sum, 10)
	h := Handler(summaryStore(), token, s)

	rec := get(t, h, "/v1/stories/quake/detail", "Bearer "+token)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200: %s", rec.Code, rec.Body.String())
	}
	var body detailBody
	decode(t, rec, &body)
	want := "Desk: Quake strikes Japan. A strong quake hit. Wire: Japan quake. Magnitude 6."
	if body.ID != "quake" || body.Detail != want {
		t.Errorf("body = %+v, want id quake and detail %q", body, want)
	}
	if body.GeneratedAt != "2026-12-18T10:00:00Z" {
		t.Errorf("generated_at = %q", body.GeneratedAt)
	}
	if len(body.Reports) != 2 || body.Reports[0].Source != "Desk" || body.Reports[1].Title != "Japan quake" || body.Reports[1].URL != "https://b.example/quake" {
		t.Errorf("reports = %+v, want the lead report then Wire", body.Reports)
	}
}

func TestDetailIsCached(t *testing.T) {
	sum := &countingSummarizer{}
	s, _ := newTestSummaries(sum, 10)
	h := Handler(summaryStore(), token, s)

	var wg sync.WaitGroup
	for range 5 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if rec := get(t, h, "/v1/stories/quake/detail", "Bearer "+token); rec.Code != http.StatusOK {
				t.Errorf("status = %d", rec.Code)
			}
		}()
	}
	wg.Wait()
	if sum.detail != 1 {
		t.Errorf("summarizer called %d times, want 1", sum.detail)
	}
}

func TestDetailRegeneratesWhenReportsChange(t *testing.T) {
	sum := &countingSummarizer{}
	s, _ := newTestSummaries(sum, 10)
	st := summaryStore()
	h := Handler(st, token, s)

	get(t, h, "/v1/stories/quake/detail", "Bearer "+token)
	snap, _ := st.Get()
	snap.Stories[0].AlsoReportedBy = append(slices.Clone(snap.Stories[0].AlsoReportedBy),
		dedup.Ref{Source: "Third", Title: "Quake in Japan", URL: "https://c.example/quake"})
	st.Set(snap)

	rec := get(t, h, "/v1/stories/quake/detail", "Bearer "+token)
	var body detailBody
	decode(t, rec, &body)
	if sum.detail != 2 || len(body.Reports) != 3 {
		t.Errorf("calls = %d, reports = %d; want a new summary over 3 reports", sum.detail, len(body.Reports))
	}
}

func TestDetailUnknownStory(t *testing.T) {
	s, _ := newTestSummaries(&countingSummarizer{}, 10)
	rec := get(t, Handler(summaryStore(), token, s), "/v1/stories/nope/detail", "Bearer "+token)
	if rec.Code != http.StatusNotFound {
		t.Errorf("status = %d, want 404", rec.Code)
	}
}

func TestDetailNeedsToken(t *testing.T) {
	s, _ := newTestSummaries(&countingSummarizer{}, 10)
	rec := get(t, Handler(summaryStore(), token, s), "/v1/stories/quake/detail", "")
	if rec.Code != http.StatusUnauthorized {
		t.Errorf("status = %d, want 401", rec.Code)
	}
}

func TestSummaryErrorIsNotCached(t *testing.T) {
	sum := &countingSummarizer{err: fmt.Errorf("wrapped: %w", summarize.ErrRefused)}
	s, _ := newTestSummaries(sum, 10)
	h := Handler(summaryStore(), token, s)

	rec := get(t, h, "/v1/stories/quake/detail", "Bearer "+token)
	if rec.Code != http.StatusBadGateway {
		t.Errorf("status = %d, want 502", rec.Code)
	}
	sum.mu.Lock()
	sum.err = nil
	sum.mu.Unlock()
	if rec := get(t, h, "/v1/stories/quake/detail", "Bearer "+token); rec.Code != http.StatusOK {
		t.Errorf("status after recovery = %d, want 200", rec.Code)
	}
	if sum.detail != 2 {
		t.Errorf("summarizer called %d times, want 2", sum.detail)
	}
}

type briefBody struct {
	Topics []struct {
		Name        string   `json:"name"`
		Brief       string   `json:"brief"`
		GeneratedAt string   `json:"generated_at"`
		StoryIDs    []string `json:"story_ids"`
		Error       string   `json:"error"`
	} `json:"topics"`
}

func TestBriefAllTopics(t *testing.T) {
	sum := &countingSummarizer{}
	s, _ := newTestSummaries(sum, 10)
	rec := get(t, Handler(summaryStore(), token, s), "/v1/brief", "Bearer "+token)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d: %s", rec.Code, rec.Body.String())
	}
	var body briefBody
	decode(t, rec, &body)
	if len(body.Topics) != 2 || body.Topics[0].Name != "tech" || body.Topics[1].Name != "world" {
		t.Fatalf("topics = %+v, want tech then world (uncategorized left out)", body.Topics)
	}
	world := body.Topics[1]
	if world.Brief != "Quake strikes Japan." || !slices.Equal(world.StoryIDs, []string{"quake"}) || world.GeneratedAt != "2026-12-18T10:00:00Z" {
		t.Errorf("world = %+v", world)
	}
	// The summarizer sees every report of each story.
	for i, topic := range sum.topics {
		if topic == "world" && len(sum.inputs[i][0]) != 2 {
			t.Errorf("world brief got %d reports for the quake, want 2", len(sum.inputs[i][0]))
		}
	}
}

func TestBriefTopicFilter(t *testing.T) {
	sum := &countingSummarizer{}
	s, _ := newTestSummaries(sum, 10)
	rec := get(t, Handler(summaryStore(), token, s), "/v1/brief?topics=World,science", "Bearer "+token)
	var body briefBody
	decode(t, rec, &body)
	if len(body.Topics) != 1 || body.Topics[0].Name != "world" {
		t.Errorf("topics = %+v, want only world (science has no stories)", body.Topics)
	}
	if sum.brief != 1 {
		t.Errorf("summarizer called %d times, want 1", sum.brief)
	}
}

func TestBriefUsesTopStories(t *testing.T) {
	st := &Store{}
	var stories []dedup.Story
	for i := range BriefStories + 2 {
		stories = append(stories, dedup.Story{ID: fmt.Sprint("s", i), Title: fmt.Sprint("Story ", i), URL: fmt.Sprint("https://a.example/", i), Category: "world"})
	}
	st.Set(Snapshot{UpdatedAt: time.Now(), Stories: stories})
	sum := &countingSummarizer{}
	s, _ := newTestSummaries(sum, 10)

	var body briefBody
	decode(t, get(t, Handler(st, token, s), "/v1/brief", "Bearer "+token), &body)
	if got := body.Topics[0].StoryIDs; len(got) != BriefStories || got[0] != "s0" {
		t.Errorf("story_ids = %v, want the first %d in ranked order", got, BriefStories)
	}
}

func TestBriefIsCachedForADay(t *testing.T) {
	sum := &countingSummarizer{}
	s, clock := newTestSummaries(sum, 10)
	h := Handler(summaryStore(), token, s)

	get(t, h, "/v1/brief?topics=world", "Bearer "+token)
	clock.add(23 * time.Hour)
	get(t, h, "/v1/brief?topics=world", "Bearer "+token)
	if sum.brief != 1 {
		t.Errorf("after 23h: %d calls, want 1", sum.brief)
	}
	clock.add(2 * time.Hour)
	var body briefBody
	decode(t, get(t, h, "/v1/brief?topics=world", "Bearer "+token), &body)
	if sum.brief != 2 || body.Topics[0].GeneratedAt != "2026-12-19T11:00:00Z" {
		t.Errorf("after 25h: %d calls, generated_at %q; want a new brief", sum.brief, body.Topics[0].GeneratedAt)
	}
}

func TestDailyCallLimit(t *testing.T) {
	sum := &countingSummarizer{}
	s, clock := newTestSummaries(sum, 1)
	h := Handler(summaryStore(), token, s)

	if rec := get(t, h, "/v1/stories/quake/detail", "Bearer "+token); rec.Code != http.StatusOK {
		t.Fatalf("first call: status %d", rec.Code)
	}
	if rec := get(t, h, "/v1/stories/chips/detail", "Bearer "+token); rec.Code != http.StatusTooManyRequests {
		t.Errorf("over the limit: status %d, want 429", rec.Code)
	}
	// Cached answers do not count.
	if rec := get(t, h, "/v1/stories/quake/detail", "Bearer "+token); rec.Code != http.StatusOK {
		t.Errorf("cached: status %d, want 200", rec.Code)
	}
	clock.add(14 * time.Hour) // past midnight UTC
	if rec := get(t, h, "/v1/stories/chips/detail", "Bearer "+token); rec.Code != http.StatusOK {
		t.Errorf("next day: status %d, want 200", rec.Code)
	}
	if sum.detail != 2 {
		t.Errorf("summarizer called %d times, want 2", sum.detail)
	}
}

func TestSummariesOff(t *testing.T) {
	h := Handler(summaryStore(), token, nil)
	for _, path := range []string{"/v1/brief", "/v1/stories/quake/detail"} {
		rec := get(t, h, path, "Bearer "+token)
		var body struct {
			Error string `json:"error"`
		}
		decode(t, rec, &body)
		if rec.Code != http.StatusServiceUnavailable || body.Error == "" {
			t.Errorf("%s: status %d, error %q; want 503 with a message", path, rec.Code, body.Error)
		}
	}
}

func TestDetailRegeneratesWhenTextChanges(t *testing.T) {
	sum := &countingSummarizer{}
	s, _ := newTestSummaries(sum, 10)
	st := summaryStore()
	h := Handler(st, token, s)

	get(t, h, "/v1/stories/quake/detail", "Bearer "+token)
	snap, _ := st.Get()
	stories := slices.Clone(snap.Stories)
	stories[0].Title = "Quake strikes Japan, 3 dead"
	snap.Stories = stories
	st.Set(snap)
	get(t, h, "/v1/stories/quake/detail", "Bearer "+token)
	if sum.detail != 2 {
		t.Errorf("summarizer called %d times, want 2 after a corrected title", sum.detail)
	}
}

func TestSummaryCallTimesOut(t *testing.T) {
	sum := &countingSummarizer{during: func(ctx context.Context) { <-ctx.Done() }}
	s, _ := newTestSummaries(sum, 10)
	s.CallTimeout = 50 * time.Millisecond

	start := time.Now()
	rec := get(t, Handler(summaryStore(), token, s), "/v1/stories/quake/detail", "Bearer "+token)
	if rec.Code != http.StatusBadGateway {
		t.Errorf("status = %d, want 502", rec.Code)
	}
	if d := time.Since(start); d > 2*time.Second {
		t.Errorf("request took %v, want it bounded by the call timeout", d)
	}
}

func TestAbandonedRequestCostsNothing(t *testing.T) {
	sum := &countingSummarizer{}
	s, _ := newTestSummaries(sum, 10)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	req := httptest.NewRequest(http.MethodGet, "/v1/stories/quake/detail", nil).WithContext(ctx)
	req.Header.Set("Authorization", "Bearer "+token)
	Handler(summaryStore(), token, s).ServeHTTP(httptest.NewRecorder(), req)

	if sum.detail != 0 {
		t.Errorf("summarizer called %d times for a request that was already gone", sum.detail)
	}
	s.mu.Lock()
	calls := s.calls
	s.mu.Unlock()
	if calls != 0 {
		t.Errorf("%d calls counted, want 0", calls)
	}
}

func TestPaidAnswerIsCachedWhenClientLeaves(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	sum := &countingSummarizer{during: func(context.Context) { cancel() }}
	s, _ := newTestSummaries(sum, 10)
	h := Handler(summaryStore(), token, s)

	req := httptest.NewRequest(http.MethodGet, "/v1/stories/quake/detail", nil).WithContext(ctx)
	req.Header.Set("Authorization", "Bearer "+token)
	h.ServeHTTP(httptest.NewRecorder(), req)

	sum.mu.Lock()
	sum.during = nil
	sum.mu.Unlock()
	if rec := get(t, h, "/v1/stories/quake/detail", "Bearer "+token); rec.Code != http.StatusOK {
		t.Errorf("status = %d, want 200", rec.Code)
	}
	if sum.detail != 1 {
		t.Errorf("summarizer called %d times, want 1: the first answer was paid for", sum.detail)
	}
}

func TestBriefDropsStoriesThatLeft(t *testing.T) {
	sum := &countingSummarizer{}
	s, _ := newTestSummaries(sum, 10)
	st := &Store{}
	st.Set(Snapshot{UpdatedAt: time.Now(), Stories: []dedup.Story{
		{ID: "a", Title: "A", URL: "https://a.example/a", Category: "world"},
		{ID: "b", Title: "B", URL: "https://a.example/b", Category: "world"},
	}})
	h := Handler(st, token, s)

	get(t, h, "/v1/brief", "Bearer "+token)
	snap, _ := st.Get()
	snap.Stories = snap.Stories[1:]
	st.Set(snap)

	var body briefBody
	decode(t, get(t, h, "/v1/brief", "Bearer "+token), &body)
	if sum.brief != 1 {
		t.Errorf("summarizer called %d times, want 1: a story ageing out doesn't rewrite the daily brief", sum.brief)
	}
	if !slices.Equal(body.Topics[0].StoryIDs, []string{"b"}) {
		t.Errorf("story_ids = %v, want only the story still in the digest", body.Topics[0].StoryIDs)
	}
}

func TestBriefServesOldBriefOverLimit(t *testing.T) {
	sum := &countingSummarizer{}
	s, clock := newTestSummariesTTL(sum, 1, time.Hour)
	h := Handler(summaryStore(), token, s)

	get(t, h, "/v1/brief?topics=world", "Bearer "+token)
	clock.add(2 * time.Hour) // expired, same UTC day, limit used up
	rec := get(t, h, "/v1/brief?topics=world", "Bearer "+token)
	var body briefBody
	decode(t, rec, &body)
	if rec.Code != http.StatusOK || len(body.Topics) != 1 || body.Topics[0].Brief == "" || body.Topics[0].GeneratedAt != "2026-12-18T10:00:00Z" {
		t.Errorf("status %d, body %+v; want the earlier brief", rec.Code, body)
	}
}

func TestBriefTopicErrorsArePerTopic(t *testing.T) {
	sum := &countingSummarizer{failTopic: "tech"}
	s, _ := newTestSummaries(sum, 10)
	rec := get(t, Handler(summaryStore(), token, s), "/v1/brief", "Bearer "+token)
	var body briefBody
	decode(t, rec, &body)
	if rec.Code != http.StatusOK || len(body.Topics) != 2 {
		t.Fatalf("status %d, body %+v; want 200 with both topics", rec.Code, body)
	}
	tech, world := body.Topics[0], body.Topics[1]
	if tech.Error == "" || tech.Brief != "" {
		t.Errorf("tech = %+v, want an error and no brief", tech)
	}
	if world.Error != "" || world.Brief == "" {
		t.Errorf("world = %+v, want a brief", world)
	}
}

func TestBriefOverLimitWithoutOldBrief(t *testing.T) {
	sum := &countingSummarizer{}
	s, _ := newTestSummaries(sum, 1)
	var body briefBody
	decode(t, get(t, Handler(summaryStore(), token, s), "/v1/brief", "Bearer "+token), &body)
	if body.Topics[0].Error != "" || body.Topics[1].Error != ErrDailyLimit.Error() {
		t.Errorf("topics = %+v, want tech written and world over the daily limit", body.Topics)
	}
}

func TestWarmWritesBriefsAhead(t *testing.T) {
	sum := &countingSummarizer{}
	s, _ := newTestSummaries(sum, 10)
	st := summaryStore()

	s.Warm(context.Background(), st)
	if sum.brief != 2 {
		t.Fatalf("Warm made %d brief calls, want 2 (tech, world)", sum.brief)
	}
	get(t, Handler(st, token, s), "/v1/brief", "Bearer "+token)
	if sum.brief != 2 {
		t.Errorf("GET /v1/brief after Warm made %d more calls, want 0", sum.brief-2)
	}
	s.Warm(context.Background(), &Store{}) // before the first refresh: nothing to do
}

// matchStories has two reports of the Kerch strike under different
// headlines, from two trusted outlets, with an unrelated story between them.
func matchStories() []dedup.Story {
	e := func(source, title, link, published string) dedup.Entry {
		return dedup.Entry{Source: source, Category: "world", Trusted: true,
			Item: feed.Item{Title: title, Link: link, Published: at(published)}}
	}
	stories := dedup.Group([]dedup.Entry{
		e("Guardian", "Kerch bridge hit by Ukrainian strike", "https://guardian.example/kerch", "2026-12-17T10:00:00Z"),
		e("NPR", "Markets close higher", "https://npr.example/markets", "2026-12-17T11:00:00Z"),
		e("BBC", "Ukraine strikes Russian bridge to Crimea", "https://bbc.example/kerch", "2026-12-17T09:00:00Z"),
	})
	digest.Sort(stories)
	return stories
}

func TestMatchMergesAndReranks(t *testing.T) {
	stories := matchStories() // NPR (newest), Guardian, BBC; all confirmed by 1
	sum := &countingSummarizer{groups: [][]int{{1, 2}}}
	s, _ := newTestSummaries(sum, 10)

	got := s.Match(context.Background(), stories)

	if len(got) != 2 {
		t.Fatalf("got %d stories, want 2: %+v", len(got), got)
	}
	if got[0].Source != "BBC" || got[0].ConfirmedBy != 2 || len(got[0].AlsoReportedBy) != 1 {
		t.Errorf("first story = %s, confirmed by %d; want the merged Kerch story (BBC leads, 2 outlets) ranked first", got[0].Source, got[0].ConfirmedBy)
	}
	if len(sum.matchIn) != 3 || sum.matchIn[0].Title != "Markets close higher" {
		t.Errorf("summarizer saw %+v, want one report per story in digest order", sum.matchIn)
	}
}

func TestMatchCountsTowardLimit(t *testing.T) {
	sum := &countingSummarizer{}
	s, _ := newTestSummaries(sum, 1)
	s.Match(context.Background(), matchStories())
	if rec := get(t, Handler(summaryStore(), token, s), "/v1/stories/quake/detail", "Bearer "+token); rec.Code != http.StatusTooManyRequests {
		t.Errorf("detail after a match with a limit of 1: status %d, want 429", rec.Code)
	}
}

func TestMatchKeepsStoriesOnFailure(t *testing.T) {
	for name, setup := range map[string]func() (*Summaries, *countingSummarizer){
		"error": func() (*Summaries, *countingSummarizer) {
			sum := &countingSummarizer{err: errors.New("boom")}
			s, _ := newTestSummaries(sum, 10)
			return s, sum
		},
		"over limit": func() (*Summaries, *countingSummarizer) {
			sum := &countingSummarizer{groups: [][]int{{1, 2}}}
			s, _ := newTestSummaries(sum, 1)
			s.Match(context.Background(), matchStories()) // uses the one call
			return s, sum
		},
	} {
		t.Run(name, func(t *testing.T) {
			s, _ := setup()
			logged := &strings.Builder{}
			s.Logf = func(f string, a ...any) { fmt.Fprintf(logged, f, a...) }
			in := matchStories()
			got := s.Match(context.Background(), in)
			if len(got) != len(in) {
				t.Errorf("got %d stories, want the %d unmatched ones", len(got), len(in))
			}
			if !strings.Contains(logged.String(), "match") {
				t.Errorf("the failure should be logged; log = %q", logged.String())
			}
		})
	}
}

func TestMatchIgnoresGroupsWithARepeatedSource(t *testing.T) {
	// One outlet doesn't report the same event as two stories, so a group
	// like that is a mistake or an injected "group everything".
	e := func(source, title, link string) dedup.Entry {
		return dedup.Entry{Source: source, Category: "world", Trusted: true, Item: feed.Item{Title: title, Link: link}}
	}
	stories := dedup.Group([]dedup.Entry{
		e("BBC", "Storm floods coast", "https://bbc.example/storm"),
		e("BBC", "Budget passes vote", "https://bbc.example/budget"),
		e("NPR", "Coastal towns flooded", "https://npr.example/storm"),
	})
	sum := &countingSummarizer{groups: [][]int{{0, 1, 2}}}
	s, _ := newTestSummaries(sum, 10)
	if got := s.Match(context.Background(), stories); len(got) != 3 {
		t.Errorf("got %d stories, want 3 (the group names BBC twice)", len(got))
	}
}

func TestMatchIgnoresGroupsAcrossTopics(t *testing.T) {
	e := func(source, category, title, link string) dedup.Entry {
		return dedup.Entry{Source: source, Category: category, Trusted: true, Item: feed.Item{Title: title, Link: link}}
	}
	stories := dedup.Group([]dedup.Entry{
		e("BBC", "world", "Chip export ban announced", "https://bbc.example/chips"),
		e("Verge", "tech", "New limits on chip exports", "https://verge.example/chips"),
	})
	sum := &countingSummarizer{groups: [][]int{{0, 1}}}
	s, _ := newTestSummaries(sum, 10)
	if got := s.Match(context.Background(), stories); len(got) != 2 {
		t.Errorf("got %d stories, want 2: merging would take the story out of one topic", len(got))
	}
}

func TestMatchOneStoryMakesNoCall(t *testing.T) {
	sum := &countingSummarizer{}
	s, _ := newTestSummaries(sum, 10)
	s.Match(context.Background(), matchStories()[:1])
	if sum.match != 0 {
		t.Errorf("summarizer called %d times for one story, want 0", sum.match)
	}
}
