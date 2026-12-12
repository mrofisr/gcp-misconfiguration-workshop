package auth

import (
	"crypto/hmac"
	"crypto/rand"
	"encoding/base64"
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
)

// Throttle limits failed sign-ins per key (username and client). It lives in
// memory: the portal runs as a single Cloud Run instance.
type Throttle struct {
	mu      sync.Mutex
	max     int
	window  time.Duration
	limit   int
	now     func() time.Time
	entries map[string]*throttleEntry
}

type throttleEntry struct {
	failures int
	first    time.Time
}

// Throttle defaults: 5 failures within 15 minutes lock the key for the rest
// of the window.
const (
	ThrottleMaxFailures = 5
	ThrottleWindow      = 15 * time.Minute
	throttleMaxKeys     = 10000
)

// NewThrottle returns a throttle with the default limits.
func NewThrottle() *Throttle {
	return &Throttle{
		max:     ThrottleMaxFailures,
		window:  ThrottleWindow,
		limit:   throttleMaxKeys,
		now:     time.Now,
		entries: map[string]*throttleEntry{},
	}
}

// SetClock replaces the clock; tests use it.
func (t *Throttle) SetClock(now func() time.Time) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.now = now
}

// Blocked reports whether key is locked and for how much longer.
func (t *Throttle) Blocked(key string) (time.Duration, bool) {
	t.mu.Lock()
	defer t.mu.Unlock()
	entry := t.current(key)
	if entry == nil {
		// Fail closed: when the table is full of locked keys, a key that
		// cannot be tracked is treated as locked rather than unlimited.
		if len(t.entries) >= t.limit && !t.hasEvictable() {
			return t.window, true
		}
		return 0, false
	}
	if entry.failures < t.max {
		return 0, false
	}
	return entry.first.Add(t.window).Sub(t.now()), true
}

// Fail records one failed attempt for key.
func (t *Throttle) Fail(key string) {
	t.mu.Lock()
	defer t.mu.Unlock()
	entry := t.current(key)
	if entry == nil {
		if len(t.entries) >= t.limit && !t.dropOldest() {
			return
		}
		entry = &throttleEntry{first: t.now()}
		t.entries[key] = entry
	}
	entry.failures++
}

// Clear forgets key after a successful sign-in.
func (t *Throttle) Clear(key string) {
	t.mu.Lock()
	defer t.mu.Unlock()
	delete(t.entries, key)
}

// Len returns the number of tracked keys.
func (t *Throttle) Len() int {
	t.mu.Lock()
	defer t.mu.Unlock()
	return len(t.entries)
}

// current returns key's entry, pruning it when its window has passed.
func (t *Throttle) current(key string) *throttleEntry {
	entry, ok := t.entries[key]
	if !ok {
		return nil
	}
	if t.now().Sub(entry.first) >= t.window {
		delete(t.entries, key)
		return nil
	}
	return entry
}

// dropOldest frees a slot by removing the oldest key that is not locked, so
// flooding the table can never unlock a key early. It reports false when
// every key is locked.
func (t *Throttle) dropOldest() bool {
	var oldestKey string
	var oldest time.Time
	for key, entry := range t.entries {
		if t.now().Sub(entry.first) >= t.window {
			delete(t.entries, key)
			return true
		}
		if entry.failures >= t.max {
			continue
		}
		if oldestKey == "" || entry.first.Before(oldest) {
			oldestKey, oldest = key, entry.first
		}
	}
	if oldestKey == "" {
		return false
	}
	delete(t.entries, oldestKey)
	return true
}

func (t *Throttle) hasEvictable() bool {
	for _, entry := range t.entries {
		if entry.failures < t.max || t.now().Sub(entry.first) >= t.window {
			return true
		}
	}
	return false
}

// DeviceCookieName marks a browser where an account has signed in before.
// Failed attempts for that same account from that browser are counted apart
// from everyone else behind the same IP. The cookie is bound to the account,
// so signing in as one user never buys extra attempts against another.
const DeviceCookieName = "portal_device"

// DeviceTTL is how long a device cookie lasts.
const DeviceTTL = 30 * 24 * time.Hour

const devicePrefix = "device|"

// SetDeviceCookie gives the browser a signed device ID for username after a
// successful sign-in. It keeps an existing valid one for the same account.
func (s *Sessions) SetDeviceCookie(w http.ResponseWriter, r *http.Request, username string) {
	username = normalizeUsername(username)
	id, owner, ok := s.DeviceID(r)
	if !ok || owner != username {
		raw := make([]byte, 16)
		_, _ = rand.Read(raw)
		id = base64.RawURLEncoding.EncodeToString(raw)
	}
	payload := id + "|" + username
	http.SetCookie(w, &http.Cookie{
		Name:     DeviceCookieName,
		Value:    b64(payload) + "." + b64(string(s.sign(devicePrefix+payload))),
		Path:     "/",
		MaxAge:   int(DeviceTTL / time.Second),
		HttpOnly: true,
		Secure:   isHTTPS(r),
		SameSite: http.SameSiteLaxMode,
	})
}

// DeviceID returns the request's device ID and the account it belongs to
// when its cookie is validly signed.
func (s *Sessions) DeviceID(r *http.Request) (id, username string, ok bool) {
	cookie, err := r.Cookie(DeviceCookieName)
	if err != nil {
		return "", "", false
	}
	encodedPayload, encodedSig, found := strings.Cut(cookie.Value, ".")
	if !found {
		return "", "", false
	}
	payload, err := base64.RawURLEncoding.DecodeString(encodedPayload)
	if err != nil {
		return "", "", false
	}
	sig, err := base64.RawURLEncoding.DecodeString(encodedSig)
	if err != nil || !hmac.Equal(sig, s.sign(devicePrefix+string(payload))) {
		return "", "", false
	}
	id, username, found = strings.Cut(string(payload), "|")
	if !found || id == "" || username == "" {
		return "", "", false
	}
	return id, username, true
}

// ClientKey identifies who is trying to sign in as username: the signed
// device cookie when that same account signed in on it before, otherwise the
// client IP.
func (s *Sessions) ClientKey(r *http.Request, username string) string {
	if id, owner, ok := s.DeviceID(r); ok && owner == normalizeUsername(username) {
		return "device:" + id
	}
	return "ip:" + ClientIP(r)
}

// ClientIP is the rightmost X-Forwarded-For entry, which Google's front end
// appends on Cloud Run, or the connection's address when there is none.
func ClientIP(r *http.Request) string {
	if forwarded := r.Header.Get("X-Forwarded-For"); forwarded != "" {
		parts := strings.Split(forwarded, ",")
		if ip := strings.TrimSpace(parts[len(parts)-1]); ip != "" {
			return ip
		}
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}

// SafeNext returns next when it is a same-site path, and "/" otherwise. It
// stops the sign-in page from redirecting anywhere off the portal.
func SafeNext(next string) string {
	if !strings.HasPrefix(next, "/") || strings.HasPrefix(next, "//") || strings.HasPrefix(next, `/\`) {
		return "/"
	}
	for _, c := range next {
		if c < 0x20 || c == 0x7f {
			return "/"
		}
	}
	parsed, err := url.Parse(next)
	if err != nil || parsed.Scheme != "" || parsed.Host != "" || parsed.Opaque != "" {
		return "/"
	}
	return next
}
