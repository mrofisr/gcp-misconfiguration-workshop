package auth

import (
	"encoding/base64"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

var testKey = []byte(strings.Repeat("k", 32))

func TestSessionRoundTrip(t *testing.T) {
	sessions := NewSessions(testKey)
	for _, want := range DemoUsers {
		got, ok := sessions.Decode(sessions.Encode(want))
		if !ok || got != want {
			t.Errorf("Decode(Encode(%v)) = (%v, %v)", want, got, ok)
		}
	}
}

func TestSessionRejectsTamperingAndOtherKeys(t *testing.T) {
	sessions := NewSessions(testKey)
	value := sessions.Encode(User{Name: "bima", Role: Viewer})

	payload, sig, _ := strings.Cut(value, ".")
	forged := b64("bima|editor|"+strings.Split(decode(t, payload), "|")[2]) + "." + sig
	other := NewSessions([]byte(strings.Repeat("x", 32))).Encode(User{Name: "ayu", Role: Editor})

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
	sessions := NewSessions(testKey)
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
	sessions := NewSessions(testKey)
	request := httptest.NewRequest(http.MethodPost, "/login", nil)
	request.Header.Set("X-Forwarded-Proto", "https")
	recorder := httptest.NewRecorder()
	sessions.SetCookie(recorder, request, DemoUsers[0])

	cookie := recorder.Result().Cookies()[0]
	if !cookie.HttpOnly || !cookie.Secure || cookie.SameSite != http.SameSiteLaxMode {
		t.Errorf("cookie flags = HttpOnly %v Secure %v SameSite %v", cookie.HttpOnly, cookie.Secure, cookie.SameSite)
	}
}

func guarded(sessions *Sessions, handler http.Handler) http.Handler {
	return sessions.Identify(RequireUser(handler))
}

func TestRequireUser(t *testing.T) {
	sessions := NewSessions(testKey)
	ok := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusNoContent) })

	browser := httptest.NewRecorder()
	guarded(sessions, ok).ServeHTTP(browser, httptest.NewRequest(http.MethodGet, "/files", nil))
	if browser.Code != http.StatusSeeOther || browser.Header().Get("Location") != LoginPath {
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
	request.AddCookie(&http.Cookie{Name: CookieName, Value: sessions.Encode(DemoUsers[1])})
	guarded(sessions, ok).ServeHTTP(signedIn, request)
	if signedIn.Code != http.StatusNoContent {
		t.Errorf("signed-in user: %d", signedIn.Code)
	}
}

func TestRequireRole(t *testing.T) {
	sessions := NewSessions(testKey)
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
