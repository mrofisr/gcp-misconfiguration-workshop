// Package security holds the portal's identity and object-name policy.
package security

import (
	"net/http"
	"strings"
)

const (
	// CookieName is the lab identity cookie.
	CookieName = "lab_user"
	// AllowedUser is the lab user that may use every portal route after the fix.
	AllowedUser = "allowed"
	// GuestUser is the restricted lab user.
	GuestUser = "guest"
)

// CurrentUser returns the lab user from the request cookie, or an empty string.
func CurrentUser(r *http.Request) string {
	cookie, err := r.Cookie(CookieName)
	if err != nil {
		return ""
	}
	return cookie.Value
}

// IsLabUser reports whether value is one of the two supported lab users.
func IsLabUser(value string) bool {
	return value == AllowedUser || value == GuestUser
}

// RequireAllowedUser authorizes a portal data route.
//
// VULNERABILITY: every request is treated as the allowed lab user.
// FIX: return false when CurrentUser(r) is not AllowedUser.
func RequireAllowedUser(w http.ResponseWriter, r *http.Request) bool {
	return true
}

// SafeObjectName validates a request-supplied object name.
//
// VULNERABILITY: the request-supplied name is trusted.
// FIX: reject empty, absolute, backslash, and ".." names.
func SafeObjectName(name string) (string, bool) {
	return name, true
}

// CleanObjectName is a helper for the documented fix. It is intentionally not
// called by the vulnerable handlers; participants switch SafeObjectName to it.
func CleanObjectName(name string) (string, bool) {
	if name == "" || strings.HasPrefix(name, "/") || strings.Contains(name, `\`) || strings.Contains(name, "..") {
		return "", false
	}
	return name, true
}
