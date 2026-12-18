// Package pipeline turns a config into a ranked list of stories: it fetches
// every feed, drops blocked and excluded links, groups duplicate reports,
// keeps the stories inside the time window and ranks them.
//
// The CLI and the server both call Run, so they show the same stories.
package pipeline

import (
	"context"
	"fmt"
	"time"

	"github.com/omerlevy11/feedbrief/internal/config"
	"github.com/omerlevy11/feedbrief/internal/dedup"
	"github.com/omerlevy11/feedbrief/internal/digest"
	"github.com/omerlevy11/feedbrief/internal/fetch"
)

// FeedError is a feed that could not be fetched or parsed.
type FeedError struct {
	Feed string // the feed's name from the config
	Err  error
}

func (e FeedError) Error() string { return fmt.Sprintf("feed %q: %v", e.Feed, e.Err) }

func (e FeedError) Unwrap() error { return e.Err }

// Result is the outcome of one Run.
type Result struct {
	Stories []dedup.Story // ranked as digest.Sort does
	Feeds   int           // number of feeds in the config
	Failed  []FeedError   // feeds that failed, in config order
}

// AllFailed reports whether every feed failed.
func (r Result) AllFailed() bool { return r.Feeds > 0 && len(r.Failed) == r.Feeds }

// Run fetches every feed in cfg and returns the stories published within
// window before now (plus undated ones), ranked. A failing feed is recorded
// in Result.Failed and does not stop the others.
func Run(ctx context.Context, cfg *config.Config, now time.Time, window time.Duration, opts fetch.Options) Result {
	urls := make([]string, len(cfg.Feeds))
	for i, f := range cfg.Feeds {
		urls[i] = f.URL
	}
	results := fetch.Fetch(ctx, urls, opts)

	res := Result{Feeds: len(cfg.Feeds)}
	var entries []dedup.Entry
	for i, r := range results {
		f := cfg.Feeds[i]
		if r.Err != nil {
			res.Failed = append(res.Failed, FeedError{Feed: f.Name, Err: r.Err})
			continue
		}
		for _, item := range r.Items {
			if cfg.Blocked(item.Link) || cfg.Excluded(item.Link) {
				continue
			}
			entries = append(entries, dedup.Entry{
				Source:   f.Name,
				Category: f.Category,
				Trusted:  f.Trust != config.TrustLow,
				Item:     item,
			})
		}
	}

	res.Stories = digest.Filter(dedup.Group(entries), now, window)
	digest.Sort(res.Stories)
	return res
}
