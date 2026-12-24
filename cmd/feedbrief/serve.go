package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"log"
	"net/http"
	"time"

	"github.com/omerlevy11/feedbrief/internal/config"
	"github.com/omerlevy11/feedbrief/internal/fetch"
	"github.com/omerlevy11/feedbrief/internal/pipeline"
	"github.com/omerlevy11/feedbrief/internal/server"
	"github.com/omerlevy11/feedbrief/internal/summarize"

	"github.com/anthropics/anthropic-sdk-go/v2/option"
)

const (
	tokenEnv            = "FEEDBRIEF_TOKEN"
	apiKeyEnv           = "ANTHROPIC_API_KEY" //nolint:gosec // G101: an environment variable name, not a credential
	baseURLEnv          = "ANTHROPIC_BASE_URL"
	defaultAddr         = "127.0.0.1:8080"
	defaultRefresh      = time.Hour
	defaultMaxSummaries = 200
	defaultBriefEvery   = 24 * time.Hour
	shutdownGrace       = 5 * time.Second
	serveHelp           = `
Serves the digest over a read-only HTTP API. The feeds are fetched at start
and then every -refresh interval; requests read the latest result.

Every /v1 request needs "Authorization: Bearer <token>", where the token is
read from the FEEDBRIEF_TOKEN environment variable (not a flag, so it stays
out of the process list). Endpoints: GET /v1/digest?topics=a,b,
GET /v1/stories/{id}, GET /v1/topics, and GET /healthz without auth.

Summaries (GET /v1/brief?topics=a,b and GET /v1/stories/{id}/detail) are
written by Claude and need ANTHROPIC_API_KEY; without it they answer 503.
At most -max-summaries Claude calls are made per day (UTC).
`
)

type serveOptions struct {
	configPath string
	addr       string
	refresh    time.Duration
	since      time.Duration
	workers    int
	timeout    time.Duration

	model        string
	maxSummaries int
	briefEvery   time.Duration
}

// serve runs the HTTP API until ctx is cancelled and returns the exit code.
func serve(ctx context.Context, args []string, stderr io.Writer, e env) int {
	opts, err := parseServeFlags(args, stderr)
	if errors.Is(err, flag.ErrHelp) {
		return exitOK
	}
	if err != nil {
		return exitUsage
	}

	token := e.getenv(tokenEnv)
	if token == "" {
		warnf(stderr, "%s serve: set %s to the token clients must send\n", programName, tokenEnv)
		return exitUsage
	}
	cfg, err := config.Load(opts.configPath)
	if err != nil {
		warnf(stderr, "%s serve: %v\n", programName, err)
		return exitUsage
	}

	logger := log.New(stderr, programName+" serve: ", log.LstdFlags)

	store := &server.Store{}
	runPipeline := func(ctx context.Context) pipeline.Result {
		return pipeline.Run(ctx, cfg, e.now(), opts.since, fetch.Options{Workers: opts.workers, Timeout: opts.timeout})
	}
	ctx, cancel := context.WithCancel(ctx)
	loopDone := make(chan struct{})
	go func() {
		defer close(loopDone)
		server.RefreshLoop(ctx, store, runPipeline, opts.refresh, e.now, logger.Printf)
	}()
	// Stop the refresh loop and wait for it, so nothing logs after serve
	// returns.
	defer func() {
		cancel()
		<-loopDone
	}()

	var sums *server.Summaries
	if key := e.getenv(apiKeyEnv); key != "" {
		clientOpts := []option.RequestOption{option.WithAPIKey(key)}
		if base := e.getenv(baseURLEnv); base != "" {
			clientOpts = append(clientOpts, option.WithBaseURL(base))
		}
		sums = server.NewSummaries(summarize.NewClaude(opts.model, clientOpts...), opts.maxSummaries, opts.briefEvery, e.now)
		sums.Logf = logger.Printf
		logger.Printf("summaries on: %s, at most %d calls a day", opts.model, opts.maxSummaries)
	} else {
		logger.Printf("summaries are off; set %s to turn them on", apiKeyEnv)
	}

	srv := &http.Server{
		ErrorLog:          logger,
		Addr:              opts.addr,
		Handler:           server.Handler(store, token, sums),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       10 * time.Second,
		WriteTimeout:      2 * time.Minute, // a brief can take several Claude calls
		IdleTimeout:       2 * time.Minute,
	}
	errc := make(chan error, 1)
	go func() { errc <- srv.ListenAndServe() }()
	logger.Printf("listening on %s", opts.addr)

	select {
	case err := <-errc:
		logger.Printf("%v", err)
		return exitAllFailed
	case <-ctx.Done():
	}
	shutdownCtx, stop := context.WithTimeout(context.Background(), shutdownGrace)
	defer stop()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		logger.Printf("shutdown: %v", err)
		return exitAllFailed
	}
	return exitOK
}

func parseServeFlags(args []string, stderr io.Writer) (serveOptions, error) {
	var opts serveOptions
	fs := flag.NewFlagSet(programName+" serve", flag.ContinueOnError)
	fs.SetOutput(stderr)
	fs.StringVar(&opts.configPath, "config", "", "path to the config file (default <user config dir>/feedbrief/config.json)")
	fs.StringVar(&opts.addr, "addr", defaultAddr, "address to listen on; use :8080 to accept connections from other machines")
	fs.DurationVar(&opts.refresh, "refresh", defaultRefresh, "how often to fetch the feeds again")
	fs.DurationVar(&opts.since, "since", defaultWindow, "serve stories published within this duration")
	fs.IntVar(&opts.workers, "workers", fetch.DefaultWorkers, "maximum feeds fetched at once")
	fs.DurationVar(&opts.timeout, "timeout", fetch.DefaultTimeout, "timeout for each feed")
	fs.StringVar(&opts.model, "model", summarize.DefaultModel, "Claude model that writes the summaries")
	fs.IntVar(&opts.maxSummaries, "max-summaries", defaultMaxSummaries, "most Claude calls per day (UTC); cached answers do not count")
	fs.DurationVar(&opts.briefEvery, "brief-every", defaultBriefEvery, "how long a topic brief is kept before it is written again")
	fs.Usage = func() {
		warnf(fs.Output(), "Usage of %s serve:\n  %s serve [flags]\n%s\nFlags:\n", programName, programName, serveHelp)
		fs.PrintDefaults()
	}
	if err := fs.Parse(args); err != nil {
		return opts, err
	}

	var problem string
	switch {
	case fs.NArg() > 0:
		problem = fmt.Sprintf("unexpected argument %q", fs.Arg(0))
	case opts.refresh <= 0:
		problem = "-refresh must be positive"
	case opts.since <= 0:
		problem = "-since must be positive"
	case opts.workers < 1:
		problem = "-workers must be at least 1"
	case opts.timeout <= 0:
		problem = "-timeout must be positive"
	case opts.maxSummaries < 1:
		problem = "-max-summaries must be at least 1"
	case opts.briefEvery <= 0:
		problem = "-brief-every must be positive"
	case opts.model == "":
		problem = "-model must not be empty"
	}
	if problem != "" {
		warnf(stderr, "%s serve: %s\n", programName, problem)
		fs.Usage()
		return opts, errors.New(problem)
	}
	if opts.configPath == "" {
		path, err := config.DefaultPath()
		if err != nil {
			warnf(stderr, "%s serve: %v\n", programName, err)
			return opts, err
		}
		opts.configPath = path
	}
	return opts, nil
}
