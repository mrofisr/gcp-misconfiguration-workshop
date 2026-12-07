package security

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestCurrentUser(t *testing.T) {
	request := httptest.NewRequest(http.MethodGet, "/", nil)
	if got := CurrentUser(request); got != "" {
		t.Fatalf("CurrentUser() without a cookie = %q, want empty", got)
	}

	request.AddCookie(&http.Cookie{Name: CookieName, Value: AllowedUser})
	if got := CurrentUser(request); got != AllowedUser {
		t.Fatalf("CurrentUser() = %q, want %q", got, AllowedUser)
	}
}

func TestIsLabUser(t *testing.T) {
	for _, value := range []string{AllowedUser, GuestUser} {
		if !IsLabUser(value) {
			t.Errorf("IsLabUser(%q) = false, want true", value)
		}
	}
	for _, value := range []string{"", "admin", "ALLOWED"} {
		if IsLabUser(value) {
			t.Errorf("IsLabUser(%q) = true, want false", value)
		}
	}
}

func TestCleanObjectNameIsTheDocumentedFix(t *testing.T) {
	valid := []string{"notes.txt", "folder/report.pdf", "a-b_c.txt"}
	for _, name := range valid {
		if got, ok := CleanObjectName(name); !ok || got != name {
			t.Errorf("CleanObjectName(%q) = (%q, %v), want (%q, true)", name, got, ok, name)
		}
	}

	invalid := []string{"", "/etc/passwd", `..\secret.txt`, "../secret.txt", `folder\file.txt`}
	for _, name := range invalid {
		if _, ok := CleanObjectName(name); ok {
			t.Errorf("CleanObjectName(%q) accepted an unsafe name", name)
		}
	}
}
