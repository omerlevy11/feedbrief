package main

import (
	"bytes"
	"context"
	"encoding/json"
	"net"
	"net/http"
	"strings"
	"testing"
	"time"
)

func serveEnv(token string) env {
	e := testEnv
	e.getenv = func(key string) string {
		if key == "FEEDBRIEF_TOKEN" {
			return token
		}
		return ""
	}
	return e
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
