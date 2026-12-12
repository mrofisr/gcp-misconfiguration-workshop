package auth

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"
)

var (
	testKey      = []byte(strings.Repeat("k", 32))
	testAccounts = DevAccounts()
	ayu          = User{Name: "ayu", Role: Editor}
	bima         = User{Name: "bima", Role: Viewer}
)

func TestSessionRoundTrip(t *testing.T) {
	sessions := NewSessions(testKey, testAccounts)
	for _, want := range []User{ayu, bima} {
		got, ok := sessions.Decode(sessions.Encode(want))
		if !ok || got != want {
			t.Errorf("Decode(Encode(%v)) = (%v, %v)", want, got, ok)
		}
	}
}

func TestSessionRejectsTamperingAndOtherKeys(t *testing.T) {
	sessions := NewSessions(testKey, testAccounts)
	value := sessions.Encode(User{Name: "bima", Role: Viewer})

	payload, sig, _ := strings.Cut(value, ".")
	forged := b64("bima|editor|"+strings.Split(decode(t, payload), "|")[2]) + "." + sig
	other := NewSessions([]byte(strings.Repeat("x", 32)), testAccounts).Encode(User{Name: "ayu", Role: Editor})

	for name, candidate := range map[string]string{
		"edited payload": forged,
		"other key":      other,
		"no signature":   payload,
		"garbage":        "not-a-cookie",
		"unknown user":   sessions.Encode(User{Name: "mallory", Role: Editor}),
	} {
		if user, ok := sessions.Decode(candidate); ok {
			t.Errorf("%s: Decode accepted %v", name, user)
		}
	}
}

func TestSessionExpires(t *testing.T) {
	sessions := NewSessions(testKey, testAccounts)
	start := time.Date(2026, 12, 11, 9, 0, 0, 0, time.UTC)
	sessions.SetClock(func() time.Time { return start })
	value := sessions.Encode(User{Name: "ayu", Role: Editor})

	sessions.SetClock(func() time.Time { return start.Add(SessionTTL - time.Minute) })
	if _, ok := sessions.Decode(value); !ok {
		t.Fatalf("session rejected before expiry")
	}
	sessions.SetClock(func() time.Time { return start.Add(SessionTTL + time.Minute) })
	if _, ok := sessions.Decode(value); ok {
		t.Fatalf("session accepted after expiry")
	}
}

func TestCookieFlags(t *testing.T) {
	sessions := NewSessions(testKey, testAccounts)
	request := httptest.NewRequest(http.MethodPost, "/login", nil)
	request.Header.Set("X-Forwarded-Proto", "https")
	recorder := httptest.NewRecorder()
	sessions.SetCookie(recorder, request, ayu)

	cookie := recorder.Result().Cookies()[0]
	if !cookie.HttpOnly || !cookie.Secure || cookie.SameSite != http.SameSiteLaxMode {
		t.Errorf("cookie flags = HttpOnly %v Secure %v SameSite %v", cookie.HttpOnly, cookie.Secure, cookie.SameSite)
	}
}

func guarded(sessions *Sessions, handler http.Handler) http.Handler {
	return sessions.Identify(RequireUser(handler))
}

func TestRequireUser(t *testing.T) {
	sessions := NewSessions(testKey, testAccounts)
	ok := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusNoContent) })

	browser := httptest.NewRecorder()
	guarded(sessions, ok).ServeHTTP(browser, httptest.NewRequest(http.MethodGet, "/files", nil))
	if browser.Code != http.StatusSeeOther || browser.Header().Get("Location") != "/login?next=%2Ffiles" {
		t.Errorf("signed-out browser: %d %q", browser.Code, browser.Header().Get("Location"))
	}

	htmx := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodGet, "/files", nil)
	request.Header.Set("HX-Request", "true")
	guarded(sessions, ok).ServeHTTP(htmx, request)
	if htmx.Code != http.StatusUnauthorized || htmx.Header().Get("HX-Redirect") != LoginPath {
		t.Errorf("signed-out htmx: %d %q", htmx.Code, htmx.Header().Get("HX-Redirect"))
	}

	signedIn := httptest.NewRecorder()
	request = httptest.NewRequest(http.MethodGet, "/files", nil)
	request.AddCookie(&http.Cookie{Name: CookieName, Value: sessions.Encode(bima)})
	guarded(sessions, ok).ServeHTTP(signedIn, request)
	if signedIn.Code != http.StatusNoContent {
		t.Errorf("signed-in user: %d", signedIn.Code)
	}
}

func TestRequireRole(t *testing.T) {
	sessions := NewSessions(testKey, testAccounts)
	ok := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusNoContent) })
	handler := guarded(sessions, RequireRole(Editor, ok))

	for _, test := range []struct {
		user User
		want int
	}{
		{User{Name: "bima", Role: Viewer}, http.StatusForbidden},
		{User{Name: "ayu", Role: Editor}, http.StatusNoContent},
	} {
		recorder := httptest.NewRecorder()
		request := httptest.NewRequest(http.MethodPost, "/admin/delete", nil)
		request.AddCookie(&http.Cookie{Name: CookieName, Value: sessions.Encode(test.user)})
		handler.ServeHTTP(recorder, request)
		if recorder.Code != test.want {
			t.Errorf("%s: status %d, want %d", test.user.Name, recorder.Code, test.want)
		}
	}
}

func decode(t *testing.T, value string) string {
	t.Helper()
	out, err := base64.RawURLEncoding.DecodeString(value)
	if err != nil {
		t.Fatal(err)
	}
	return string(out)
}

func TestSessionFollowsCurrentAccounts(t *testing.T) {
	sessions := NewSessions(testKey, testAccounts)

	// bima's role changed to editor: the old viewer cookie no longer counts.
	promoted, err := ParseAccounts(accountsJSON(t, "ayu", "editor", "bima", "editor"))
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := NewSessions(testKey, promoted).Decode(sessions.Encode(bima)); ok {
		t.Errorf("cookie accepted after a role change")
	}

	// bima was removed from the configuration.
	removed, err := ParseAccounts(accountsJSON(t, "ayu", "editor"))
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := NewSessions(testKey, removed).Decode(sessions.Encode(bima)); ok {
		t.Errorf("cookie accepted for a removed account")
	}

	// Signed with the real key by someone who never typed a password: the
	// portal accepts it. The workshop relies on this to show why a leaked
	// session key matters.
	payload := "ayu|editor|" + strconv.FormatInt(time.Now().Unix(), 10)
	forged := b64(payload) + "." + b64(string(hmacSHA256(testKey, payload)))
	if user, ok := sessions.Decode(forged); !ok || user != ayu {
		t.Errorf("cookie signed with the real key rejected: %v %v", user, ok)
	}
}

func TestRequireUserKeepsTheRequestedPage(t *testing.T) {
	sessions := NewSessions(testKey, testAccounts)
	ok := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {})
	for target, want := range map[string]string{
		"/":                           "/login",
		"/file?name=anggota-2026.csv": "/login?next=%2Ffile%3Fname%3Danggota-2026.csv",
	} {
		recorder := httptest.NewRecorder()
		guarded(sessions, ok).ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, target, nil))
		if got := recorder.Header().Get("Location"); got != want {
			t.Errorf("%s: Location %q, want %q", target, got, want)
		}
	}
	post := httptest.NewRecorder()
	guarded(sessions, ok).ServeHTTP(post, httptest.NewRequest(http.MethodPost, "/admin/delete", nil))
	if got := post.Header().Get("Location"); got != LoginPath {
		t.Errorf("POST Location %q, want %q", got, LoginPath)
	}
}

func hmacSHA256(key []byte, payload string) []byte {
	mac := hmac.New(sha256.New, key)
	mac.Write([]byte(payload))
	return mac.Sum(nil)
}
