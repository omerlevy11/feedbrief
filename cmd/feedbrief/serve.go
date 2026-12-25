package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"time"
	_ "time/tzdata" // the container image has no time zone files

	"github.com/omerlevy11/feedbrief/internal/config"
	"github.com/omerlevy11/feedbrief/internal/fetch"
	"github.com/omerlevy11/feedbrief/internal/pipeline"
	"github.com/omerlevy11/feedbrief/internal/server"
	"github.com/omerlevy11/feedbrief/internal/summarize"
	"github.com/omerlevy11/feedbrief/internal/webpush"

	"github.com/anthropics/anthropic-sdk-go/v2/option"
)

const (
	tokenEnv            = "FEEDBRIEF_TOKEN"
	apiKeyEnv           = "ANTHROPIC_API_KEY" //nolint:gosec // G101: an environment variable name, not a credential
	baseURLEnv          = "ANTHROPIC_BASE_URL"
	pushDevicesEnv      = "FEEDBRIEF_PUSH_DEVICES"
	defaultAddr         = "127.0.0.1:8080"
	defaultRefresh      = time.Hour
	defaultMaxSummaries = 200
	briefTTL            = 24 * time.Hour
	shutdownGrace       = 5 * time.Second
	defaultMorning      = "07:00"
	defaultMorningTZ    = "Asia/Jerusalem"
	// pushContact is the contact push services see in each request.
	pushContact = "https://github.com/omerlevy11/feedbrief"
	serveHelp   = `
Serves the digest over a read-only HTTP API. The feeds are fetched at start
and then every -refresh interval; requests read the latest result.

Every /v1 request needs "Authorization: Bearer <token>", where the token is
read from the FEEDBRIEF_TOKEN environment variable (not a flag, so it stays
out of the process list). Endpoints: GET /v1/digest?topics=a,b,
GET /v1/stories/{id}, GET /v1/topics, and GET /healthz without auth.

Summaries (GET /v1/brief?topics=a,b and GET /v1/stories/{id}/detail) are
written by Claude Haiku and need ANTHROPIC_API_KEY; without it they answer
503. After each refresh, Claude also groups the same event reported under
different headlines, so it counts as confirmed by each outlet. Briefs are
written after each refresh when missing or a day old. At most
-max-summaries Claude calls are made per day (UTC).

The morning notification sends the top headlines in each device's topics
at -morning in -morning-tz to devices that turned it on in the app
(endpoints under /v1/push/). Its signing key is derived from the token, so
changing the token means turning notifications on again. Use -morning ""
to turn it off. Devices are kept in memory; to keep them across restarts,
put their setup codes (from the app's Copy setup code button) in the
FEEDBRIEF_PUSH_DEVICES environment variable, separated by spaces.
`
)

type serveOptions struct {
	configPath string
	addr       string
	refresh    time.Duration
	since      time.Duration
	workers    int
	timeout    time.Duration

	maxSummaries int
	webDir       string

	morning                 string // "HH:MM", or empty for off
	morningTZ               string
	morningHour, morningMin int
	morningLoc              *time.Location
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
	var sums *server.Summaries
	if key := e.getenv(apiKeyEnv); key != "" {
		// Only the key and base URL read here are used, not the SDK's own
		// look at the environment.
		clientOpts := []option.RequestOption{option.WithoutEnvironmentDefaults(), option.WithAPIKey(key)}
		if base := e.getenv(baseURLEnv); base != "" {
			clientOpts = append(clientOpts, option.WithBaseURL(base))
		}
		sums = server.NewSummaries(summarize.NewClaude(summarize.DefaultModel, clientOpts...), opts.maxSummaries, briefTTL, e.now)
		sums.Logf = logger.Printf
		logger.Printf("summaries on: %s, at most %d calls a day", summarize.DefaultModel, opts.maxSummaries)
	} else {
		logger.Printf("summaries are off; set %s to turn them on", apiKeyEnv)
	}

	runPipeline := func(ctx context.Context) pipeline.Result {
		res := pipeline.Run(ctx, cfg, e.now(), opts.since, fetch.Options{Workers: opts.workers, Timeout: opts.timeout})
		if sums != nil {
			// Group the same event reported under different headlines.
			res.Stories = sums.Match(ctx, res.Stories)
		}
		return res
	}

	ctx, cancel := context.WithCancel(ctx)
	loopDone := make(chan struct{})
	go func() {
		defer close(loopDone)
		var warm func(context.Context)
		if sums != nil {
			warm = func(ctx context.Context) { sums.Warm(ctx, store) }
		}
		server.RefreshLoop(ctx, store, runPipeline, opts.refresh, e.now, logger.Printf, warm)
	}()
	// Stop the refresh loop and wait for it, so nothing logs after serve
	// returns.
	defer func() {
		cancel()
		<-loopDone
	}()

	handler := server.Handler(store, token, sums)
	if opts.morning != "" {
		keys, err := webpush.KeysFromSecret(token)
		if err != nil {
			warnf(stderr, "%s serve: %v\n", programName, err)
			return exitUsage
		}
		sender := &webpush.Sender{Keys: keys, Client: &http.Client{Timeout: 30 * time.Second}, Subject: pushContact}
		morning := &server.Morning{Pusher: sender, Key: keys.PublicKey(), Logf: logger.Printf}
		if raw := e.getenv(pushDevicesEnv); raw != "" {
			restored, bad := morning.Restore(raw)
			msg := fmt.Sprintf("restored %s from %s", plural(restored, "device"), pushDevicesEnv)
			if bad > 0 {
				msg += fmt.Sprintf("; %s invalid", plural(bad, "setup code was", "setup codes were"))
			}
			logger.Print(msg)
		}
		handler = server.WithPush(handler, token, store, morning)
		pushDone := make(chan struct{})
		go func() {
			defer close(pushDone)
			morning.Loop(ctx, store, opts.morningHour, opts.morningMin, opts.morningLoc, e.now)
		}()
		defer func() { cancel(); <-pushDone }()
		logger.Printf("morning notification at %s %s", opts.morning, opts.morningTZ)
	}
	if opts.webDir != "" {
		handler = server.WithWeb(handler, os.DirFS(opts.webDir))
		logger.Printf("serving the web app from %s", opts.webDir)
	}
	srv := &http.Server{
		ErrorLog:          logger,
		Addr:              opts.addr,
		Handler:           handler,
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
	fs.StringVar(&opts.webDir, "web-dir", "", "serve the app's web build from this directory at /")
	fs.StringVar(&opts.morning, "morning", defaultMorning, "time of the morning notification, HH:MM; empty turns it off")
	fs.StringVar(&opts.morningTZ, "morning-tz", defaultMorningTZ, "time zone of -morning")
	fs.IntVar(&opts.maxSummaries, "max-summaries", defaultMaxSummaries, "most Claude calls per day (UTC); cached answers do not count")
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
	case opts.webDir != "" && !isDir(opts.webDir):
		problem = fmt.Sprintf("-web-dir %q is not a directory", opts.webDir)
	}
	if problem == "" && opts.morning != "" {
		t, err := time.Parse("15:04", opts.morning)
		if err != nil {
			problem = fmt.Sprintf("-morning %q is not a time like 07:00", opts.morning)
		} else {
			opts.morningHour, opts.morningMin = t.Hour(), t.Minute()
		}
	}
	if problem == "" && opts.morning != "" {
		loc, err := time.LoadLocation(opts.morningTZ)
		if err != nil {
			problem = fmt.Sprintf("-morning-tz %q is not a time zone", opts.morningTZ)
		}
		opts.morningLoc = loc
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

func isDir(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.IsDir()
}

// plural is "1 device" or "2 devices"; pass both forms when adding s
// isn't right.
func plural(n int, forms ...string) string {
	one, many := forms[0], forms[0]+"s"
	if len(forms) > 1 {
		many = forms[1]
	}
	if n == 1 {
		return fmt.Sprintf("%d %s", n, one)
	}
	return fmt.Sprintf("%d %s", n, many)
}
