package main

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

func serveEnv(token string) env {
	return serveEnvWith(map[string]string{"FEEDBRIEF_TOKEN": token})
}

func serveEnvWith(vars map[string]string) env {
	e := testEnv
	e.getenv = func(key string) string { return vars[key] }
	return e
}

// startServe runs serve in the background and waits until /healthz answers. stop cancels it and returns the exit code.
func startServe(t *testing.T, args []string, e env) (addr string, stderr func() string, stop func() int) {
	t.Helper()
	addr = freeAddr(t)
	ctx, cancel := context.WithCancel(context.Background())
	var out, errOut bytes.Buffer
	done := make(chan int, 1)
	go func() {
		done <- run(ctx, append(append([]string{"serve"}, args...), "--addr", addr), &out, &errOut, e)
	}()
	var once sync.Once
	var code int
	stop = func() int {
		once.Do(func() {
			cancel()
			select {
			case code = <-done:
			case <-time.After(5 * time.Second):
				t.Fatal("serve did not stop after the context was cancelled")
			}
		})
		return code
	}
	t.Cleanup(func() { stop() })

	client := &http.Client{Timeout: time.Second}
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		r, err := client.Get("http://" + addr + "/healthz")
		if err == nil {
			_ = r.Body.Close()
			return addr, func() string { stop(); return errOut.String() }, stop
		}
		time.Sleep(20 * time.Millisecond)
	}
	stop()
	t.Fatalf("server never came up; stderr:\n%s", errOut.String())
	return "", nil, nil
}

// getReady polls path until the first refresh has finished (no more 503
// "first refresh" answers) and returns the final response.
func getReady(t *testing.T, addr, path, token string) (int, []byte) {
	t.Helper()
	client := &http.Client{Timeout: 5 * time.Second}
	deadline := time.Now().Add(5 * time.Second)
	for {
		req, _ := http.NewRequest(http.MethodGet, "http://"+addr+path, nil)
		req.Header.Set("Authorization", "Bearer "+token)
		r, err := client.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		body, _ := io.ReadAll(r.Body)
		_ = r.Body.Close()
		if !strings.Contains(string(body), "first refresh") || time.Now().After(deadline) {
			return r.StatusCode, body
		}
		time.Sleep(20 * time.Millisecond)
	}
}

func freeAddr(t *testing.T) string {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := l.Addr().String()
	if err := l.Close(); err != nil {
		t.Fatal(err)
	}
	return addr
}

func TestServeRequiresToken(t *testing.T) {
	cfg := standardFeeds(t)
	var out, errOut bytes.Buffer

	code := run(context.Background(), []string{"serve", "--config", cfg}, &out, &errOut, serveEnv(""))

	if code != exitUsage {
		t.Errorf("exit code = %d, want %d", code, exitUsage)
	}
	if !strings.Contains(errOut.String(), "FEEDBRIEF_TOKEN") {
		t.Errorf("stderr = %q, want it to name FEEDBRIEF_TOKEN", errOut.String())
	}
}

func TestServeUsageErrors(t *testing.T) {
	for name, args := range map[string][]string{
		"unknown flag":     {"serve", "--no-such-flag"},
		"positional arg":   {"serve", "extra"},
		"zero refresh":     {"serve", "--refresh", "0s"},
		"negative since":   {"serve", "--since", "-1h"},
		"bad config file":  {"serve", "--config", "/does/not/exist.json"},
		"zero workers":     {"serve", "--workers", "0"},
		"negative timeout": {"serve", "--timeout", "-1s"},
		"zero summaries":   {"serve", "--max-summaries", "0"},
		"bad morning time": {"serve", "--morning", "7am"},
		"bad time zone":    {"serve", "--morning-tz", "Mars/Olympus"},
	} {
		t.Run(name, func(t *testing.T) {
			var out, errOut bytes.Buffer
			if code := run(context.Background(), args, &out, &errOut, serveEnv("t")); code != exitUsage {
				t.Errorf("exit code = %d, want %d; stderr %s", code, exitUsage, errOut.String())
			}
		})
	}
}

func TestServeEndToEnd(t *testing.T) {
	cfg := standardFeeds(t)
	addr := freeAddr(t)
	ctx, cancel := context.WithCancel(context.Background())
	var out, errOut bytes.Buffer
	done := make(chan int, 1)
	go func() {
		done <- run(ctx, []string{"serve", "--config", cfg, "--addr", addr, "--timeout", "200ms"}, &out, &errOut, serveEnv("s3cret"))
	}()

	client := &http.Client{Timeout: time.Second}
	var resp *http.Response
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		req, _ := http.NewRequestWithContext(ctx, http.MethodGet, "http://"+addr+"/v1/digest", nil)
		req.Header.Set("Authorization", "Bearer s3cret")
		r, err := client.Do(req)
		if err == nil && r.StatusCode == http.StatusOK {
			resp = r
			break
		}
		if err == nil {
			_ = r.Body.Close()
		}
		time.Sleep(20 * time.Millisecond)
	}
	if resp == nil {
		cancel()
		<-done
		t.Fatalf("server never answered 200 on /v1/digest; stderr:\n%s", errOut.String())
	}
	var body struct {
		Stories []struct {
			Title string `json:"title"`
		} `json:"stories"`
	}
	err := json.NewDecoder(resp.Body).Decode(&body)
	_ = resp.Body.Close()
	if err != nil {
		t.Fatal(err)
	}
	if len(body.Stories) == 0 || !strings.Contains(body.Stories[0].Title, "earthquake") {
		t.Errorf("stories = %+v, want the fixture digest", body.Stories)
	}

	cancel()
	select {
	case code := <-done:
		if code != exitOK {
			t.Errorf("exit code after shutdown = %d, want 0; stderr:\n%s", code, errOut.String())
		}
	case <-time.After(5 * time.Second):
		t.Fatal("serve did not stop after the context was cancelled")
	}
}

func TestServeSummariesOffWithoutKey(t *testing.T) {
	addr, stderr, _ := startServe(t, []string{"--config", standardFeeds(t), "--timeout", "200ms"}, serveEnv("s3cret"))

	code, body := getReady(t, addr, "/v1/brief", "s3cret")
	if code != http.StatusServiceUnavailable || !strings.Contains(string(body), "summaries are off") {
		t.Errorf("GET /v1/brief = %d %s, want 503 summaries are off", code, body)
	}
	if !strings.Contains(stderr(), "ANTHROPIC_API_KEY") {
		t.Errorf("stderr should say how to turn summaries on:\n%s", stderr())
	}
}

func TestServeSummariesWithClaude(t *testing.T) {
	var mu sync.Mutex
	var models []string
	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer test-key" {
			t.Errorf("authorization = %q", r.Header.Get("Authorization"))
		}
		var req struct {
			Model        string `json:"model"`
			OutputConfig struct {
				Format json.RawMessage `json:"format"`
			} `json:"output_config"`
		}
		_ = json.NewDecoder(r.Body).Decode(&req)
		if len(req.OutputConfig.Format) == 0 { // a summary, not a match request
			mu.Lock()
			models = append(models, req.Model)
			mu.Unlock()
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"id":"msg_1","type":"message","role":"assistant","model":"m",
			"content":[{"type":"text","text":"A quake hit Japan, BBC reports."}],
			"stop_reason":"end_turn","usage":{"input_tokens":1,"output_tokens":1}}`)
	}))
	defer api.Close()

	e := serveEnvWith(map[string]string{
		"FEEDBRIEF_TOKEN":    "s3cret",
		"ANTHROPIC_API_KEY":  "test-key",
		"ANTHROPIC_BASE_URL": api.URL,
	})
	addr, stderr, _ := startServe(t, []string{"--config", standardFeeds(t), "--timeout", "200ms"}, e)

	// Briefs are written after the first refresh, before anyone asks.
	deadline := time.Now().Add(5 * time.Second)
	for {
		mu.Lock()
		n := len(models)
		mu.Unlock()
		if n > 0 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("no brief was written ahead of requests; stderr:\n%s", stderr())
		}
		time.Sleep(20 * time.Millisecond)
	}
	mu.Lock()
	before := len(models)
	mu.Unlock()

	code, body := getReady(t, addr, "/v1/brief", "s3cret")
	if code != http.StatusOK || !strings.Contains(string(body), "A quake hit Japan, BBC reports.") {
		t.Fatalf("GET /v1/brief = %d %s, want 200 with the model's text; stderr:\n%s", code, body, stderr())
	}
	mu.Lock()
	defer mu.Unlock()
	if len(models) != before {
		t.Errorf("GET /v1/brief made %d new Claude calls, want 0 (already written)", len(models)-before)
	}
	if models[0] != "claude-haiku-5-5" {
		t.Errorf("model = %q, want claude-haiku-5-5", models[0])
	}
}

func TestServeMatchesStoriesWithClaude(t *testing.T) {
	// Two uncategorized feeds, so the quake (World Desk) and the markets
	// story (Wire) are a group the server accepts: same topic, two sources.
	cfg := writeConfig(t, fixtureServer(t), feedSpec{"World Desk", "/world.xml", ""}, feedSpec{"Wire", "/wire.xml", ""})
	digestLen := func(addr string) int {
		code, body := getReady(t, addr, "/v1/digest", "s3cret")
		var d struct {
			Stories []json.RawMessage `json:"stories"`
		}
		if code != http.StatusOK || json.Unmarshal(body, &d) != nil {
			t.Fatalf("GET /v1/digest = %d %s", code, body)
		}
		return len(d.Stories)
	}

	plainAddr, _, stopPlain := startServe(t, []string{"--config", cfg, "--timeout", "200ms"}, serveEnv("s3cret"))
	unmatched := digestLen(plainAddr)
	stopPlain()
	if unmatched < 2 {
		t.Fatalf("fixture digest has %d stories, need at least 2", unmatched)
	}

	var mu sync.Mutex
	matchCalls := 0
	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			OutputConfig struct {
				Format json.RawMessage `json:"format"`
			} `json:"output_config"`
			Messages []struct {
				Content []struct {
					Text string `json:"text"`
				} `json:"content"`
			} `json:"messages"`
		}
		_ = json.NewDecoder(r.Body).Decode(&req)
		text := "A summary."
		if len(req.OutputConfig.Format) > 0 {
			mu.Lock()
			matchCalls++
			mu.Unlock()
			// Group the stories whose titles mention the quake and the
			// markets, by their numbers in the prompt.
			var quake, markets int
			for _, block := range strings.Split(req.Messages[0].Content[0].Text, "<story n=\"")[1:] {
				var n int
				_, _ = fmt.Sscanf(block, "%d", &n)
				switch {
				case strings.Contains(block, "earthquake"):
					quake = n
				case strings.Contains(block, "Markets"):
					markets = n
				}
			}
			text = fmt.Sprintf(`{"groups":[[%d,%d]]}`, quake, markets)
		}
		reply, _ := json.Marshal(map[string]any{
			"id": "msg_1", "type": "message", "role": "assistant", "model": "m",
			"content":     []map[string]any{{"type": "text", "text": text}},
			"stop_reason": "end_turn", "usage": map[string]any{"input_tokens": 1, "output_tokens": 1},
		})
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write(reply)
	}))
	defer api.Close()

	e := serveEnvWith(map[string]string{"FEEDBRIEF_TOKEN": "s3cret", "ANTHROPIC_API_KEY": "test-key", "ANTHROPIC_BASE_URL": api.URL})
	addr, stderr, _ := startServe(t, []string{"--config", cfg, "--timeout", "200ms"}, e)
	if got := digestLen(addr); got != unmatched-1 {
		t.Errorf("digest has %d stories with matching, want %d (quake and markets merged); stderr:\n%s", got, unmatched-1, stderr())
	}
	mu.Lock()
	defer mu.Unlock()
	if matchCalls == 0 {
		t.Error("no match request reached the API")
	}
}

func TestServeWebDir(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "index.html"), []byte("<title>feedbrief app</title>"), 0o600); err != nil {
		t.Fatal(err)
	}
	addr, _, _ := startServe(t, []string{"--config", standardFeeds(t), "--timeout", "200ms", "--web-dir", dir}, serveEnv("s3cret"))

	r, err := http.Get("http://" + addr + "/")
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(r.Body)
	_ = r.Body.Close()
	if r.StatusCode != http.StatusOK || !strings.Contains(string(body), "feedbrief app") {
		t.Errorf("GET / = %d %q, want the web app", r.StatusCode, body)
	}
	if code, _ := getReady(t, addr, "/v1/topics", "s3cret"); code != http.StatusOK {
		t.Errorf("GET /v1/topics with token = %d, want 200", code)
	}
}

func TestServeWithoutWebDirHasNoPageAtRoot(t *testing.T) {
	addr, _, _ := startServe(t, []string{"--config", standardFeeds(t), "--timeout", "200ms"}, serveEnv("s3cret"))

	r, err := http.Get("http://" + addr + "/")
	if err != nil {
		t.Fatal(err)
	}
	_ = r.Body.Close()
	if r.StatusCode != http.StatusNotFound {
		t.Errorf("GET / without --web-dir = %d, want 404", r.StatusCode)
	}
}

func TestServeWebDirMustExist(t *testing.T) {
	var errOut bytes.Buffer
	code := run(context.Background(), []string{"serve", "--config", standardFeeds(t), "--web-dir", filepath.Join(t.TempDir(), "nope")}, io.Discard, &errOut, serveEnv("s3cret"))
	if code != exitUsage || !strings.Contains(errOut.String(), "web-dir") {
		t.Errorf("code = %d, stderr = %q; want a usage error naming -web-dir", code, errOut.String())
	}
}

func TestServeMorningPush(t *testing.T) {
	addr, stderr, _ := startServe(t, []string{"--config", standardFeeds(t), "--timeout", "200ms"}, serveEnv("s3cret"))
	code, body := getReady(t, addr, "/v1/push/key", "s3cret")
	var got struct{ Key string }
	if err := json.Unmarshal(body, &got); code != http.StatusOK || err != nil || len(got.Key) != 87 {
		t.Fatalf("GET /v1/push/key = %d %s, want a base64url P-256 key", code, body)
	}
	if log := stderr(); !strings.Contains(log, "morning notification at 07:00 Asia/Jerusalem") {
		t.Errorf("log does not say when the morning notification goes out:\n%s", log)
	}
}

func TestServeMorningOff(t *testing.T) {
	addr, _, _ := startServe(t, []string{"--config", standardFeeds(t), "--timeout", "200ms", "--morning", ""}, serveEnv("s3cret"))
	if code, _ := getReady(t, addr, "/v1/push/key", "s3cret"); code != http.StatusNotFound {
		t.Errorf("GET /v1/push/key with --morning \"\" = %d, want 404", code)
	}
}

func TestServeRestoresSavedDevices(t *testing.T) {
	code := base64.RawURLEncoding.EncodeToString([]byte(`{"endpoint":"https://web.push.apple.com/saved","keys":{"p256dh":"BNNhRUpo61FxhAXNHGvGIEIZYjykJzX44j8efEEdffnmz6GCMEBNVCeP9FXJMnjKVfuv2plC21LoMdlHEWAWYUE","auth":"CEcZNfxVYLUmYmHzRZRiJg"},"topics":[],"app_url":"https://f.example/"}`))
	e := serveEnvWith(map[string]string{"FEEDBRIEF_TOKEN": "s3cret", "FEEDBRIEF_PUSH_DEVICES": code + " broken"})
	addr, stderr, _ := startServe(t, []string{"--config", standardFeeds(t), "--timeout", "200ms"}, e)
	getReady(t, addr, "/v1/topics", "s3cret")
	log := stderr()
	if !strings.Contains(log, "restored 1 device from FEEDBRIEF_PUSH_DEVICES; 1 setup code was invalid") {
		t.Errorf("log does not report the restored devices:\n%s", log)
	}
	if strings.Contains(log, code) || strings.Contains(log, "web.push.apple.com") {
		t.Errorf("the log shows the private setup code:\n%s", log)
	}
}
