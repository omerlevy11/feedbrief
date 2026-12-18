// Command feedbrief reads RSS and Atom feeds and prints a short daily digest.
package main

import (
	"errors"
	"flag"
	"io"
	"os"
)

// Exit codes. Per-feed failures are reported on stderr and do not change the
// exit code unless every feed fails.
const (
	exitOK    = 0
	exitUsage = 2
)

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

// run parses args and executes the CLI. It returns the process exit code so
// that tests can drive the CLI without calling os.Exit.
func run(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("feedbrief", flag.ContinueOnError)
	fs.SetOutput(stderr)

	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return exitOK
		}
		return exitUsage
	}

	_ = stdout // Digest output is wired in a later change.
	return exitOK
}
