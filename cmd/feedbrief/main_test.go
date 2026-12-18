package main

import (
	"bytes"
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

var update = flag.Bool("update", false, "rewrite golden files")

var testEnv = env{
	now:      func() time.Time { return time.Date(2026, 12, 18, 9, 0, 0, 0, time.UTC) },
	location: time.UTC,
}

// fixtureServer serves files from testdata at /<name>, plus /slow, which
// never answers before the client gives up.
func fixtureServer(t *testing.T) *httptest.Server {
	t.Helper()
	mux := http.NewServeMux()
	mux.Handle("/", http.FileServer(http.Dir("testdata")))
	mux.HandleFunc("/slow", func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-r.Context().Done():
		case <-time.After(5 * time.Second):
		}
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return srv
}

type feedSpec struct{ name, path, category string }

func writeConfig(t *testing.T, srv *httptest.Server, feeds ...feedSpec) string {
	t.Helper()
	var parts []string
	for _, f := range feeds {
		entry := fmt.Sprintf(`{"name": %q, "url": %q`, f.name, srv.URL+f.path)
		if f.category != "" {
			entry += fmt.Sprintf(`, "category": %q`, f.category)
		}
		parts = append(parts, entry+"}")
	}
	path := filepath.Join(t.TempDir(), "config.json")
	content := `{"feeds": [` + strings.Join(parts, ", ") + `]}`
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func runCLI(t *testing.T, args ...string) (code int, stdout, stderr string) {
	t.Helper()
	var out, errOut bytes.Buffer
	code = run(context.Background(), args, &out, &errOut, testEnv)
	return code, out.String(), errOut.String()
}

func golden(t *testing.T, name, got string) {
	t.Helper()
	path := filepath.Join("testdata", name)
	if *update {
		if err := os.WriteFile(path, []byte(got), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	want, err := os.ReadFile(path) // #nosec G304 -- golden file names are constants in this file.
	if err != nil {
		t.Fatalf("read golden file (run with -update to create it): %v", err)
	}
	if got != string(want) {
		t.Errorf("output does not match %s\n--- got ---\n%s\n--- want ---\n%s", path, got, want)
	}
}

func standardFeeds(t *testing.T) string {
	srv := fixtureServer(t)
	return writeConfig(t, srv,
		feedSpec{"World Desk", "/world.xml", "world"},
		feedSpec{"Wire", "/wire.xml", ""},
		feedSpec{"Broken", "/broken.xml", ""},
		feedSpec{"Slow", "/slow", ""},
	)
}

func TestRunTextDigest(t *testing.T) {
	cfg := standardFeeds(t)

	code, stdout, stderr := runCLI(t, "--config", cfg, "--timeout", "200ms")

	if code != 0 {
		t.Fatalf("exit code = %d, want 0; stderr:\n%s", code, stderr)
	}
	golden(t, "digest.golden.txt", stdout)
	for _, want := range []string{`feed "Broken"`, `feed "Slow"`} {
		if !strings.Contains(stderr, want) {
			t.Errorf("stderr should report %s; got:\n%s", want, stderr)
		}
	}
}

func TestRunJSONDigest(t *testing.T) {
	cfg := standardFeeds(t)

	code, stdout, stderr := runCLI(t, "--config", cfg, "--timeout", "200ms", "--json")

	if code != 0 {
		t.Fatalf("exit code = %d, want 0; stderr:\n%s", code, stderr)
	}
	golden(t, "digest.golden.jsonl", stdout)
	for i, line := range strings.Split(strings.TrimSpace(stdout), "\n") {
		if !json.Valid([]byte(line)) {
			t.Errorf("line %d is not valid JSON: %s", i, line)
		}
	}
}

func TestRunIDsAreStableAcrossRuns(t *testing.T) {
	cfg := standardFeeds(t)

	_, first, _ := runCLI(t, "--config", cfg, "--timeout", "200ms", "--json")
	_, second, _ := runCLI(t, "--config", cfg, "--timeout", "200ms", "--json")

	if first != second {
		t.Errorf("output differs between runs:\n%s\n---\n%s", first, second)
	}
}

func TestRunSinceWidensWindow(t *testing.T) {
	srv := fixtureServer(t)
	cfg := writeConfig(t, srv, feedSpec{"World Desk", "/world.xml", ""})

	_, narrow, _ := runCLI(t, "--config", cfg)
	_, wide, _ := runCLI(t, "--config", cfg, "--since", "168h")

	if strings.Contains(narrow, "summit") {
		t.Error("default 24h window should exclude the week-old story")
	}
	if !strings.Contains(wide, "summit") {
		t.Error("--since 168h should include the week-old story")
	}
}

func TestRunAllFeedsFailed(t *testing.T) {
	srv := fixtureServer(t)
	cfg := writeConfig(t, srv,
		feedSpec{"Broken", "/broken.xml", ""},
		feedSpec{"Missing", "/missing.xml", ""},
	)

	code, stdout, stderr := runCLI(t, "--config", cfg)

	if code != 1 {
		t.Errorf("exit code = %d, want 1", code)
	}
	if stdout != "" {
		t.Errorf("stdout = %q, want empty", stdout)
	}
	if !strings.Contains(stderr, "all feeds failed") {
		t.Errorf("stderr = %q, want it to say all feeds failed", stderr)
	}
}

func TestRunConfigErrors(t *testing.T) {
	bad := filepath.Join(t.TempDir(), "bad.json")
	if err := os.WriteFile(bad, []byte(`{"feeds": []}`), 0o600); err != nil {
		t.Fatal(err)
	}
	missing := filepath.Join(t.TempDir(), "missing.json")

	for name, path := range map[string]string{"invalid": bad, "missing": missing} {
		t.Run(name, func(t *testing.T) {
			code, stdout, stderr := runCLI(t, "--config", path)
			if code != 2 {
				t.Errorf("exit code = %d, want 2", code)
			}
			if stdout != "" {
				t.Errorf("stdout = %q, want empty", stdout)
			}
			if !strings.Contains(stderr, path) {
				t.Errorf("stderr = %q, want it to name %s", stderr, path)
			}
		})
	}
}

func TestRunUsageErrors(t *testing.T) {
	tests := map[string][]string{
		"unknown flag":     {"--no-such-flag"},
		"positional arg":   {"extra"},
		"zero workers":     {"--workers", "0"},
		"negative timeout": {"--timeout", "-1s"},
		"zero since":       {"--since", "0s"},
		"bad duration":     {"--since", "1d"},
	}
	for name, args := range tests {
		t.Run(name, func(t *testing.T) {
			code, stdout, _ := runCLI(t, args...)
			if code != 2 {
				t.Errorf("exit code = %d, want 2", code)
			}
			if stdout != "" {
				t.Errorf("stdout = %q, want empty", stdout)
			}
		})
	}
}

func TestRunHelp(t *testing.T) {
	code, stdout, stderr := runCLI(t, "-h")

	if code != 0 {
		t.Fatalf("exit code = %d, want 0", code)
	}
	if stdout != "" {
		t.Errorf("stdout = %q, want empty", stdout)
	}
	for _, flagName := range []string{"-config", "-since", "-json", "-workers", "-timeout"} {
		if !strings.Contains(stderr, flagName) {
			t.Errorf("usage should mention %s; got:\n%s", flagName, stderr)
		}
	}
}

func TestRunDropsStoriesFromBlockedDomains(t *testing.T) {
	srv := fixtureServer(t)
	path := filepath.Join(t.TempDir(), "config.json")
	content := fmt.Sprintf(`{"feeds": [{"name": "Aggregator", "url": %q}], "blocked_domains": ["blocked.example"]}`, srv.URL+"/aggregator.xml")
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}

	code, stdout, stderr := runCLI(t, "--config", path)

	if code != 0 {
		t.Fatalf("exit code = %d, want 0; stderr:\n%s", code, stderr)
	}
	if !strings.Contains(stdout, "Port strike") {
		t.Errorf("stdout should keep the allowed story; got:\n%s", stdout)
	}
	if strings.Contains(stdout, "blocked outlet") {
		t.Errorf("stdout should drop the story from a blocked domain; got:\n%s", stdout)
	}
}

func TestRunDropsExcludedPathSegments(t *testing.T) {
	srv := fixtureServer(t)
	path := filepath.Join(t.TempDir(), "config.json")
	content := fmt.Sprintf(`{"feeds": [{"name": "Paper", "url": %q}], "exclude_path_segments": ["commentisfree"]}`, srv.URL+"/opinion.xml")
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}

	code, stdout, stderr := runCLI(t, "--config", path)

	if code != 0 {
		t.Fatalf("exit code = %d, want 0; stderr:\n%s", code, stderr)
	}
	if !strings.Contains(stdout, "Floods close") {
		t.Errorf("stdout should keep the news story; got:\n%s", stdout)
	}
	if strings.Contains(stdout, "a column") {
		t.Errorf("stdout should drop the opinion piece; got:\n%s", stdout)
	}
}

func TestRunLowTrustFeedsDoNotConfirm(t *testing.T) {
	srv := fixtureServer(t)
	path := filepath.Join(t.TempDir(), "config.json")
	content := fmt.Sprintf(`{"feeds": [
		{"name": "World Desk", "url": %q},
		{"name": "Wire", "url": %q, "trust": "low"}
	]}`, srv.URL+"/world.xml", srv.URL+"/wire.xml")
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}

	code, stdout, stderr := runCLI(t, "--config", path, "--json")

	if code != 0 {
		t.Fatalf("exit code = %d, want 0; stderr:\n%s", code, stderr)
	}
	first := strings.SplitN(stdout, "\n", 2)[0]
	if !strings.Contains(first, "japan-quake") || !strings.Contains(first, `"confirmed_by":1`) {
		t.Errorf("quake story reported by one trusted and one low-trust feed should have confirmed_by 1; got:\n%s", first)
	}
}
