// Package server serves the latest digest over a small read-only HTTP API.
//
// A background loop runs the pipeline on a timer and stores the result in a
// Store; requests only read the stored snapshot, so they never wait on feeds.
// Every /v1 endpoint requires "Authorization: Bearer <token>".
//
//	GET /healthz                   200 "ok", no auth
//	GET /v1/digest?topics=a,b      the ranked stories, optionally only these categories
//	GET /v1/stories/{id}           one story
//	GET /v1/topics                 categories with story counts
//	GET /v1/brief?topics=a,b       a short brief per topic, kept for a day
//	GET /v1/stories/{id}/detail    a longer summary of one story, from all its reports
//
// The two summary endpoints answer 503 when the server has no Summaries,
// 429 when the day's summarizer calls are used up, and 502 when the
// summarizer fails.
//
// Stories use the same JSON fields as the CLI's --json output.
package server

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"net/http"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/omerlevy11/feedbrief/internal/dedup"
	"github.com/omerlevy11/feedbrief/internal/digest"
	"github.com/omerlevy11/feedbrief/internal/pipeline"
)

// Snapshot is the result of one refresh.
type Snapshot struct {
	UpdatedAt   time.Time
	Stories     []dedup.Story
	FailedFeeds []string
}

// Store holds the latest snapshot. It is safe for concurrent use.
type Store struct {
	mu   sync.RWMutex
	snap Snapshot
	set  bool
}

// Set replaces the stored snapshot.
func (s *Store) Set(snap Snapshot) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.snap, s.set = snap, true
}

// Get returns the stored snapshot, and false if none has been set yet.
func (s *Store) Get() (Snapshot, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.snap, s.set
}

// Refresh runs the pipeline once and stores the result. If every feed
// failed, the previous snapshot is kept, since an empty digest is worse than
// a slightly old one.
// Problems are reported through logf.
func Refresh(ctx context.Context, st *Store, run func(context.Context) pipeline.Result, now func() time.Time, logf func(string, ...any)) {
	res := run(ctx)
	failed := make([]string, len(res.Failed))
	for i, fe := range res.Failed {
		failed[i] = fe.Feed
		logf("refresh: %v", fe)
	}
	if res.AllFailed() {
		logf("refresh: all %d feeds failed; keeping the previous digest", res.Feeds)
		return
	}
	st.Set(Snapshot{UpdatedAt: now().UTC(), Stories: res.Stories, FailedFeeds: failed})
}

// RefreshLoop refreshes immediately, then every interval, until ctx ends.
// after, if not nil, runs after each refresh.
func RefreshLoop(ctx context.Context, st *Store, run func(context.Context) pipeline.Result, interval time.Duration, now func() time.Time, logf func(string, ...any), after func(context.Context)) {
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		Refresh(ctx, st, run, now, logf)
		if after != nil {
			after(ctx)
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

// Handler returns the API handler. token must not be empty. sum may be nil,
// which turns the summary endpoints off.
func Handler(st *Store, token string, sum *Summaries) http.Handler {
	api := http.NewServeMux()
	api.HandleFunc("GET /v1/brief", handleBrief(st, sum))
	api.HandleFunc("GET /v1/stories/{id}/detail", handleDetail(st, sum))
	api.HandleFunc("GET /v1/digest", func(w http.ResponseWriter, r *http.Request) {
		snap, ok := ready(w, st)
		if !ok {
			return
		}
		topics := parseTopics(r.URL.Query().Get("topics"))
		stories := make([]digest.JSONStory, 0, len(snap.Stories))
		for _, s := range snap.Stories {
			if len(topics) == 0 || topics[strings.ToLower(s.Category)] {
				stories = append(stories, digest.ToJSON(s))
			}
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"updated_at":   snap.UpdatedAt.Format(time.RFC3339),
			"failed_feeds": nonNil(snap.FailedFeeds),
			"stories":      stories,
		})
	})
	api.HandleFunc("GET /v1/stories/{id}", func(w http.ResponseWriter, r *http.Request) {
		snap, ok := ready(w, st)
		if !ok {
			return
		}
		id := r.PathValue("id")
		for _, s := range snap.Stories {
			if s.ID == id {
				writeJSON(w, http.StatusOK, digest.ToJSON(s))
				return
			}
		}
		writeError(w, http.StatusNotFound, "story not found")
	})
	api.HandleFunc("GET /v1/topics", func(w http.ResponseWriter, _ *http.Request) {
		snap, ok := ready(w, st)
		if !ok {
			return
		}
		counts := make(map[string]int)
		for _, s := range snap.Stories {
			if s.Category != "" {
				counts[s.Category]++
			}
		}
		type topic struct {
			Name    string `json:"name"`
			Stories int    `json:"stories"`
		}
		topics := make([]topic, 0, len(counts))
		for name, n := range counts {
			topics = append(topics, topic{name, n})
		}
		slices.SortFunc(topics, func(a, b topic) int { return strings.Compare(a.Name, b.Name) })
		writeJSON(w, http.StatusOK, map[string]any{"topics": topics})
	})

	root := http.NewServeMux()
	root.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		_, _ = w.Write([]byte("ok\n"))
	})
	root.Handle("/v1/", requireToken(token, api))
	return root
}

func requireToken(token string, next http.Handler) http.Handler {
	want := []byte("Bearer " + token)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got := []byte(r.Header.Get("Authorization"))
		if token == "" || subtle.ConstantTimeCompare(got, want) != 1 {
			w.Header().Set("WWW-Authenticate", `Bearer realm="feedbrief"`)
			writeError(w, http.StatusUnauthorized, "missing or wrong token")
			return
		}
		next.ServeHTTP(w, r)
	})
}

func ready(w http.ResponseWriter, st *Store) (Snapshot, bool) {
	snap, ok := st.Get()
	if !ok {
		writeError(w, http.StatusServiceUnavailable, "the first refresh has not finished yet")
	}
	return snap, ok
}

func parseTopics(raw string) map[string]bool {
	topics := make(map[string]bool)
	for _, t := range strings.Split(raw, ",") {
		if t = strings.ToLower(strings.TrimSpace(t)); t != "" {
			topics[t] = true
		}
	}
	return topics
}

func nonNil(s []string) []string {
	if s == nil {
		return []string{}
	}
	return s
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	enc := json.NewEncoder(w)
	enc.SetEscapeHTML(false)
	// An encode error here means the client went away; there is no one
	// left to tell.
	_ = enc.Encode(v)
}

func writeError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": msg})
}
