// Package fetch downloads and parses many feeds concurrently.
//
// Each feed gets its own timeout and a cap on response size, and a failure in
// one feed is returned in that feed's Result without affecting the others.
package fetch

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"sync"
	"time"

	"github.com/omerlevy11/feedbrief/internal/feed"
)

// Defaults used when the matching Options field is zero.
const (
	DefaultWorkers  = 8
	DefaultTimeout  = 10 * time.Second
	DefaultMaxBytes = 5 << 20 // 5 MiB
)

const userAgent = "feedbrief/0.1 (+https://github.com/omerlevy11/feedbrief)"

// ErrTooLarge is returned when a feed's response body exceeds MaxBytes.
var ErrTooLarge = errors.New("response too large")

// Options configures Fetch. Zero values select the defaults above.
type Options struct {
	Workers  int           // maximum feeds fetched at once
	Timeout  time.Duration // per feed, covering connect, headers and body
	MaxBytes int64         // maximum response body size per feed
	Client   *http.Client  // nil means a client with default settings
}

// Result is the outcome for one feed URL. Exactly one of Items and Err is
// meaningful: Err is non-nil when the feed could not be fetched or parsed.
type Result struct {
	URL   string
	Items []feed.Item
	Err   error
}

// Fetch fetches and parses every URL using at most opts.Workers concurrent
// requests. It returns one Result per URL, in the same order as urls. If ctx
// is cancelled, feeds not yet finished report the context's error.
func Fetch(ctx context.Context, urls []string, opts Options) []Result {
	opts = withDefaults(opts)
	results := make([]Result, len(urls))

	jobs := make(chan int)
	var wg sync.WaitGroup
	for range min(opts.Workers, len(urls)) {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := range jobs {
				results[i] = fetchOne(ctx, urls[i], opts)
			}
		}()
	}
	for i := range urls {
		jobs <- i
	}
	close(jobs)
	wg.Wait()
	return results
}

func withDefaults(opts Options) Options {
	if opts.Workers <= 0 {
		opts.Workers = DefaultWorkers
	}
	if opts.Timeout <= 0 {
		opts.Timeout = DefaultTimeout
	}
	if opts.MaxBytes <= 0 {
		opts.MaxBytes = DefaultMaxBytes
	}
	if opts.Client == nil {
		opts.Client = &http.Client{}
	}
	return opts
}

func fetchOne(ctx context.Context, url string, opts Options) Result {
	res := Result{URL: url}
	if err := ctx.Err(); err != nil {
		res.Err = err
		return res
	}

	ctx, cancel := context.WithTimeout(ctx, opts.Timeout)
	defer cancel()

	body, finalURL, err := download(ctx, opts.Client, url, opts.MaxBytes)
	if err != nil {
		res.Err = err
		return res
	}
	res.Items, res.Err = feed.Parse(bytes.NewReader(body), finalURL)
	return res
}

// download GETs url and returns the body and the URL it was finally served
// from after redirects, which is the base for relative links.
func download(ctx context.Context, client *http.Client, url string, maxBytes int64) ([]byte, string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, "", fmt.Errorf("build request: %w", err)
	}
	req.Header.Set("User-Agent", userAgent)
	req.Header.Set("Accept", "application/rss+xml, application/atom+xml, application/xml;q=0.9, text/xml;q=0.9, */*;q=0.5")

	resp, err := client.Do(req)
	if err != nil {
		return nil, "", err
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		return nil, "", fmt.Errorf("unexpected status %s", resp.Status)
	}

	// Read one byte past the limit so an exactly-full body is accepted and an
	// oversized one is detected without reading it all.
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxBytes+1))
	if err != nil {
		return nil, "", fmt.Errorf("read body: %w", err)
	}
	if int64(len(body)) > maxBytes {
		return nil, "", fmt.Errorf("%w: more than %d bytes", ErrTooLarge, maxBytes)
	}
	return body, resp.Request.URL.String(), nil
}
