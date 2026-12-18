package pipeline

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/omerlevy11/feedbrief/internal/config"
	"github.com/omerlevy11/feedbrief/internal/fetch"
)

var now = time.Date(2026, 12, 18, 9, 0, 0, 0, time.UTC)

const deskFeed = `<?xml version="1.0"?><rss version="2.0"><channel><title>Desk</title>
<item><title>Magnitude 7.1 earthquake strikes southern Japan</title><link>https://desk.example/quake</link><pubDate>Fri, 18 Dec 2026 06:00:00 GMT</pubDate></item>
<item><title>Why the quake response failed</title><link>https://desk.example/opinion/quake</link><pubDate>Fri, 18 Dec 2026 07:00:00 GMT</pubDate></item>
<item><title>Story from a blocked site</title><link>https://www.blocked.example/x</link><pubDate>Fri, 18 Dec 2026 07:30:00 GMT</pubDate></item>
<item><title>Old summit ends without a deal</title><link>https://desk.example/summit</link><pubDate>Fri, 11 Dec 2026 12:00:00 GMT</pubDate></item>
</channel></rss>`

const wireFeed = `<?xml version="1.0"?><rss version="2.0"><channel><title>Wire</title>
<item><title>Magnitude 7.1 earthquake strikes southern Japan</title><link>https://wire.example/asia/quake</link><pubDate>Fri, 18 Dec 2026 06:20:00 GMT</pubDate></item>
<item><title>Markets close higher on Friday</title><link>https://wire.example/markets</link><pubDate>Fri, 18 Dec 2026 08:00:00 GMT</pubDate></item>
</channel></rss>`

func server(t *testing.T) *httptest.Server {
	t.Helper()
	mux := http.NewServeMux()
	mux.HandleFunc("/desk.xml", func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte(deskFeed)) })
	mux.HandleFunc("/wire.xml", func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte(wireFeed)) })
	mux.HandleFunc("/broken.xml", func(w http.ResponseWriter, _ *http.Request) { http.Error(w, "nope", http.StatusInternalServerError) })
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return srv
}

func testConfig(srv *httptest.Server, wireTrust string) *config.Config {
	return &config.Config{
		Feeds: []config.Feed{
			{Name: "Desk", URL: srv.URL + "/desk.xml", Category: "world", Trust: config.TrustHigh},
			{Name: "Wire", URL: srv.URL + "/wire.xml", Trust: wireTrust},
			{Name: "Broken", URL: srv.URL + "/broken.xml", Trust: config.TrustStandard},
		},
		BlockedDomains:      []string{"blocked.example"},
		ExcludePathSegments: []string{"opinion"},
	}
}

func titles(r Result) []string {
	var out []string
	for _, s := range r.Stories {
		out = append(out, s.Title)
	}
	return out
}

func TestRun(t *testing.T) {
	srv := server(t)

	got := Run(context.Background(), testConfig(srv, config.TrustStandard), now, 24*time.Hour, fetch.Options{})

	want := []string{"Magnitude 7.1 earthquake strikes southern Japan", "Markets close higher on Friday"}
	if g := titles(got); len(g) != len(want) || g[0] != want[0] || g[1] != want[1] {
		t.Fatalf("stories = %q, want %q (confirmed first, then newest; blocked, opinion and old stories dropped)", g, want)
	}
	if c := got.Stories[0].ConfirmedBy; c != 2 {
		t.Errorf("quake ConfirmedBy = %d, want 2", c)
	}
	if got.Feeds != 3 {
		t.Errorf("Feeds = %d, want 3", got.Feeds)
	}
	if len(got.Failed) != 1 || got.Failed[0].Feed != "Broken" || got.Failed[0].Err == nil {
		t.Errorf("Failed = %+v, want one failure for Broken", got.Failed)
	}
}

func TestRunLowTrustDoesNotConfirm(t *testing.T) {
	srv := server(t)

	got := Run(context.Background(), testConfig(srv, config.TrustLow), now, 24*time.Hour, fetch.Options{})

	if len(got.Stories) == 0 || got.Stories[0].ConfirmedBy != 1 {
		t.Fatalf("stories = %+v, want the quake first with ConfirmedBy 1", got.Stories)
	}
}

func TestRunAllFailed(t *testing.T) {
	srv := server(t)
	cfg := &config.Config{Feeds: []config.Feed{{Name: "Broken", URL: srv.URL + "/broken.xml", Trust: config.TrustStandard}}}

	got := Run(context.Background(), cfg, now, 24*time.Hour, fetch.Options{})

	if !got.AllFailed() {
		t.Errorf("AllFailed() = false, want true; result %+v", got)
	}
	var fe FeedError
	if !errors.As(got.Failed[0], &fe) || fe.Error() == "" {
		t.Errorf("Failed[0] = %#v, want a FeedError with a message", got.Failed[0])
	}
}
