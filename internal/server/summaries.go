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
	"github.com/omerlevy11/feedbrief/internal/summarize"
)

// BriefStories is how many of a topic's top-ranked stories go into its brief.
const BriefStories = 5

// ErrDailyLimit is returned when the day's summarizer calls are used up.
var ErrDailyLimit = errors.New("daily summary limit reached")

// Summaries makes and caches the daily briefs and story details.
//
// A story's detail is written on first request and kept until the story's
// set of reports changes. A topic's brief is kept for briefTTL. Only calls
// that reach the summarizer count toward the daily limit, which resets at
// midnight UTC. Calls are made one at a time, so concurrent requests for the
// same summary wait for the first one instead of paying twice.
type Summaries struct {
	summarizer summarize.Summarizer
	maxCalls   int
	briefTTL   time.Duration
	now        func() time.Time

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
		summarizer: s,
		maxCalls:   maxCalls,
		briefTTL:   briefTTL,
		now:        now,
		details:    make(map[string]detailEntry),
		briefs:     make(map[string]briefEntry),
	}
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
	urls := make([]string, len(reports))
	for i, r := range reports {
		urls[i] = r.URL
	}
	key := strings.Join(urls, "\n")

	s.mu.Lock()
	defer s.mu.Unlock()
	if e, ok := s.details[story.ID]; ok && e.key == key {
		return e, nil
	}
	if err := s.spend(); err != nil {
		return detailEntry{}, err
	}
	text, err := s.summarizer.Detail(ctx, reports)
	if err != nil {
		return detailEntry{}, err
	}
	live := make(map[string]bool, len(stories))
	for _, st := range stories {
		live[st.ID] = true
	}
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
// ranked order.
func (s *Summaries) brief(ctx context.Context, topic string, top []dedup.Story) (briefEntry, error) {
	key := strings.ToLower(topic)
	s.mu.Lock()
	defer s.mu.Unlock()
	if e, ok := s.briefs[key]; ok && s.now().Sub(e.at) < s.briefTTL {
		return e, nil
	}
	if err := s.spend(); err != nil {
		return briefEntry{}, err
	}
	input := make([][]summarize.Report, len(top))
	ids := make([]string, len(top))
	for i, st := range top {
		input[i] = reportsOf(st)
		ids[i] = st.ID
	}
	text, err := s.summarizer.Brief(ctx, topic, input)
	if err != nil {
		return briefEntry{}, err
	}
	e := briefEntry{text: text, ids: ids, at: s.now().UTC()}
	s.briefs[key] = e
	return e, nil
}

// reportsOf lists a story's reports, lead first.
func reportsOf(st dedup.Story) []summarize.Report {
	out := []summarize.Report{{Source: st.Source, Title: st.Title, Summary: st.Summary, URL: st.URL}}
	for _, r := range st.AlsoReportedBy {
		out = append(out, summarize.Report{Source: r.Source, Title: r.Title, Summary: r.Summary, URL: r.URL})
	}
	return out
}

func (s *Summaries) fail(w http.ResponseWriter, err error) {
	if errors.Is(err, ErrDailyLimit) {
		writeError(w, http.StatusTooManyRequests, err.Error())
		return
	}
	if s.Logf != nil {
		s.Logf("summary: %v", err)
	}
	writeError(w, http.StatusBadGateway, "the summary could not be written; try again later")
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
			sum.fail(w, err)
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
		want := parseTopics(r.URL.Query().Get("topics"))
		// Topics match case-insensitively; the first spelling seen is shown.
		top := make(map[string][]dedup.Story)
		var names []string
		for _, s := range snap.Stories {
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

		type topic struct {
			Name        string   `json:"name"`
			Brief       string   `json:"brief"`
			GeneratedAt string   `json:"generated_at"`
			StoryIDs    []string `json:"story_ids"`
		}
		topics := make([]topic, 0, len(names))
		for _, name := range names {
			e, err := sum.brief(r.Context(), name, top[strings.ToLower(name)])
			if err != nil {
				sum.fail(w, err)
				return
			}
			topics = append(topics, topic{Name: name, Brief: e.text, GeneratedAt: e.at.Format(time.RFC3339), StoryIDs: e.ids})
		}
		writeJSON(w, http.StatusOK, map[string]any{"topics": topics})
	}
}
