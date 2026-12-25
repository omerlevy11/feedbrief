package webpush

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/ecdh"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/hkdf"
	"crypto/rand"
	"crypto/sha256"
	"encoding/binary"
	"encoding/json"
	"errors"
	"io"
	"math/big"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// browser plays the part of the phone: it holds the subscription's keys and
// decrypts what the server sends, following RFC 8291 from the receiving end.
type browser struct {
	priv *ecdh.PrivateKey
	auth []byte
}

func newBrowser(t *testing.T) *browser {
	t.Helper()
	priv, err := ecdh.P256().GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	auth := make([]byte, 16)
	if _, err := rand.Read(auth); err != nil {
		t.Fatal(err)
	}
	return &browser{priv: priv, auth: auth}
}

func (b *browser) subscription(endpoint string) Subscription {
	var s Subscription
	s.Endpoint = endpoint
	s.Keys.P256dh = b64.EncodeToString(b.priv.PublicKey().Bytes())
	s.Keys.Auth = b64.EncodeToString(b.auth)
	return s
}

func (b *browser) decrypt(t *testing.T, body []byte) string {
	t.Helper()
	if len(body) < 21 {
		t.Fatalf("body too short: %d bytes", len(body))
	}
	salt := body[:16]
	rs := binary.BigEndian.Uint32(body[16:20])
	idlen := int(body[20])
	if rs != 4096 || idlen != 65 {
		t.Fatalf("header: record size %d, key id length %d", rs, idlen)
	}
	serverPub, err := ecdh.P256().NewPublicKey(body[21 : 21+idlen])
	if err != nil {
		t.Fatal(err)
	}
	shared, err := b.priv.ECDH(serverPub)
	if err != nil {
		t.Fatal(err)
	}
	keyInfo := "WebPush: info\x00" + string(b.priv.PublicKey().Bytes()) + string(serverPub.Bytes())
	ikm, _ := hkdf.Key(sha256.New, shared, b.auth, keyInfo, 32)
	cek, _ := hkdf.Key(sha256.New, ikm, salt, "Content-Encoding: aes128gcm\x00", 16)
	nonce, _ := hkdf.Key(sha256.New, ikm, salt, "Content-Encoding: nonce\x00", 12)
	block, _ := aes.NewCipher(cek)
	gcm, _ := cipher.NewGCM(block)
	plain, err := gcm.Open(nil, nonce, body[21+idlen:], nil)
	if err != nil {
		t.Fatalf("decrypt: %v", err)
	}
	if len(plain) == 0 || plain[len(plain)-1] != 2 {
		t.Fatalf("missing last-record delimiter")
	}
	return string(plain[:len(plain)-1])
}

func TestKeysFromSecretAreStable(t *testing.T) {
	a, err := KeysFromSecret("server token")
	if err != nil {
		t.Fatal(err)
	}
	b, _ := KeysFromSecret("server token")
	c, _ := KeysFromSecret("another token")
	if a.PublicKey() != b.PublicKey() {
		t.Error("same secret gave different keys; subscriptions would break on every restart")
	}
	if a.PublicKey() == c.PublicKey() {
		t.Error("different secrets gave the same key")
	}
	raw, err := b64.DecodeString(a.PublicKey())
	if err != nil || len(raw) != 65 || raw[0] != 4 {
		t.Errorf("public key is not an uncompressed P-256 point: %q", a.PublicKey())
	}
	if _, err := KeysFromSecret(""); err == nil {
		t.Error("empty secret accepted")
	}
}

func TestValidateAcceptsOnlyPushServices(t *testing.T) {
	b := newBrowser(t)
	for endpoint, ok := range map[string]bool{
		"https://web.push.apple.com/QG9abc":                      true,
		"https://fcm.googleapis.com/fcm/send/abc":                true,
		"https://updates.push.services.mozilla.com/wpush/v2/abc": true,
		"http://web.push.apple.com/QG9abc":                       false,
		"https://evil.example/collect":                           false,
		"https://push.apple.com.evil.example/x":                  false,
		"https://localhost/x":                                    false,
	} {
		err := b.subscription(endpoint).Validate()
		if (err == nil) != ok {
			t.Errorf("%s: err = %v, want ok = %v", endpoint, err, ok)
		}
	}
	bad := b.subscription("https://web.push.apple.com/x")
	bad.Keys.Auth = "short"
	if bad.Validate() == nil {
		t.Error("bad auth secret accepted")
	}
}

func TestSendEncryptsAndSigns(t *testing.T) {
	keys, _ := KeysFromSecret("server token")
	b := newBrowser(t)
	now := time.Date(2026, 12, 25, 5, 0, 0, 0, time.UTC)
	var got *http.Request
	var body []byte
	push := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = r
		body, _ = io.ReadAll(r.Body)
		w.WriteHeader(http.StatusCreated)
	}))
	defer push.Close()

	s := &Sender{Keys: keys, Client: push.Client(), Subject: "https://example.org/feedbrief", Now: func() time.Time { return now }}
	payload := `{"web_push":8030,"notification":{"title":"Morning headlines"}}`
	if err := s.Send(context.Background(), b.subscription(push.URL+"/sub/1"), []byte(payload), 6*time.Hour); err != nil {
		t.Fatal(err)
	}

	if got.Method != http.MethodPost || got.URL.Path != "/sub/1" {
		t.Errorf("request %s %s", got.Method, got.URL.Path)
	}
	for h, want := range map[string]string{"TTL": "21600", "Content-Encoding": "aes128gcm", "Urgency": "normal"} {
		if v := got.Header.Get(h); v != want {
			t.Errorf("%s = %q, want %q", h, v, want)
		}
	}
	if text := b.decrypt(t, body); text != payload {
		t.Errorf("decrypted %q", text)
	}
	checkVAPID(t, got.Header.Get("Authorization"), keys, push.URL, now)
}

// checkVAPID verifies the Authorization header as a push service would
// (RFC 8292): the key matches, the token is signed by it, and its claims
// name the push service's origin, a contact and an expiry within a day.
func checkVAPID(t *testing.T, header string, keys *Keys, origin string, now time.Time) {
	t.Helper()
	var token, key string
	for _, part := range strings.Split(strings.TrimPrefix(header, "vapid "), ",") {
		part = strings.TrimSpace(part)
		if v, ok := strings.CutPrefix(part, "t="); ok {
			token = v
		}
		if v, ok := strings.CutPrefix(part, "k="); ok {
			key = v
		}
	}
	if !strings.HasPrefix(header, "vapid ") || key != keys.PublicKey() {
		t.Fatalf("Authorization = %q", header)
	}
	parts := strings.Split(token, ".")
	if len(parts) != 3 {
		t.Fatalf("token has %d parts", len(parts))
	}
	raw, _ := b64.DecodeString(key)
	x, y := elliptic.Unmarshal(elliptic.P256(), raw) //nolint:staticcheck // only to build the verifying key
	pub := &ecdsa.PublicKey{Curve: elliptic.P256(), X: x, Y: y}
	sig, _ := b64.DecodeString(parts[2])
	digest := sha256.Sum256([]byte(parts[0] + "." + parts[1]))
	if len(sig) != 64 || !ecdsa.Verify(pub, digest[:], new(big.Int).SetBytes(sig[:32]), new(big.Int).SetBytes(sig[32:])) {
		t.Fatal("token signature does not verify")
	}
	var head struct{ Alg, Typ string }
	h, _ := b64.DecodeString(parts[0])
	_ = json.Unmarshal(h, &head)
	if head.Alg != "ES256" {
		t.Errorf("alg = %q", head.Alg)
	}
	var claims struct {
		Aud string `json:"aud"`
		Sub string `json:"sub"`
		Exp int64  `json:"exp"`
	}
	c, _ := b64.DecodeString(parts[1])
	if err := json.Unmarshal(c, &claims); err != nil {
		t.Fatal(err)
	}
	if claims.Aud != origin || claims.Sub != "https://example.org/feedbrief" {
		t.Errorf("claims %+v", claims)
	}
	if exp := time.Unix(claims.Exp, 0); !exp.After(now) || exp.After(now.Add(24*time.Hour)) {
		t.Errorf("exp %v not within a day of %v", exp, now)
	}
}

func TestSendReportsGoneSubscriptions(t *testing.T) {
	keys, _ := KeysFromSecret("server token")
	b := newBrowser(t)
	for status, want := range map[int]error{http.StatusGone: ErrGone, http.StatusNotFound: ErrGone, http.StatusTooManyRequests: nil} {
		push := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(status) }))
		s := &Sender{Keys: keys, Client: push.Client(), Subject: "https://example.org/feedbrief"}
		err := s.Send(context.Background(), b.subscription(push.URL+"/s"), []byte("hi"), time.Hour)
		push.Close()
		if err == nil {
			t.Errorf("status %d: no error", status)
			continue
		}
		if want != nil && !errors.Is(err, want) {
			t.Errorf("status %d: err = %v, want %v", status, err, want)
		}
		if want == nil && errors.Is(err, ErrGone) {
			t.Errorf("status %d reported as gone", status)
		}
	}
}

func TestSendRejectsOversizedPayload(t *testing.T) {
	keys, _ := KeysFromSecret("server token")
	s := &Sender{Keys: keys, Client: http.DefaultClient, Subject: "https://example.org/feedbrief"}
	err := s.Send(context.Background(), newBrowser(t).subscription("https://web.push.apple.com/x"), make([]byte, MaxPayload+1), time.Hour)
	if err == nil {
		t.Error("oversized payload accepted")
	}
}
