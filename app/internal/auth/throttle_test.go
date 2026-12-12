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
		if _, blocked := throttle.Blocked("ayu", "ip:1"); blocked {
			t.Fatalf("blocked after %d failures", i)
		}
		throttle.Fail("ayu", "ip:1")
	}
	wait, blocked := throttle.Blocked("ayu", "ip:1")
	if !blocked || wait != ThrottleWindow {
		t.Errorf("after 5 failures: blocked %v wait %v", blocked, wait)
	}
	if _, blocked := throttle.Blocked("ayu", "ip:2"); blocked {
		t.Errorf("another client is blocked")
	}

	now = now.Add(ThrottleWindow)
	if _, blocked := throttle.Blocked("ayu", "ip:1"); blocked {
		t.Errorf("still blocked after the window")
	}

	throttle.Fail("bima", "ip:1")
	throttle.Clear("bima", "ip:1")
	if throttle.Len() != 0 || len(throttle.clients) != 0 {
		t.Errorf("Clear left %d keys, %d clients", throttle.Len(), len(throttle.clients))
	}

	// The table cap evicts the oldest key.
	throttle.limit = 3
	for i := 0; i < 5; i++ {
		now = now.Add(time.Second)
		throttle.Fail(fmt.Sprintf("user%d", i), fmt.Sprintf("ip:%d", i))
	}
	if throttle.Len() != 3 {
		t.Errorf("cap: %d keys, want 3", throttle.Len())
	}
	if _, ok := throttle.entries[throttleKey{"user0", "ip:0"}]; ok {
		t.Errorf("cap kept the oldest key")
	}
}

func TestThrottleFloodStaysWithTheFlooder(t *testing.T) {
	throttle := NewThrottle()
	now := time.Date(2026, 12, 12, 9, 0, 0, 0, time.UTC)
	throttle.SetClock(func() time.Time { return now })

	for i := 0; i < ThrottleMaxFailures; i++ {
		throttle.Fail("ayu", "ip:attacker")
	}
	// The attacker cycles made-up usernames, each until it locks.
	for i := 0; i < 1000; i++ {
		now = now.Add(time.Millisecond)
		for j := 0; j < ThrottleMaxFailures; j++ {
			throttle.Fail(fmt.Sprintf("fake%d", i), "ip:attacker")
		}
	}
	if throttle.Len() > ThrottleMaxKeysPerClient {
		t.Errorf("one client holds %d keys, want at most %d", throttle.Len(), ThrottleMaxKeysPerClient)
	}
	if _, blocked := throttle.Blocked("ayu", "ip:attacker"); !blocked {
		t.Errorf("the flood unlocked ayu for the attacker")
	}
	if _, blocked := throttle.Blocked("fake9999", "ip:attacker"); !blocked {
		t.Errorf("a client over its key cap may keep trying new usernames")
	}
	for _, account := range []string{"ayu", "bima"} {
		if _, blocked := throttle.Blocked(account, "ip:presenter"); blocked {
			t.Errorf("the flood locked %s out for another client", account)
		}
	}
}

func TestClientKey(t *testing.T) {
	sessions := NewSessions(testKey, testAccounts)

	plain := httptest.NewRequest(http.MethodPost, "/login", nil)
	plain.RemoteAddr = "10.0.0.5:4242"
	if got := sessions.ClientKey(plain, "ayu"); got != "ip:10.0.0.5" {
		t.Errorf("RemoteAddr key = %q", got)
	}

	forwarded := httptest.NewRequest(http.MethodPost, "/login", nil)
	forwarded.Header.Set("X-Forwarded-For", "6.6.6.6, 203.0.113.9")
	if got := sessions.ClientKey(forwarded, "ayu"); got != "ip:203.0.113.9" {
		t.Errorf("X-Forwarded-For key = %q", got)
	}

	issued := httptest.NewRecorder()
	sessions.SetDeviceCookie(issued, plain, "bima")
	cookie := issued.Result().Cookies()[0]
	if cookie.Name != DeviceCookieName || !cookie.HttpOnly {
		t.Fatalf("device cookie = %+v", cookie)
	}
	withDevice := httptest.NewRequest(http.MethodPost, "/login", nil)
	withDevice.RemoteAddr = "10.0.0.5:4242"
	withDevice.AddCookie(cookie)
	if got := sessions.ClientKey(withDevice, "BIMA"); got[:7] != "device:" {
		t.Errorf("device key for its own account = %q", got)
	}
	// A device earned by signing in as bima buys no extra attempts at ayu.
	if got := sessions.ClientKey(withDevice, "ayu"); got != "ip:10.0.0.5" {
		t.Errorf("bima's device used for ayu: key %q, want the IP", got)
	}

	for name, value := range map[string]string{"unsigned": "abc", "forged": "abc.def", "empty id": ".x"} {
		forged := httptest.NewRequest(http.MethodPost, "/login", nil)
		forged.RemoteAddr = "10.0.0.5:4242"
		forged.AddCookie(&http.Cookie{Name: DeviceCookieName, Value: value})
		if got := sessions.ClientKey(forged, "ayu"); got != "ip:10.0.0.5" {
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
