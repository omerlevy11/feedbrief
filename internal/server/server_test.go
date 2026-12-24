package server

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/omerlevy11/feedbrief/internal/dedup"
	"github.com/omerlevy11/feedbrief/internal/pipeline"
)

const token = "test-token"

func at(s string) *time.Time {
	t, err := time.Parse(time.RFC3339, s)
	if err != nil {
		panic(err)
	}
	return &t
}

func sampleStore() *Store {
	st := &Store{}
	st.Set(Snapshot{
		UpdatedAt: time.Date(2026, 12, 18, 9, 0, 0, 0, time.UTC),
		Stories: []dedup.Story{
			{ID: "quake", Title: "Quake strikes Japan", URL: "https://a.example/quake", Source: "Desk", Category: "world", Published: at("2026-12-18T06:00:00Z"), ConfirmedBy: 2},
			{ID: "chips", Title: "New chip factory opens", URL: "https://b.example/chips", Source: "Tech", Category: "tech", Published: at("2026-12-18T07:00:00Z"), ConfirmedBy: 1},
			{ID: "misc", Title: "Uncategorized note", URL: "https://c.example/misc", Source: "Blog"},
		},
		FailedFeeds: []string{"Broken"},
	})
	return st
}

func get(t *testing.T, h http.Handler, path, auth string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodGet, path, nil)
	if auth != "" {
		req.Header.Set("Authorization", auth)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func decode(t *testing.T, rec *httptest.ResponseRecorder, v any) {
	t.Helper()
	if ct := rec.Header().Get("Content-Type"); ct != "application/json" {
		t.Errorf("Content-Type = %q, want application/json", ct)
	}
	if err := json.Unmarshal(rec.Body.Bytes(), v); err != nil {
		t.Fatalf("body is not JSON: %v\n%s", err, rec.Body.String())
	}
}

func TestAuthRequired(t *testing.T) {
	h := Handler(sampleStore(), token, nil)
	for _, path := range []string{"/v1/digest", "/v1/stories/quake", "/v1/topics", "/v1/brief", "/v1/stories/quake/detail"} {
		for name, auth := range map[string]string{
			"missing":     "",
			"wrong token": "Bearer nope",
			"wrong kind":  "Basic " + token,
			"no scheme":   token,
		} {
			if rec := get(t, h, path, auth); rec.Code != http.StatusUnauthorized {
				t.Errorf("%s with %s auth: status = %d, want 401", path, name, rec.Code)
			}
		}
	}
}

func TestHealthNeedsNoAuth(t *testing.T) {
	rec := get(t, Handler(sampleStore(), token, nil), "/healthz", "")
	if rec.Code != http.StatusOK {
		t.Errorf("status = %d, want 200", rec.Code)
	}
}

func TestDigest(t *testing.T) {
	rec := get(t, Handler(sampleStore(), token, nil), "/v1/digest", "Bearer "+token)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200; body %s", rec.Code, rec.Body)
	}
	var body struct {
		UpdatedAt   string           `json:"updated_at"`
		FailedFeeds []string         `json:"failed_feeds"`
		Stories     []map[string]any `json:"stories"`
	}
	decode(t, rec, &body)
	if body.UpdatedAt != "2026-12-18T09:00:00Z" {
		t.Errorf("updated_at = %q", body.UpdatedAt)
	}
	if len(body.FailedFeeds) != 1 || body.FailedFeeds[0] != "Broken" {
		t.Errorf("failed_feeds = %q", body.FailedFeeds)
	}
	if len(body.Stories) != 3 || body.Stories[0]["id"] != "quake" || body.Stories[0]["confirmed_by"] != float64(2) {
		t.Errorf("stories = %v, want all three in store order, using the CLI's JSON fields", body.Stories)
	}
}

func TestDigestFiltersTopics(t *testing.T) {
	rec := get(t, Handler(sampleStore(), token, nil), "/v1/digest?topics=tech,%20Science", "Bearer "+token)

	var body struct {
		Stories []map[string]any `json:"stories"`
	}
	decode(t, rec, &body)
	if len(body.Stories) != 1 || body.Stories[0]["id"] != "chips" {
		t.Errorf("stories = %v, want only the tech story", body.Stories)
	}
}

func TestDigestBeforeFirstRefresh(t *testing.T) {
	rec := get(t, Handler(&Store{}, token, nil), "/v1/digest", "Bearer "+token)
	if rec.Code != http.StatusServiceUnavailable {
		t.Errorf("status = %d, want 503 before the first refresh", rec.Code)
	}
}

func TestStory(t *testing.T) {
	h := Handler(sampleStore(), token, nil)

	rec := get(t, h, "/v1/stories/chips", "Bearer "+token)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
	var story map[string]any
	decode(t, rec, &story)
	if story["title"] != "New chip factory opens" {
		t.Errorf("story = %v", story)
	}

	if rec := get(t, h, "/v1/stories/nope", "Bearer "+token); rec.Code != http.StatusNotFound {
		t.Errorf("unknown id: status = %d, want 404", rec.Code)
	}
}

func TestTopics(t *testing.T) {
	rec := get(t, Handler(sampleStore(), token, nil), "/v1/topics", "Bearer "+token)

	var body struct {
		Topics []struct {
			Name    string `json:"name"`
			Stories int    `json:"stories"`
		} `json:"topics"`
	}
	decode(t, rec, &body)
	if len(body.Topics) != 2 || body.Topics[0].Name != "tech" || body.Topics[1].Name != "world" || body.Topics[1].Stories != 1 {
		t.Errorf("topics = %+v, want tech and world, sorted, with counts; uncategorized left out", body.Topics)
	}
}

func TestOnlyGET(t *testing.T) {
	req := httptest.NewRequest(http.MethodPost, "/v1/digest", strings.NewReader("{}"))
	req.Header.Set("Authorization", "Bearer "+token)
	rec := httptest.NewRecorder()
	Handler(sampleStore(), token, nil).ServeHTTP(rec, req)
	if rec.Code != http.StatusMethodNotAllowed {
		t.Errorf("POST status = %d, want 405", rec.Code)
	}
}

func TestRefreshLoopCallsAfterEachRefresh(t *testing.T) {
	st := &Store{}
	run := func(context.Context) pipeline.Result {
		return pipeline.Result{Feeds: 1, Stories: []dedup.Story{{ID: "s"}}}
	}
	ctx, cancel := context.WithCancel(context.Background())
	sawStore := make(chan bool, 1)
	after := func(context.Context) {
		_, ok := st.Get()
		select {
		case sawStore <- ok:
		default:
		}
		cancel()
	}
	RefreshLoop(ctx, st, run, time.Hour, time.Now, t.Logf, after)
	if !<-sawStore {
		t.Error("after ran before the snapshot was stored")
	}
}

func TestRefreshLoop(t *testing.T) {
	var calls atomic.Int32
	run := func(context.Context) pipeline.Result {
		n := calls.Add(1)
		return pipeline.Result{
			Feeds:   1,
			Stories: []dedup.Story{{ID: "s", Title: "call " + strconv.Itoa(int(n))}},
		}
	}
	st := &Store{}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		RefreshLoop(ctx, st, run, 10*time.Millisecond, func() time.Time { return time.Unix(0, 0) }, t.Logf, nil)
		close(done)
	}()

	deadline := time.Now().Add(2 * time.Second)
	for calls.Load() < 3 && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}
	cancel()
	<-done

	if calls.Load() < 3 {
		t.Fatalf("run called %d times, want at least 3", calls.Load())
	}
	snap, ok := st.Get()
	if !ok || len(snap.Stories) != 1 {
		t.Fatalf("store = %+v, %v; want the latest result", snap, ok)
	}
}

func TestRefreshKeepsOldSnapshotWhenAllFeedsFail(t *testing.T) {
	st := sampleStore()
	failing := func(context.Context) pipeline.Result {
		return pipeline.Result{Feeds: 1, Failed: []pipeline.FeedError{{Feed: "Broken"}}}
	}

	var logged []string
	Refresh(context.Background(), st, failing, time.Now, func(f string, a ...any) { logged = append(logged, f) })

	snap, _ := st.Get()
	if len(snap.Stories) != 3 {
		t.Errorf("stories = %d, want the previous 3 kept when every feed fails", len(snap.Stories))
	}
	if len(logged) != 2 {
		t.Errorf("logged %d messages, want the feed failure and the all-failed note", len(logged))
	}
}
