package server

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/omerlevy11/feedbrief/internal/webpush"
)

// fakePusher records what would have gone to the push service.
type fakePusher struct {
	mu   sync.Mutex
	sent map[string][]byte // endpoint -> payload
	gone map[string]bool   // endpoints that answer "gone"
}

func (f *fakePusher) Send(_ context.Context, sub webpush.Subscription, payload []byte, _ time.Duration) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.gone[sub.Endpoint] {
		return webpush.ErrGone
	}
	if f.sent == nil {
		f.sent = map[string][]byte{}
	}
	f.sent[sub.Endpoint] = payload
	return nil
}

// phoneKeys are a valid P-256 point and auth secret, so subscriptions pass
// validation.
const (
	phoneP256dh = "BNNhRUpo61FxhAXNHGvGIEIZYjykJzX44j8efEEdffnmz6GCMEBNVCeP9FXJMnjKVfuv2plC21LoMdlHEWAWYUE"
	phoneAuth   = "CEcZNfxVYLUmYmHzRZRiJg"
)

func subscribeBody(endpoint string, topics ...string) string {
	b, _ := json.Marshal(map[string]any{
		"endpoint": endpoint,
		"keys":     map[string]string{"p256dh": phoneP256dh, "auth": phoneAuth},
		"topics":   topics,
		"app_url":  "https://feedbrief.example/",
	})
	return string(b)
}

func send(t *testing.T, h http.Handler, method, path, body string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	req.Header.Set("Authorization", "Bearer "+token)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func pushHandler(m *Morning) http.Handler {
	st := sampleStore()
	return WithPush(Handler(st, token, nil), token, st, m)
}

func TestPushKeyNeedsTheToken(t *testing.T) {
	h := pushHandler(&Morning{Pusher: &fakePusher{}, Key: "server-key"})
	if rec := get(t, h, "/v1/push/key", ""); rec.Code != http.StatusUnauthorized {
		t.Fatalf("without token = %d, want 401", rec.Code)
	}
	rec := get(t, h, "/v1/push/key", "Bearer "+token)
	var got struct{ Key string }
	decode(t, rec, &got)
	if got.Key != "server-key" {
		t.Errorf("key = %q", got.Key)
	}
	// The rest of the API still works behind the wrapper.
	if rec := get(t, h, "/v1/digest", "Bearer "+token); rec.Code != http.StatusOK {
		t.Errorf("GET /v1/digest = %d", rec.Code)
	}
}

func TestSubscribeValidatesAndReplaces(t *testing.T) {
	m := &Morning{Pusher: &fakePusher{}, Key: "k"}
	h := pushHandler(m)

	if rec := send(t, h, http.MethodPut, "/v1/push/subscription", subscribeBody("https://evil.example/collect")); rec.Code != http.StatusBadRequest {
		t.Errorf("unknown push host = %d, want 400", rec.Code)
	}
	if rec := send(t, h, http.MethodPut, "/v1/push/subscription", "not json"); rec.Code != http.StatusBadRequest {
		t.Errorf("bad JSON = %d, want 400", rec.Code)
	}
	bad, _ := json.Marshal(map[string]any{"endpoint": "https://web.push.apple.com/a", "keys": map[string]string{"p256dh": phoneP256dh, "auth": phoneAuth}, "app_url": "javascript:alert(1)"})
	if rec := send(t, h, http.MethodPut, "/v1/push/subscription", string(bad)); rec.Code != http.StatusBadRequest {
		t.Errorf("bad app_url = %d, want 400", rec.Code)
	}
	for range 2 { // the app sends it again on every open
		if rec := send(t, h, http.MethodPut, "/v1/push/subscription", subscribeBody("https://web.push.apple.com/a", "tech")); rec.Code != http.StatusNoContent {
			t.Fatalf("subscribe = %d %s", rec.Code, rec.Body.String())
		}
	}
	if n := m.Count(); n != 1 {
		t.Errorf("%d subscriptions, want 1", n)
	}
	if rec := send(t, h, http.MethodDelete, "/v1/push/subscription", `{"endpoint":"https://web.push.apple.com/a"}`); rec.Code != http.StatusNoContent {
		t.Fatalf("unsubscribe = %d", rec.Code)
	}
	if n := m.Count(); n != 0 {
		t.Errorf("%d subscriptions after unsubscribe, want 0", n)
	}
}

func TestSubscribeHasALimit(t *testing.T) {
	m := &Morning{Pusher: &fakePusher{}, Key: "k"}
	h := pushHandler(m)
	for i := range maxSubscriptions {
		if rec := send(t, h, http.MethodPut, "/v1/push/subscription", subscribeBody("https://web.push.apple.com/"+string(rune('a'+i)))); rec.Code != http.StatusNoContent {
			t.Fatalf("subscription %d = %d", i, rec.Code)
		}
	}
	if rec := send(t, h, http.MethodPut, "/v1/push/subscription", subscribeBody("https://web.push.apple.com/one-too-many")); rec.Code != http.StatusConflict {
		t.Errorf("past the limit = %d, want 409", rec.Code)
	}
}

type notification struct {
	WebPush      int `json:"web_push"`
	Notification struct {
		Title    string `json:"title"`
		Body     string `json:"body"`
		Navigate string `json:"navigate"`
	} `json:"notification"`
}

func TestSendMorningUsesEachPhonesTopics(t *testing.T) {
	f := &fakePusher{}
	m := &Morning{Pusher: f, Key: "k"}
	h := pushHandler(m)
	send(t, h, http.MethodPut, "/v1/push/subscription", subscribeBody("https://web.push.apple.com/tech", "tech"))
	send(t, h, http.MethodPut, "/v1/push/subscription", subscribeBody("https://web.push.apple.com/all"))

	if n := m.Send(context.Background(), sampleStore()); n != 2 {
		t.Fatalf("sent %d, want 2", n)
	}
	var tech, all notification
	if err := json.Unmarshal(f.sent["https://web.push.apple.com/tech"], &tech); err != nil {
		t.Fatal(err)
	}
	_ = json.Unmarshal(f.sent["https://web.push.apple.com/all"], &all)
	if tech.WebPush != 8030 || tech.Notification.Title == "" || tech.Notification.Navigate != "https://feedbrief.example/" {
		t.Errorf("notification = %+v", tech)
	}
	if !strings.Contains(tech.Notification.Body, "New chip factory opens") || strings.Contains(tech.Notification.Body, "Quake") {
		t.Errorf("tech phone got %q", tech.Notification.Body)
	}
	if !strings.Contains(all.Notification.Body, "Quake strikes Japan") || !strings.Contains(all.Notification.Body, "New chip factory opens") {
		t.Errorf("all-topics phone got %q", all.Notification.Body)
	}
}

func TestSendMorningDropsGoneSubscriptions(t *testing.T) {
	f := &fakePusher{gone: map[string]bool{"https://web.push.apple.com/old": true}}
	m := &Morning{Pusher: f, Key: "k"}
	h := pushHandler(m)
	send(t, h, http.MethodPut, "/v1/push/subscription", subscribeBody("https://web.push.apple.com/old"))
	send(t, h, http.MethodPut, "/v1/push/subscription", subscribeBody("https://web.push.apple.com/new"))

	if n := m.Send(context.Background(), sampleStore()); n != 1 {
		t.Errorf("sent %d, want 1", n)
	}
	if n := m.Count(); n != 1 {
		t.Errorf("%d subscriptions left, want 1", n)
	}
}

func TestSendMorningBeforeFirstRefreshSendsNothing(t *testing.T) {
	f := &fakePusher{}
	m := &Morning{Pusher: f, Key: "k"}
	send(t, pushHandler(m), http.MethodPut, "/v1/push/subscription", subscribeBody("https://web.push.apple.com/a"))
	if n := m.Send(context.Background(), &Store{}); n != 0 || len(f.sent) != 0 {
		t.Errorf("sent %d before any digest", n)
	}
}

func TestPushTestSendsNow(t *testing.T) {
	f := &fakePusher{}
	m := &Morning{Pusher: f, Key: "k"}
	h := pushHandler(m)
	send(t, h, http.MethodPut, "/v1/push/subscription", subscribeBody("https://web.push.apple.com/a"))
	rec := send(t, h, http.MethodPost, "/v1/push/test", "")
	var got struct{ Sent int }
	decode(t, rec, &got)
	if rec.Code != http.StatusOK || got.Sent != 1 || len(f.sent) != 1 {
		t.Errorf("test send = %d %+v", rec.Code, got)
	}
}

func TestNextMorning(t *testing.T) {
	jlm, err := time.LoadLocation("Asia/Jerusalem")
	if err != nil {
		t.Fatal(err)
	}
	cases := []struct{ now, want string }{
		{"2026-12-25T06:59:00+02:00", "2026-12-25T07:00:00+02:00"},
		{"2026-12-25T07:00:00+02:00", "2026-12-26T07:00:00+02:00"},
		{"2026-12-25T23:30:00+02:00", "2026-12-26T07:00:00+02:00"},
		{"2027-03-25T08:00:00+02:00", "2027-03-26T07:00:00+03:00"}, // clocks move forward that night
	}
	for _, c := range cases {
		now, _ := time.Parse(time.RFC3339, c.now)
		want, _ := time.Parse(time.RFC3339, c.want)
		if got := NextMorning(now, 7, 0, jlm); !got.Equal(want) {
			t.Errorf("NextMorning(%s) = %s, want %s", c.now, got.In(jlm).Format(time.RFC3339), c.want)
		}
	}
}

// savedCode is a setup code as the app makes it: base64url of the
// subscription JSON plus topics and app_url.
const savedCode = "eyJlbmRwb2ludCI6Imh0dHBzOi8vd2ViLnB1c2guYXBwbGUuY29tL3NhdmVkIiwiZXhwaXJhdGlvblRpbWUiOm51bGwsImtleXMiOnsicDI1NmRoIjoiQk5OaFJVcG82MUZ4aEFYTkhHdkdJRUlaWWp5a0p6WDQ0ajhlZkVFZGZmbm16NkdDTUVCTlZDZVA5RlhKTW5qS1ZmdXYycGxDMjFMb01kbEhFV0FXWVVFIiwiYXV0aCI6IkNFY1pOZnhWWUxVbVltSHpSWlJpSmcifSwidG9waWNzIjpbInRlY2giXSwiYXBwX3VybCI6Imh0dHBzOi8vZmVlZGJyaWVmLmV4YW1wbGUvIn0"

func TestRestoreReadsSetupCodes(t *testing.T) {
	f := &fakePusher{}
	m := &Morning{Pusher: f, Key: "k"}

	restored, bad := m.Restore(" " + savedCode + "\n")
	if restored != 1 || bad != 0 {
		t.Fatalf("restored %d, bad %d; want 1, 0", restored, bad)
	}
	if n := m.Send(context.Background(), sampleStore()); n != 1 {
		t.Fatalf("sent %d after a restart, want 1", n)
	}
	var got notification
	_ = json.Unmarshal(f.sent["https://web.push.apple.com/saved"], &got)
	if !strings.Contains(got.Notification.Body, "New chip factory opens") || strings.Contains(got.Notification.Body, "Quake") {
		t.Errorf("restored device lost its topics: %q", got.Notification.Body)
	}
}

func TestRestoreSkipsBadCodes(t *testing.T) {
	m := &Morning{Pusher: &fakePusher{}, Key: "k"}
	evil := base64.RawURLEncoding.EncodeToString([]byte(subscribeBody("https://evil.example/collect")))
	restored, bad := m.Restore(savedCode + ", not-base64!, " + evil)
	if restored != 1 || bad != 2 {
		t.Errorf("restored %d, bad %d; want 1, 2", restored, bad)
	}
	if restored, bad := m.Restore(""); restored != 0 || bad != 0 {
		t.Errorf("empty setting: restored %d, bad %d", restored, bad)
	}
}

func TestSubscribeAfterRestoreReplacesTheSavedEntry(t *testing.T) {
	m := &Morning{Pusher: &fakePusher{}, Key: "k"}
	m.Restore(savedCode)
	send(t, pushHandler(m), http.MethodPut, "/v1/push/subscription", subscribeBody("https://web.push.apple.com/saved", "world"))
	if n := m.Count(); n != 1 {
		t.Errorf("%d subscriptions, want 1", n)
	}
}
