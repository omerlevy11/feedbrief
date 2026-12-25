// Package webpush sends Web Push messages (RFC 8030) to browsers and Home
// Screen web apps, using only the standard library: payloads are encrypted
// with aes128gcm (RFC 8291) and requests are signed with VAPID (RFC 8292).
package webpush

import (
	"bytes"
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/ecdh"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/hkdf"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// MaxPayload is the largest payload Send accepts. Apple's push service
// rejects anything over 4 KB once encrypted.
const MaxPayload = 3000

// recordSize is the aes128gcm record size; one record holds the payload.
const recordSize = 4096

// pointLen is the size of an uncompressed P-256 public key, the key ID in
// the aes128gcm header.
const pointLen = 65

// ErrGone means the push service no longer knows the subscription (the
// user turned notifications off or removed the app), so it should be dropped.
var ErrGone = errors.New("webpush: subscription is gone")

var b64 = base64.RawURLEncoding

// pushHosts are the push services subscriptions may point at. The endpoint
// comes from the client, so the server only ever posts to these.
var pushHosts = []string{
	"push.apple.com",                    // Safari and iPhone Home Screen apps
	"fcm.googleapis.com",                // Chrome, Edge on Android
	"updates.push.services.mozilla.com", // Firefox
	"notify.windows.com",                // Edge on Windows
}

// Subscription is a browser's PushSubscription as JSON.
type Subscription struct {
	Endpoint string `json:"endpoint"`
	Keys     struct {
		P256dh string `json:"p256dh"`
		Auth   string `json:"auth"`
	} `json:"keys"`
}

// Validate checks that the endpoint is an https URL on a known push service
// and that the keys have the right sizes.
func (s Subscription) Validate() error {
	u, err := url.Parse(s.Endpoint)
	if err != nil || u.Scheme != "https" || u.User != nil || u.Port() != "" {
		return errors.New("webpush: endpoint must be an https URL")
	}
	host := strings.ToLower(u.Hostname())
	known := false
	for _, h := range pushHosts {
		if host == h || strings.HasSuffix(host, "."+h) {
			known = true
		}
	}
	if !known {
		return fmt.Errorf("webpush: %s is not a known push service", host)
	}
	_, _, err = s.keys()
	return err
}

func (s Subscription) keys() (*ecdh.PublicKey, []byte, error) {
	raw, err := b64.DecodeString(strings.TrimRight(s.Keys.P256dh, "="))
	if err != nil {
		return nil, nil, errors.New("webpush: p256dh is not base64url")
	}
	pub, err := ecdh.P256().NewPublicKey(raw)
	if err != nil {
		return nil, nil, errors.New("webpush: p256dh is not a P-256 key")
	}
	auth, err := b64.DecodeString(strings.TrimRight(s.Keys.Auth, "="))
	if err != nil || len(auth) != 16 {
		return nil, nil, errors.New("webpush: auth must be 16 bytes")
	}
	return pub, auth, nil
}

// Keys is the server's VAPID key pair.
type Keys struct {
	priv *ecdsa.PrivateKey
}

// KeysFromSecret derives the VAPID key pair from a server secret, so the key
// survives restarts without being stored anywhere. The same secret always
// gives the same key; subscriptions are tied to it.
func KeysFromSecret(secret string) (*Keys, error) {
	if secret == "" {
		return nil, errors.New("webpush: empty secret")
	}
	// A random 32-byte string is a valid P-256 scalar with overwhelming
	// probability; the counter covers the rare value that isn't.
	for i := range 16 {
		d, err := hkdf.Key(sha256.New, []byte(secret), nil, "feedbrief vapid key "+strconv.Itoa(i), 32)
		if err != nil {
			return nil, err
		}
		if priv, err := ecdsa.ParseRawPrivateKey(elliptic.P256(), d); err == nil {
			return &Keys{priv: priv}, nil
		}
	}
	return nil, errors.New("webpush: could not derive a key")
}

// PublicKey is the application server key the browser subscribes with, as
// base64url of the uncompressed point.
func (k *Keys) PublicKey() string {
	pub, err := k.priv.PublicKey.Bytes()
	if err != nil {
		return ""
	}
	return b64.EncodeToString(pub)
}

// token is the signed VAPID JWT for one push service origin.
func (k *Keys) token(aud, subject string, now time.Time) (string, error) {
	head := b64.EncodeToString([]byte(`{"typ":"JWT","alg":"ES256"}`))
	claims, err := json.Marshal(map[string]any{"aud": aud, "sub": subject, "exp": now.Add(12 * time.Hour).Unix()})
	if err != nil {
		return "", err
	}
	unsigned := head + "." + b64.EncodeToString(claims)
	digest := sha256.Sum256([]byte(unsigned))
	r, s, err := ecdsa.Sign(rand.Reader, k.priv, digest[:])
	if err != nil {
		return "", err
	}
	sig := make([]byte, 64)
	r.FillBytes(sig[:32])
	s.FillBytes(sig[32:])
	return unsigned + "." + b64.EncodeToString(sig), nil
}

// Sender posts encrypted messages to push services.
type Sender struct {
	Keys    *Keys
	Client  *http.Client
	Subject string // a URL or mailto: the push service can contact
	Now     func() time.Time
}

// Send encrypts payload for sub and posts it. The push service keeps an
// undelivered message for ttl. It returns ErrGone when the subscription
// should be dropped.
func (s *Sender) Send(ctx context.Context, sub Subscription, payload []byte, ttl time.Duration) error {
	if len(payload) > MaxPayload {
		return fmt.Errorf("webpush: payload is %d bytes, over %d", len(payload), MaxPayload)
	}
	uaPub, auth, err := sub.keys()
	if err != nil {
		return err
	}
	u, err := url.Parse(sub.Endpoint)
	if err != nil {
		return err
	}
	body, err := encrypt(uaPub, auth, payload)
	if err != nil {
		return err
	}
	now := time.Now
	if s.Now != nil {
		now = s.Now
	}
	jwt, err := s.Keys.token(u.Scheme+"://"+u.Host, s.Subject, now())
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, sub.Endpoint, bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "vapid t="+jwt+", k="+s.Keys.PublicKey())
	req.Header.Set("Content-Encoding", "aes128gcm")
	req.Header.Set("Content-Type", "application/octet-stream")
	req.Header.Set("TTL", strconv.Itoa(int(ttl.Seconds())))
	req.Header.Set("Urgency", "normal")
	resp, err := s.Client.Do(req)
	if err != nil {
		return err
	}
	defer func() { _ = resp.Body.Close() }()
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
	switch {
	case resp.StatusCode == http.StatusNotFound || resp.StatusCode == http.StatusGone:
		return ErrGone
	case resp.StatusCode < 200 || resp.StatusCode > 299:
		return fmt.Errorf("webpush: push service answered %s", resp.Status)
	}
	return nil
}

// encrypt builds an aes128gcm body (RFC 8291 section 3.4) holding payload
// in a single record.
func encrypt(uaPub *ecdh.PublicKey, auth, payload []byte) ([]byte, error) {
	asPriv, err := ecdh.P256().GenerateKey(rand.Reader)
	if err != nil {
		return nil, err
	}
	shared, err := asPriv.ECDH(uaPub)
	if err != nil {
		return nil, err
	}
	asPub := asPriv.PublicKey().Bytes()
	keyInfo := "WebPush: info\x00" + string(uaPub.Bytes()) + string(asPub)
	ikm, err := hkdf.Key(sha256.New, shared, auth, keyInfo, 32)
	if err != nil {
		return nil, err
	}
	salt := make([]byte, 16)
	if _, err := rand.Read(salt); err != nil {
		return nil, err
	}
	cek, err := hkdf.Key(sha256.New, ikm, salt, "Content-Encoding: aes128gcm\x00", 16)
	if err != nil {
		return nil, err
	}
	nonce, err := hkdf.Key(sha256.New, ikm, salt, "Content-Encoding: nonce\x00", 12)
	if err != nil {
		return nil, err
	}
	block, err := aes.NewCipher(cek)
	if err != nil {
		return nil, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	header := make([]byte, 0, 21+len(asPub))
	header = append(header, salt...)
	header = binary.BigEndian.AppendUint32(header, recordSize)
	header = append(header, pointLen)
	header = append(header, asPub...)
	plain := append(append([]byte{}, payload...), 2) // 2 marks the last record
	return gcm.Seal(header, nonce, plain, nil), nil
}
