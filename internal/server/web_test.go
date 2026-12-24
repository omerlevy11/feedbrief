package server

import (
	"net/http"
	"strings"
	"testing"
	"testing/fstest"
)

func webFS() fstest.MapFS {
	return fstest.MapFS{
		"index.html":           {Data: []byte("<!doctype html><title>feedbrief</title>")},
		"_expo/static/app.js":  {Data: []byte("console.log('app')")},
		"v1/should-not-shadow": {Data: []byte("static")},
	}
}

func TestWithWebServesTheAppAtRoot(t *testing.T) {
	h := WithWeb(Handler(sampleStore(), token, nil), webFS())

	rec := get(t, h, "/", "")
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "<title>feedbrief</title>") {
		t.Fatalf("GET / = %d %q, want the index page", rec.Code, rec.Body.String())
	}
	rec = get(t, h, "/_expo/static/app.js", "")
	if rec.Code != http.StatusOK || rec.Body.String() != "console.log('app')" {
		t.Fatalf("GET asset = %d %q", rec.Code, rec.Body.String())
	}
	if rec = get(t, h, "/missing.js", ""); rec.Code != http.StatusNotFound {
		t.Fatalf("GET /missing.js = %d, want 404", rec.Code)
	}
}

func TestWithWebKeepsTheAPIBehindTheToken(t *testing.T) {
	h := WithWeb(Handler(sampleStore(), token, nil), webFS())

	if rec := get(t, h, "/v1/digest", ""); rec.Code != http.StatusUnauthorized {
		t.Fatalf("GET /v1/digest without token = %d, want 401", rec.Code)
	}
	if rec := get(t, h, "/v1/should-not-shadow", ""); rec.Code != http.StatusUnauthorized {
		t.Fatalf("a static file under /v1/ was served without the token: %d", rec.Code)
	}
	if rec := get(t, h, "/v1/digest", "Bearer "+token); rec.Code != http.StatusOK {
		t.Fatalf("GET /v1/digest with token = %d, want 200", rec.Code)
	}
	if rec := get(t, h, "/healthz", ""); rec.Code != http.StatusOK {
		t.Fatalf("GET /healthz = %d, want 200", rec.Code)
	}
}
