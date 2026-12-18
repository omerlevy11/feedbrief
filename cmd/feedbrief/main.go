// Command feedbrief reads RSS and Atom feeds and prints a short daily digest.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"time"

	"github.com/omerlevy11/feedbrief/internal/config"
	"github.com/omerlevy11/feedbrief/internal/dedup"
	"github.com/omerlevy11/feedbrief/internal/digest"
	"github.com/omerlevy11/feedbrief/internal/fetch"
)

// Exit codes. Per-feed failures are reported on stderr and do not change the
// exit code unless every feed fails.
const (
	exitOK        = 0
	exitAllFailed = 1
	exitUsage     = 2
)

const (
	programName   = "feedbrief"
	defaultWindow = 24 * time.Hour
	usageHelp     = `
Reads the feeds listed in the config file, groups duplicate stories, and
prints the stories from the time window: those confirmed by the most
independent outlets first, then newest first. Feeds that fail are reported
on stderr; the run fails only if every feed fails.
`
)

// env holds what run takes from the outside world, so tests can fix it.
type env struct {
	now      func() time.Time
	location *time.Location
}

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	code := run(ctx, os.Args[1:], os.Stdout, os.Stderr, env{now: time.Now, location: time.Local})
	stop()
	os.Exit(code)
}

type options struct {
	configPath string
	since      time.Duration
	json       bool
	workers    int
	timeout    time.Duration
}

// run executes the CLI and returns the process exit code.
func run(ctx context.Context, args []string, stdout, stderr io.Writer, e env) int {
	opts, err := parseFlags(args, stderr)
	if errors.Is(err, flag.ErrHelp) {
		return exitOK
	}
	if err != nil {
		return exitUsage
	}

	cfg, err := config.Load(opts.configPath)
	if err != nil {
		warnf(stderr, "%s: %v\n", programName, err)
		return exitUsage
	}

	urls := make([]string, len(cfg.Feeds))
	for i, f := range cfg.Feeds {
		urls[i] = f.URL
	}
	results := fetch.Fetch(ctx, urls, fetch.Options{Workers: opts.workers, Timeout: opts.timeout})

	var entries []dedup.Entry
	failed := 0
	for i, r := range results {
		f := cfg.Feeds[i]
		if r.Err != nil {
			failed++
			warnf(stderr, "%s: feed %q: %v\n", programName, f.Name, r.Err)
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
	if failed == len(results) {
		warnf(stderr, "%s: all feeds failed\n", programName)
		return exitAllFailed
	}

	stories := digest.Filter(dedup.Group(entries), e.now(), opts.since)
	digest.Sort(stories)

	if opts.json {
		err = digest.WriteJSON(stdout, stories)
	} else {
		err = digest.WriteText(stdout, stories, e.location)
	}
	if err != nil {
		warnf(stderr, "%s: write output: %v\n", programName, err)
		return exitAllFailed
	}
	return exitOK
}

func parseFlags(args []string, stderr io.Writer) (options, error) {
	var opts options
	fs := flag.NewFlagSet(programName, flag.ContinueOnError)
	fs.SetOutput(stderr)
	fs.StringVar(&opts.configPath, "config", "", "path to the config file (default <user config dir>/feedbrief/config.json)")
	fs.DurationVar(&opts.since, "since", defaultWindow, "show stories published within this duration, e.g. 12h or 72h")
	fs.BoolVar(&opts.json, "json", false, "print JSON Lines instead of text")
	fs.IntVar(&opts.workers, "workers", fetch.DefaultWorkers, "maximum feeds fetched at once")
	fs.DurationVar(&opts.timeout, "timeout", fetch.DefaultTimeout, "timeout for each feed")
	fs.Usage = func() {
		warnf(fs.Output(), "Usage of %s:\n  %s [flags]\n%s\nFlags:\n", programName, programName, usageHelp)
		fs.PrintDefaults()
	}

	if err := fs.Parse(args); err != nil {
		return opts, err
	}

	var problem string
	switch {
	case fs.NArg() > 0:
		problem = fmt.Sprintf("unexpected argument %q", fs.Arg(0))
	case opts.since <= 0:
		problem = "-since must be positive"
	case opts.workers < 1:
		problem = "-workers must be at least 1"
	case opts.timeout <= 0:
		problem = "-timeout must be positive"
	}
	if problem != "" {
		warnf(stderr, "%s: %s\n", programName, problem)
		fs.Usage()
		return opts, errors.New(problem)
	}

	if opts.configPath == "" {
		path, err := config.DefaultPath()
		if err != nil {
			warnf(stderr, "%s: %v\n", programName, err)
			return opts, err
		}
		opts.configPath = path
	}
	return opts, nil
}

// warnf writes a message for the user to stderr. A failed write to stderr has
// nowhere better to be reported, so its error is ignored.
func warnf(w io.Writer, format string, args ...any) {
	_, _ = fmt.Fprintf(w, format, args...)
}
