package server

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/omerlevy11/feedbrief/internal/dedup"
	"github.com/omerlevy11/feedbrief/internal/digest"
	"github.com/omerlevy11/feedbrief/internal/summarize"
)

// BriefStories is how many of a topic's top-ranked stories go into its brief.
const BriefStories = 5

// DefaultCallTimeout bounds one summarizer call. Summaries are a few
// sentences, so a call that takes longer is stuck.
const DefaultCallTimeout = 45 * time.Second

// ErrDailyLimit is returned when the day's summarizer calls are used up.
var ErrDailyLimit = errors.New("daily summary limit reached")

// Summaries makes and caches the daily briefs and story details.
//
// A story's detail is written on first request and kept until any of the
// story's reports change. A topic's brief is kept for briefTTL; stories that
// leave the digest meanwhile are dropped from its story IDs. Warm writes
// briefs ahead of requests. If a new brief can't be written, the previous
// one is served.
//
// Only calls that reach the summarizer count toward the daily limit, which
// resets at midnight UTC. Calls are made one at a time, so concurrent
// requests for the same summary wait for the first one instead of paying
// twice. Each call is bounded by CallTimeout and finishes even if the client
// leaves, so a paid answer is always cached; a request that is already gone
// when its turn comes makes no call.
type Summaries struct {
	summarizer summarize.Summarizer
	maxCalls   int
	briefTTL   time.Duration
	now        func() time.Time

	// CallTimeout bounds each summarizer call.
	CallTimeout time.Duration

	// Logf, if set, receives summarizer errors.
	Logf func(string, ...any)

	mu      sync.Mutex
	details map[string]detailEntry
	briefs  map[string]briefEntry
	day     string
	calls   int
}

type detailEntry struct {
	key  string
	text string
	at   time.Time
}

type briefEntry struct {
	text string
	ids  []string
	at   time.Time
}

// NewSummaries returns Summaries that call s at most maxCalls times a day
// and keep each topic brief for briefTTL.
func NewSummaries(s summarize.Summarizer, maxCalls int, briefTTL time.Duration, now func() time.Time) *Summaries {
	return &Summaries{
		summarizer:  s,
		maxCalls:    maxCalls,
		briefTTL:    briefTTL,
		now:         now,
		CallTimeout: DefaultCallTimeout,
		details:     make(map[string]detailEntry),
		briefs:      make(map[string]briefEntry),
	}
}

// begin checks that the request still wants an answer, records one
// summarizer call, and returns the context to make it with. s.mu must be
// held.
func (s *Summaries) begin(ctx context.Context) (context.Context, context.CancelFunc, error) {
	if err := ctx.Err(); err != nil {
		return nil, nil, err
	}
	if err := s.spend(); err != nil {
		return nil, nil, err
	}
	callCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), s.CallTimeout)
	return callCtx, cancel, nil
}

// spend records one summarizer call, or returns ErrDailyLimit. s.mu must be
// held.
func (s *Summaries) spend() error {
	day := s.now().UTC().Format(time.DateOnly)
	if day != s.day {
		s.day, s.calls = day, 0
	}
	if s.calls >= s.maxCalls {
		return ErrDailyLimit
	}
	s.calls++
	return nil
}

// detail returns the cached or new detail for story, which must be in
// stories (the current snapshot). Entries for stories that left the
// snapshot are dropped.
func (s *Summaries) detail(ctx context.Context, story dedup.Story, stories []dedup.Story) (detailEntry, error) {
	reports := reportsOf(story)
	parts := make([]string, 0, 3*len(reports))
	for _, r := range reports {
		parts = append(parts, r.URL, r.Title, r.Summary)
	}
	key := strings.Join(parts, "\x00")

	s.mu.Lock()
	defer s.mu.Unlock()
	if e, ok := s.details[story.ID]; ok && e.key == key {
		return e, nil
	}
	callCtx, cancel, err := s.begin(ctx)
	if err != nil {
		return detailEntry{}, err
	}
	defer cancel()
	text, err := s.summarizer.Detail(callCtx, reports)
	if err != nil {
		return detailEntry{}, err
	}
	live := liveIDs(stories)
	for id := range s.details {
		if !live[id] {
			delete(s.details, id)
		}
	}
	e := detailEntry{key: key, text: text, at: s.now().UTC()}
	s.details[story.ID] = e
	return e, nil
}

// brief returns the cached or new brief for topic, from its top stories in
// ranked order. If a new brief can't be written, the previous one is
// returned when there is one.
func (s *Summaries) brief(ctx context.Context, topic string, top []dedup.Story) (briefEntry, error) {
	key := strings.ToLower(topic)
	s.mu.Lock()
	defer s.mu.Unlock()
	old, ok := s.briefs[key]
	if ok && s.now().Sub(old.at) < s.briefTTL {
		return old, nil
	}
	e, err := s.writeBrief(ctx, topic, top)
	if err != nil {
		if ok {
			return old, nil
		}
		return briefEntry{}, err
	}
	s.briefs[key] = e
	return e, nil
}

// writeBrief asks the summarizer for a new brief. s.mu must be held.
func (s *Summaries) writeBrief(ctx context.Context, topic string, top []dedup.Story) (briefEntry, error) {
	callCtx, cancel, err := s.begin(ctx)
	if err != nil {
		return briefEntry{}, err
	}
	defer cancel()
	input := make([][]summarize.Report, len(top))
	ids := make([]string, len(top))
	for i, st := range top {
		input[i] = reportsOf(st)
		ids[i] = st.ID
	}
	text, err := s.summarizer.Brief(callCtx, topic, input)
	if err != nil {
		s.logf("summary: brief %q: %v", topic, err)
		return briefEntry{}, err
	}
	return briefEntry{text: text, ids: ids, at: s.now().UTC()}, nil
}

// liveOnly returns the ids still in live, in order.
func liveOnly(ids []string, live map[string]bool) []string {
	out := make([]string, 0, len(ids))
	for _, id := range ids {
		if live[id] {
			out = append(out, id)
		}
	}
	return out
}

// Warm writes any missing or expired topic briefs for the current digest,
// so the first request of the day doesn't wait on the summarizer. It does
// nothing before the first refresh.
func (s *Summaries) Warm(ctx context.Context, st *Store) {
	snap, ok := st.Get()
	if !ok {
		return
	}
	names, top := topTopics(snap.Stories, nil)
	for _, name := range names {
		if ctx.Err() != nil {
			return
		}
		_, _ = s.brief(ctx, name, top[strings.ToLower(name)])
	}
}

// topTopics groups the top BriefStories stories of each category, keeping
// ranked order. Categories match case-insensitively and are keyed in
// lowercase; names keeps the first spelling seen, sorted. want, if not
// empty, limits the result to those (lowercase) categories.
func topTopics(stories []dedup.Story, want map[string]bool) ([]string, map[string][]dedup.Story) {
	top := make(map[string][]dedup.Story)
	var names []string
	for _, s := range stories {
		key := strings.ToLower(s.Category)
		if key == "" || (len(want) > 0 && !want[key]) || len(top[key]) >= BriefStories {
			continue
		}
		if top[key] == nil {
			names = append(names, s.Category)
		}
		top[key] = append(top[key], s)
	}
	slices.SortFunc(names, func(a, b string) int { return strings.Compare(strings.ToLower(a), strings.ToLower(b)) })
	return names, top
}

func liveIDs(stories []dedup.Story) map[string]bool {
	live := make(map[string]bool, len(stories))
	for _, st := range stories {
		live[st.ID] = true
	}
	return live
}

// Match asks the summarizer which stories report the same event, merges
// them (see dedup.Merge) and ranks the result again, so stories confirmed
// across outlets move up. It counts toward the daily limit. If the call
// can't be made or fails, it logs why and returns stories unchanged, since
// unmatched stories are still a correct digest.
//
// The groups come from a model reading untrusted headlines, so a group is
// skipped when it spans categories (the merged story would leave a topic)
// or names one source twice (an outlet doesn't report one event as two
// stories, and this stops a "group everything" answer).
func (s *Summaries) Match(ctx context.Context, stories []dedup.Story) []dedup.Story {
	if len(stories) < 2 {
		return stories
	}
	leads := make([]summarize.Report, len(stories))
	for i, st := range stories {
		leads[i] = leadOf(st)
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	callCtx, cancel, err := s.begin(ctx)
	if err != nil {
		s.logf("summary: match skipped: %v", err)
		return stories
	}
	defer cancel()
	groups, err := s.summarizer.Match(callCtx, leads)
	if err != nil {
		s.logf("summary: match: %v", err)
		return stories
	}

	var ids [][]string
	for _, g := range groups {
		if group, ok := plausibleGroup(stories, g); ok {
			ids = append(ids, group)
		} else {
			s.logf("summary: match: skipped group %v", g)
		}
	}
	merged := dedup.Merge(stories, ids)
	digest.Sort(merged)
	return merged
}

// plausibleGroup returns the IDs of the stories at indexes g, or false if g
// has an index out of range, spans categories, or names a source twice.
func plausibleGroup(stories []dedup.Story, g []int) ([]string, bool) {
	ids := make([]string, 0, len(g))
	sources := make(map[string]bool, len(g))
	for _, n := range g {
		if n < 0 || n >= len(stories) {
			return nil, false
		}
		st := stories[n]
		if sources[st.Source] || !strings.EqualFold(st.Category, stories[g[0]].Category) {
			return nil, false
		}
		sources[st.Source] = true
		ids = append(ids, st.ID)
	}
	return ids, true
}

// leadOf is a story's own report.
func leadOf(st dedup.Story) summarize.Report {
	return summarize.Report{Source: st.Source, Title: st.Title, Summary: st.Summary, URL: st.URL}
}

// reportsOf lists a story's reports, lead first.
func reportsOf(st dedup.Story) []summarize.Report {
	out := []summarize.Report{leadOf(st)}
	for _, r := range st.AlsoReportedBy {
		out = append(out, summarize.Report{Source: r.Source, Title: r.Title, Summary: r.Summary, URL: r.URL})
	}
	return out
}

// failure maps a summary error to an HTTP status and a message for clients.
// Other errors stay in the server log.
func failure(err error) (int, string) {
	if errors.Is(err, ErrDailyLimit) {
		return http.StatusTooManyRequests, err.Error()
	}
	return http.StatusBadGateway, "the summary could not be written; try again later"
}

func (s *Summaries) logf(format string, args ...any) {
	if s.Logf != nil {
		s.Logf(format, args...)
	}
}

func summariesOff(w http.ResponseWriter) {
	writeError(w, http.StatusServiceUnavailable, "summaries are off on this server")
}

func handleDetail(st *Store, sum *Summaries) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if sum == nil {
			summariesOff(w)
			return
		}
		snap, ok := ready(w, st)
		if !ok {
			return
		}
		id := r.PathValue("id")
		i := slices.IndexFunc(snap.Stories, func(s dedup.Story) bool { return s.ID == id })
		if i < 0 {
			writeError(w, http.StatusNotFound, "story not found")
			return
		}
		story := snap.Stories[i]
		e, err := sum.detail(r.Context(), story, snap.Stories)
		if err != nil {
			if !errors.Is(err, ErrDailyLimit) {
				sum.logf("summary: detail %q: %v", story.ID, err)
			}
			status, msg := failure(err)
			writeError(w, status, msg)
			return
		}
		type report struct {
			Source  string `json:"source"`
			Title   string `json:"title"`
			Summary string `json:"summary"`
			URL     string `json:"url"`
		}
		reports := reportsOf(story)
		out := make([]report, len(reports))
		for i, rep := range reports {
			out[i] = report(rep)
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"id":           story.ID,
			"detail":       e.text,
			"generated_at": e.at.Format(time.RFC3339),
			"reports":      out,
		})
	}
}

func handleBrief(st *Store, sum *Summaries) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if sum == nil {
			summariesOff(w)
			return
		}
		snap, ok := ready(w, st)
		if !ok {
			return
		}
		names, top := topTopics(snap.Stories, parseTopics(r.URL.Query().Get("topics")))
		live := liveIDs(snap.Stories)

		// A topic that fails carries an error instead of failing the
		// whole response, so the others still show.
		type topic struct {
			Name        string   `json:"name"`
			Brief       string   `json:"brief,omitempty"`
			GeneratedAt string   `json:"generated_at,omitempty"`
			StoryIDs    []string `json:"story_ids"`
			Error       string   `json:"error,omitempty"`
		}
		topics := make([]topic, 0, len(names))
		for _, name := range names {
			e, err := sum.brief(r.Context(), name, top[strings.ToLower(name)])
			if err != nil {
				_, msg := failure(err)
				topics = append(topics, topic{Name: name, StoryIDs: []string{}, Error: msg})
				continue
			}
			topics = append(topics, topic{Name: name, Brief: e.text, GeneratedAt: e.at.Format(time.RFC3339), StoryIDs: liveOnly(e.ids, live)})
		}
		writeJSON(w, http.StatusOK, map[string]any{"topics": topics})
	}
}
