package fetch

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func rss(items ...string) string {
	var b strings.Builder
	b.WriteString(`<rss version="2.0"><channel>`)
	for _, link := range items {
		fmt.Fprintf(&b, `<item><title>%s</title><link>%s</link></item>`, link, link)
	}
	b.WriteString(`</channel></rss>`)
	return b.String()
}

func serve(t *testing.T, h http.HandlerFunc) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)
	return srv
}

func TestFetchSuccess(t *testing.T) {
	srv := serve(t, func(w http.ResponseWriter, r *http.Request) {
		_, _ = fmt.Fprint(w, rss("https://x.example/a", "https://x.example/b"))
	})

	results := Fetch(context.Background(), []string{srv.URL}, Options{})

	if len(results) != 1 {
		t.Fatalf("got %d results, want 1", len(results))
	}
	r := results[0]
	if r.Err != nil {
		t.Fatalf("Err = %v", r.Err)
	}
	if r.URL != srv.URL {
		t.Errorf("URL = %q, want %q", r.URL, srv.URL)
	}
	if len(r.Items) != 2 || r.Items[0].Link != "https://x.example/a" {
		t.Errorf("Items = %+v", r.Items)
	}
}

func TestFetchOneBrokenFeedDoesNotFailOthers(t *testing.T) {
	good := serve(t, func(w http.ResponseWriter, r *http.Request) {
		_, _ = fmt.Fprint(w, rss("https://x.example/ok"))
	})
	notFound := serve(t, func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "gone", http.StatusNotFound)
	})
	malformed := serve(t, func(w http.ResponseWriter, r *http.Request) {
		_, _ = fmt.Fprint(w, `<rss><channel><item>`)
	})

	urls := []string{notFound.URL, good.URL, malformed.URL}
	results := Fetch(context.Background(), urls, Options{})

	if len(results) != 3 {
		t.Fatalf("got %d results, want 3", len(results))
	}
	for i, r := range results {
		if r.URL != urls[i] {
			t.Errorf("result %d URL = %q, want %q (results must keep input order)", i, r.URL, urls[i])
		}
	}
	if err := results[0].Err; err == nil || !strings.Contains(err.Error(), "404") {
		t.Errorf("404 feed Err = %v, want it to mention 404", err)
	}
	if results[1].Err != nil || len(results[1].Items) != 1 {
		t.Errorf("good feed = %+v", results[1])
	}
	if err := results[2].Err; err == nil || !strings.Contains(err.Error(), "parse feed") {
		t.Errorf("malformed feed Err = %v, want a parse error", err)
	}
}

func TestFetchTimeout(t *testing.T) {
	slow := serve(t, func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-r.Context().Done():
		case <-time.After(5 * time.Second):
		}
	})

	start := time.Now()
	results := Fetch(context.Background(), []string{slow.URL}, Options{Timeout: 50 * time.Millisecond})
	elapsed := time.Since(start)

	if !errors.Is(results[0].Err, context.DeadlineExceeded) {
		t.Errorf("Err = %v, want context.DeadlineExceeded", results[0].Err)
	}
	if elapsed > 2*time.Second {
		t.Errorf("Fetch took %v, want it to stop near the 50ms timeout", elapsed)
	}
}

func TestFetchTimeoutCoversSlowBody(t *testing.T) {
	slow := serve(t, func(w http.ResponseWriter, r *http.Request) {
		_, _ = fmt.Fprint(w, `<rss version="2.0"><channel>`)
		w.(http.Flusher).Flush()
		select {
		case <-r.Context().Done():
		case <-time.After(5 * time.Second):
		}
	})

	results := Fetch(context.Background(), []string{slow.URL}, Options{Timeout: 50 * time.Millisecond})

	if !errors.Is(results[0].Err, context.DeadlineExceeded) {
		t.Errorf("Err = %v, want context.DeadlineExceeded", results[0].Err)
	}
}

func TestFetchRejectsOversizedResponse(t *testing.T) {
	big := serve(t, func(w http.ResponseWriter, r *http.Request) {
		_, _ = fmt.Fprint(w, `<rss version="2.0"><channel><item><title>`)
		_, _ = fmt.Fprint(w, strings.Repeat("x", 2048))
		_, _ = fmt.Fprint(w, `</title><link>https://x.example/</link></item></channel></rss>`)
	})

	results := Fetch(context.Background(), []string{big.URL}, Options{MaxBytes: 1024})

	if !errors.Is(results[0].Err, ErrTooLarge) {
		t.Errorf("Err = %v, want ErrTooLarge", results[0].Err)
	}
}

func TestFetchAcceptsResponseAtSizeLimit(t *testing.T) {
	body := rss("https://x.example/a")
	srv := serve(t, func(w http.ResponseWriter, r *http.Request) {
		_, _ = fmt.Fprint(w, body)
	})

	results := Fetch(context.Background(), []string{srv.URL}, Options{MaxBytes: int64(len(body))})

	if results[0].Err != nil {
		t.Errorf("Err = %v, want nil for a body exactly at the limit", results[0].Err)
	}
}

func TestFetchRespectsWorkerLimit(t *testing.T) {
	var current, peak atomic.Int32
	srv := serve(t, func(w http.ResponseWriter, r *http.Request) {
		n := current.Add(1)
		defer current.Add(-1)
		for {
			p := peak.Load()
			if n <= p || peak.CompareAndSwap(p, n) {
				break
			}
		}
		time.Sleep(20 * time.Millisecond)
		_, _ = fmt.Fprint(w, rss())
	})

	urls := make([]string, 12)
	for i := range urls {
		urls[i] = fmt.Sprintf("%s/feed/%d", srv.URL, i)
	}
	results := Fetch(context.Background(), urls, Options{Workers: 3})

	for i, r := range results {
		if r.Err != nil {
			t.Errorf("result %d Err = %v", i, r.Err)
		}
	}
	if p := peak.Load(); p > 3 {
		t.Errorf("peak concurrency = %d, want at most 3", p)
	}
	if p := peak.Load(); p < 2 {
		t.Errorf("peak concurrency = %d, want fetches to run in parallel", p)
	}
}

func TestFetchCancellation(t *testing.T) {
	var started sync.WaitGroup
	started.Add(2)
	srv := serve(t, func(w http.ResponseWriter, r *http.Request) {
		started.Done()
		<-r.Context().Done()
	})

	ctx, cancel := context.WithCancel(context.Background())
	go func() {
		started.Wait()
		cancel()
	}()

	urls := []string{srv.URL + "/1", srv.URL + "/2", srv.URL + "/3", srv.URL + "/4"}
	start := time.Now()
	results := Fetch(ctx, urls, Options{Workers: 2, Timeout: 10 * time.Second})

	if elapsed := time.Since(start); elapsed > 2*time.Second {
		t.Errorf("Fetch took %v after cancel, want prompt return", elapsed)
	}
	for i, r := range results {
		if !errors.Is(r.Err, context.Canceled) {
			t.Errorf("result %d Err = %v, want context.Canceled", i, r.Err)
		}
	}
}

func TestFetchSendsUserAgent(t *testing.T) {
	var got string
	srv := serve(t, func(w http.ResponseWriter, r *http.Request) {
		got = r.Header.Get("User-Agent")
		_, _ = fmt.Fprint(w, rss())
	})

	Fetch(context.Background(), []string{srv.URL}, Options{})

	if !strings.HasPrefix(got, "feedbrief/") {
		t.Errorf("User-Agent = %q, want it to start with feedbrief/", got)
	}
}

func TestFetchResolvesLinksAgainstFinalURL(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/old", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "/new/feed.xml", http.StatusMovedPermanently)
	})
	mux.HandleFunc("/new/feed.xml", func(w http.ResponseWriter, r *http.Request) {
		_, _ = fmt.Fprint(w, rss("story"))
	})
	srv := serve(t, mux.ServeHTTP)

	results := Fetch(context.Background(), []string{srv.URL + "/old"}, Options{})

	if results[0].Err != nil {
		t.Fatalf("Err = %v", results[0].Err)
	}
	if want := srv.URL + "/new/story"; results[0].Items[0].Link != want {
		t.Errorf("Link = %q, want %q", results[0].Items[0].Link, want)
	}
}

func TestFetchEmptyInput(t *testing.T) {
	if results := Fetch(context.Background(), nil, Options{}); len(results) != 0 {
		t.Errorf("got %d results, want 0", len(results))
	}
}
