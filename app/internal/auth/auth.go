// Package auth holds the portal's accounts, password checks, signed
// sessions, sign-in throttling, and route guards.
package auth

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// Role is what an account may do.
type Role string

const (
	// Viewer may browse, preview, and download.
	Viewer Role = "viewer"
	// Editor may also upload and delete.
	Editor Role = "editor"
)

// CookieName is the session cookie name.
const CookieName = "portal_session"

// SessionTTL is how long a session stays valid after sign-in.
const SessionTTL = 8 * time.Hour

// User is a signed-in identity.
type User struct {
	Name string
	Role Role
}

// CanEdit reports whether the user may upload and delete.
func (u User) CanEdit() bool { return u.Role == Editor }

// Sessions signs and verifies session cookies with an HMAC-SHA256 key.
type Sessions struct {
	key      []byte
	accounts *Accounts
	now      func() time.Time
}

// NewSessions returns a session codec using key. A session is valid only for
// an account in accounts with the same role.
func NewSessions(key []byte, accounts *Accounts) *Sessions {
	return &Sessions{key: append([]byte(nil), key...), accounts: accounts, now: time.Now}
}

// SetClock replaces the clock; tests use it to check expiry.
func (s *Sessions) SetClock(now func() time.Time) { s.now = now }

// Encode returns the signed cookie value for user, issued now.
func (s *Sessions) Encode(user User) string {
	payload := user.Name + "|" + string(user.Role) + "|" + strconv.FormatInt(s.now().Unix(), 10)
	return b64(payload) + "." + b64(string(s.sign(payload)))
}

// Decode verifies value and returns its user. Tampered or expired sessions,
// and sessions for an account that no longer exists or whose role changed,
// return false. Anyone holding the session key can still sign a valid
// cookie without a password: that is why the key must stay secret.
func (s *Sessions) Decode(value string) (User, bool) {
	encodedPayload, encodedSig, ok := strings.Cut(value, ".")
	if !ok {
		return User{}, false
	}
	payload, err := base64.RawURLEncoding.DecodeString(encodedPayload)
	if err != nil {
		return User{}, false
	}
	sig, err := base64.RawURLEncoding.DecodeString(encodedSig)
	if err != nil || !hmac.Equal(sig, s.sign(string(payload))) {
		return User{}, false
	}

	parts := strings.Split(string(payload), "|")
	if len(parts) != 3 {
		return User{}, false
	}
	issued, err := strconv.ParseInt(parts[2], 10, 64)
	if err != nil {
		return User{}, false
	}
	age := s.now().Sub(time.Unix(issued, 0))
	if age < 0 || age > SessionTTL {
		return User{}, false
	}
	user, ok := s.accounts.Lookup(parts[0])
	if !ok || string(user.Role) != parts[1] {
		return User{}, false
	}
	return user, true
}

func (s *Sessions) sign(payload string) []byte {
	mac := hmac.New(sha256.New, s.key)
	mac.Write([]byte(payload))
	return mac.Sum(nil)
}

func b64(value string) string {
	return base64.RawURLEncoding.EncodeToString([]byte(value))
}

// SetCookie signs user in on the response.
func (s *Sessions) SetCookie(w http.ResponseWriter, r *http.Request, user User) {
	http.SetCookie(w, &http.Cookie{
		Name:     CookieName,
		Value:    s.Encode(user),
		Path:     "/",
		MaxAge:   int(SessionTTL / time.Second),
		HttpOnly: true,
		Secure:   isHTTPS(r),
		SameSite: http.SameSiteLaxMode,
	})
}

// ClearCookie signs the browser out.
func (s *Sessions) ClearCookie(w http.ResponseWriter, r *http.Request) {
	http.SetCookie(w, &http.Cookie{
		Name:     CookieName,
		Value:    "",
		Path:     "/",
		MaxAge:   -1,
		HttpOnly: true,
		Secure:   isHTTPS(r),
		SameSite: http.SameSiteLaxMode,
	})
}

// isHTTPS reports whether the browser reached us over HTTPS. Cloud Run ends
// TLS in front of the container and sets X-Forwarded-Proto.
func isHTTPS(r *http.Request) bool {
	return r.TLS != nil || strings.EqualFold(r.Header.Get("X-Forwarded-Proto"), "https")
}

type userKey struct{}

// Identify reads the session cookie and stores any valid user in the request
// context. It never rejects a request.
func (s *Sessions) Identify(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if cookie, err := r.Cookie(CookieName); err == nil {
			if user, ok := s.Decode(cookie.Value); ok {
				r = r.WithContext(context.WithValue(r.Context(), userKey{}, user))
			}
		}
		next.ServeHTTP(w, r)
	})
}

// UserFrom returns the signed-in user, if any.
func UserFrom(ctx context.Context) (User, bool) {
	user, ok := ctx.Value(userKey{}).(User)
	return user, ok
}

// LoginPath is where signed-out visitors are sent.
const LoginPath = "/login"

// RequireUser lets only signed-in users through. Browsers are redirected to
// the sign-in page, with the page they asked for in "next" on GET; HTMX
// requests get 401 with HX-Redirect.
func RequireUser(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if _, ok := UserFrom(r.Context()); !ok {
			if r.Header.Get("HX-Request") == "true" {
				w.Header().Set("HX-Redirect", LoginPath)
				http.Error(w, "sign in required", http.StatusUnauthorized)
				return
			}
			target := LoginPath
			if r.Method == http.MethodGet && r.URL.RequestURI() != "/" {
				target += "?next=" + url.QueryEscape(r.URL.RequestURI())
			}
			http.Redirect(w, r, target, http.StatusSeeOther)
			return
		}
		next.ServeHTTP(w, r)
	})
}

// RequireRole lets through only signed-in users with role. Use it inside
// RequireUser.
func RequireRole(role Role, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		user, ok := UserFrom(r.Context())
		if !ok || user.Role != role {
			http.Error(w, "your role cannot do this", http.StatusForbidden)
			return
		}
		next.ServeHTTP(w, r)
	})
}
