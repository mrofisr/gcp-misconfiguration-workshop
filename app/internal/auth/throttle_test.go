package auth

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestThrottle(t *testing.T) {
	throttle := NewThrottle()
	now := time.Date(2026, 12, 12, 9, 0, 0, 0, time.UTC)
	throttle.SetClock(func() time.Time { return now })

	for i := 0; i < ThrottleMaxFailures; i++ {
		if _, blocked := throttle.Blocked("ayu|ip:1"); blocked {
			t.Fatalf("blocked after %d failures", i)
		}
		throttle.Fail("ayu|ip:1")
	}
	wait, blocked := throttle.Blocked("ayu|ip:1")
	if !blocked || wait != ThrottleWindow {
		t.Errorf("after 5 failures: blocked %v wait %v", blocked, wait)
	}
	if _, blocked := throttle.Blocked("ayu|ip:2"); blocked {
		t.Errorf("another client is blocked")
	}

	now = now.Add(ThrottleWindow)
	if _, blocked := throttle.Blocked("ayu|ip:1"); blocked {
		t.Errorf("still blocked after the window")
	}

	throttle.Fail("bima|ip:1")
	throttle.Clear("bima|ip:1")
	if throttle.Len() != 0 {
		t.Errorf("Clear left %d keys", throttle.Len())
	}

	throttle.limit = 3
	for i := 0; i < 5; i++ {
		now = now.Add(time.Second)
		throttle.Fail(fmt.Sprintf("k%d", i))
	}
	if throttle.Len() != 3 {
		t.Errorf("cap: %d keys, want 3", throttle.Len())
	}
	if _, ok := throttle.entries["k0"]; ok {
		t.Errorf("cap kept the oldest key")
	}
}

func TestClientKey(t *testing.T) {
	sessions := NewSessions(testKey, testAccounts)

	plain := httptest.NewRequest(http.MethodPost, "/login", nil)
	plain.RemoteAddr = "10.0.0.5:4242"
	if got := sessions.ClientKey(plain); got != "ip:10.0.0.5" {
		t.Errorf("RemoteAddr key = %q", got)
	}

	forwarded := httptest.NewRequest(http.MethodPost, "/login", nil)
	forwarded.Header.Set("X-Forwarded-For", "6.6.6.6, 203.0.113.9")
	if got := sessions.ClientKey(forwarded); got != "ip:203.0.113.9" {
		t.Errorf("X-Forwarded-For key = %q", got)
	}

	issued := httptest.NewRecorder()
	sessions.SetDeviceCookie(issued, plain)
	cookie := issued.Result().Cookies()[0]
	if cookie.Name != DeviceCookieName || !cookie.HttpOnly {
		t.Fatalf("device cookie = %+v", cookie)
	}
	withDevice := httptest.NewRequest(http.MethodPost, "/login", nil)
	withDevice.AddCookie(cookie)
	if got := sessions.ClientKey(withDevice); got[:7] != "device:" {
		t.Errorf("device key = %q", got)
	}

	for name, value := range map[string]string{"unsigned": "abc", "forged": "abc.def", "empty id": ".x"} {
		forged := httptest.NewRequest(http.MethodPost, "/login", nil)
		forged.RemoteAddr = "10.0.0.5:4242"
		forged.AddCookie(&http.Cookie{Name: DeviceCookieName, Value: value})
		if got := sessions.ClientKey(forged); got != "ip:10.0.0.5" {
			t.Errorf("%s device cookie: key %q, want the IP", name, got)
		}
	}
}

func TestSafeNext(t *testing.T) {
	for in, want := range map[string]string{
		"/files?q=a":            "/files?q=a",
		"/file?name=a.csv":      "/file?name=a.csv",
		"":                      "/",
		"//evil.example/":       "/",
		`/\evil.example`:        "/",
		"https://evil.example/": "/",
		"javascript:alert(1)":   "/",
		"files":                 "/",
		"/a\r\nSet-Cookie: x":   "/",
	} {
		if got := SafeNext(in); got != want {
			t.Errorf("SafeNext(%q) = %q, want %q", in, got, want)
		}
	}
}
