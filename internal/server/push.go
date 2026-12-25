package server

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/omerlevy11/feedbrief/internal/dedup"
	"github.com/omerlevy11/feedbrief/internal/webpush"
)

// Morning sends the morning notification: the top headlines in each
// phone's topics, once a day. Subscriptions live in memory, so a restart
// forgets them; the app sends its subscription again each time it opens.
//
//	GET    /v1/push/key           the key the browser subscribes with
//	PUT    /v1/push/subscription  save a subscription (same endpoint replaces)
//	DELETE /v1/push/subscription  forget it: {"endpoint": "..."}
//	POST   /v1/push/test          send the notification now: {"sent": n}
type Morning struct {
	Pusher Pusher
	Key    string // the VAPID public key, base64url
	Logf   func(string, ...any)

	mu   sync.Mutex
	subs map[string]phone // by endpoint
}

// Pusher sends one encrypted message; *webpush.Sender is one.
type Pusher interface {
	Send(ctx context.Context, sub webpush.Subscription, payload []byte, ttl time.Duration) error
}

type phone struct {
	webpush.Subscription
	Topics []string `json:"topics"`
	AppURL string   `json:"app_url"` // opened when the notification is tapped
}

const (
	// maxSubscriptions bounds memory; this is a one-person app with a few
	// devices.
	maxSubscriptions = 20
	morningHeadlines = 3
	// morningTTL is how long the push service holds a message for a phone
	// that is off; an old morning brief is not worth showing.
	morningTTL     = 6 * time.Hour
	maxHeadlineLen = 140
)

// Count is the number of saved subscriptions.
func (m *Morning) Count() int {
	m.mu.Lock()
	defer m.mu.Unlock()
	return len(m.subs)
}

func (m *Morning) logf(format string, args ...any) {
	if m.Logf != nil {
		m.Logf(format, args...)
	}
}

// WithPush adds the push endpoints, behind the token, in front of next.
func WithPush(next http.Handler, token string, st *Store, m *Morning) http.Handler {
	push := http.NewServeMux()
	push.HandleFunc("GET /v1/push/key", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, map[string]string{"key": m.Key})
	})
	push.HandleFunc("PUT /v1/push/subscription", m.handleSubscribe)
	push.HandleFunc("DELETE /v1/push/subscription", func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Endpoint string `json:"endpoint"`
		}
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&body); err != nil {
			writeError(w, http.StatusBadRequest, "body must be {\"endpoint\": \"...\"}")
			return
		}
		m.mu.Lock()
		delete(m.subs, body.Endpoint)
		m.mu.Unlock()
		w.WriteHeader(http.StatusNoContent)
	})
	push.HandleFunc("POST /v1/push/test", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, map[string]int{"sent": m.Send(r.Context(), st)})
	})

	mux := http.NewServeMux()
	mux.Handle("/v1/push/", requireToken(token, push))
	mux.Handle("/", next)
	return mux
}

func (m *Morning) handleSubscribe(w http.ResponseWriter, r *http.Request) {
	var p phone
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8192)).Decode(&p); err != nil {
		writeError(w, http.StatusBadRequest, "body must be a push subscription")
		return
	}
	if err := p.check(); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if !m.save(p) {
		writeError(w, http.StatusConflict, "too many devices are subscribed")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (p phone) check() error {
	if err := p.Validate(); err != nil {
		return err
	}
	if u, err := url.Parse(p.AppURL); err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Host == "" {
		return errors.New("app_url must be the app's http(s) address")
	}
	return nil
}

// save stores p, replacing any entry for the same endpoint. It reports
// false when the device limit is reached.
func (m *Morning) save(p phone) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.subs == nil {
		m.subs = make(map[string]phone)
	}
	if _, known := m.subs[p.Endpoint]; !known && len(m.subs) >= maxSubscriptions {
		return false
	}
	m.subs[p.Endpoint] = p
	return true
}

// Restore adds devices saved as setup codes, so they survive a restart.
// raw holds codes separated by spaces, commas or new lines; each code is
// base64url of the JSON the app sends to PUT /v1/push/subscription (the
// app's Copy setup code button makes one). It returns how many codes were
// added and how many were unreadable or invalid. Codes are never logged:
// they hold the device's push keys.
func (m *Morning) Restore(raw string) (restored, bad int) {
	codes := strings.FieldsFunc(raw, func(r rune) bool { return r == ',' || r == ' ' || r == '\n' || r == '\r' || r == '\t' })
	for _, code := range codes {
		data, err := base64.RawURLEncoding.DecodeString(strings.TrimRight(code, "="))
		var p phone
		if err != nil || json.Unmarshal(data, &p) != nil || p.check() != nil || !m.save(p) {
			bad++
			continue
		}
		restored++
	}
	return restored, bad
}

// Send sends the notification to every subscription and returns how many
// went out. Subscriptions the push service no longer knows are dropped.
// Nothing is sent before the first refresh.
func (m *Morning) Send(ctx context.Context, st *Store) int {
	snap, ok := st.Get()
	if !ok {
		return 0
	}
	m.mu.Lock()
	phones := make([]phone, 0, len(m.subs))
	for _, p := range m.subs {
		phones = append(phones, p)
	}
	m.mu.Unlock()

	sent := 0
	for _, p := range phones {
		payload, err := morningPayload(snap.Stories, p)
		if err != nil {
			m.logf("push: %v", err)
			continue
		}
		err = m.Pusher.Send(ctx, p.Subscription, payload, morningTTL)
		switch {
		case errors.Is(err, webpush.ErrGone):
			m.mu.Lock()
			delete(m.subs, p.Endpoint)
			m.mu.Unlock()
			m.logf("push: dropped a subscription the push service no longer knows")
		case err != nil:
			m.logf("push: %v", err)
		default:
			sent++
		}
	}
	return sent
}

// morningPayload is a Declarative Web Push message (Safari 18.4 and later
// show it without running any script); the app's service worker reads the
// same JSON on other browsers.
func morningPayload(stories []dedup.Story, p phone) ([]byte, error) {
	wanted := make(map[string]bool, len(p.Topics))
	for _, t := range p.Topics {
		wanted[strings.ToLower(t)] = true
	}
	var lines []string
	for _, s := range stories {
		if len(wanted) > 0 && !wanted[strings.ToLower(s.Category)] {
			continue
		}
		lines = append(lines, shorten(s.Title, maxHeadlineLen))
		if len(lines) == morningHeadlines {
			break
		}
	}
	title := "Today's top stories"
	body := strings.Join(lines, "\n")
	if len(lines) == 0 {
		body = "No new stories in your topics yet."
	}
	return json.Marshal(map[string]any{
		"web_push": 8030,
		"notification": map[string]any{
			"title":    title,
			"body":     body,
			"navigate": p.AppURL,
			"lang":     "en",
		},
	})
}

func shorten(s string, n int) string {
	r := []rune(strings.TrimSpace(s))
	if len(r) <= n {
		return string(r)
	}
	return strings.TrimSpace(string(r[:n-1])) + "…"
}

// NextMorning is the first hour:minute in loc strictly after now.
func NextMorning(now time.Time, hour, minute int, loc *time.Location) time.Time {
	local := now.In(loc)
	next := time.Date(local.Year(), local.Month(), local.Day(), hour, minute, 0, 0, loc)
	if !next.After(now) {
		next = time.Date(local.Year(), local.Month(), local.Day()+1, hour, minute, 0, 0, loc)
	}
	return next
}

// Loop sends the notification every day at hour:minute in loc until ctx
// ends. A server that is asleep at that time skips that day.
func (m *Morning) Loop(ctx context.Context, st *Store, hour, minute int, loc *time.Location, now func() time.Time) {
	for {
		wait := NextMorning(now(), hour, minute, loc).Sub(now())
		timer := time.NewTimer(wait)
		select {
		case <-ctx.Done():
			timer.Stop()
			return
		case <-timer.C:
		}
		n := m.Send(ctx, st)
		m.logf("push: morning notification sent to %d of %d devices", n, m.Count())
	}
}
