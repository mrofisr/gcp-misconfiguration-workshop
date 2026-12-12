// Package portal implements the HimaDocs HTMX document portal.
package portal

import (
	"errors"
	"html/template"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"app/internal/auth"
	"app/internal/storage"
)

// AppName is the product name shown in the page header.
const AppName = "HimaDocs"

// Options are the portal's runtime settings.
type Options struct {
	// BucketName is shown to signed-in users. It is never exposed anonymously.
	BucketName string
	// Dev turns on the "local development" badge.
	Dev bool
	// Accounts are the identities that may sign in.
	Accounts *auth.Accounts
	// DevAccounts shows the dev credentials on the sign-in page. It is set
	// only when the fixed dev accounts are in use.
	DevAccounts bool
}

// Server owns the portal routes, templates, and activity feed.
type Server struct {
	store    storage.ObjectStore
	sessions *auth.Sessions
	opts     Options
	logger   *slog.Logger
	activity *ActivityLog
	throttle *auth.Throttle
	pages    map[string]*template.Template
	static   http.Handler
	handler  http.Handler
	now      func() time.Time
}

// New builds a portal server around an object store and a session codec.
func New(store storage.ObjectStore, sessions *auth.Sessions, opts Options, logger *slog.Logger) (*Server, error) {
	if opts.Accounts == nil {
		return nil, errors.New("portal: no accounts configured")
	}
	if logger == nil {
		logger = slog.New(slog.DiscardHandler)
	}
	s := &Server{
		store:    store,
		sessions: sessions,
		opts:     opts,
		logger:   logger,
		activity: NewActivityLog(20),
		throttle: auth.NewThrottle(),
		now:      time.Now,
	}
	if err := s.loadTemplates(); err != nil {
		return nil, err
	}
	s.routes()
	return s, nil
}

// Handler returns the portal's HTTP handler with every middleware applied.
func (s *Server) Handler() http.Handler {
	return s.handler
}

func (s *Server) routes() {
	editor := func(h http.HandlerFunc) http.Handler { return auth.RequireRole(auth.Editor, h) }

	// Document routes. The whole mux sits behind auth.RequireUser, so a new
	// document route cannot be reached signed out by accident.
	data := http.NewServeMux()
	data.HandleFunc("GET /{$}", s.handleDashboard)
	data.HandleFunc("GET /files", s.handleFiles)
	data.HandleFunc("GET /file", s.handleFile)
	data.HandleFunc("GET /download", s.handleDownload)
	data.HandleFunc("GET /activity", s.handleActivity)
	data.HandleFunc("GET /admin", s.handleAdmin)
	data.Handle("GET /upload", editor(s.handleUploadForm))
	data.Handle("POST /upload", editor(s.handleUpload))
	data.Handle("POST /admin/delete", editor(s.handleAdminDelete))

	mux := http.NewServeMux()
	mux.Handle("/", auth.RequireUser(data))
	mux.HandleFunc("GET /login", s.handleLogin)
	mux.HandleFunc("POST /login", s.handleLoginSubmit)
	mux.HandleFunc("POST /logout", s.handleLogout)
	// Cloud Run reserves /healthz, so the health check lives at /health.
	mux.HandleFunc("GET /health", s.handleHealth)
	mux.Handle("GET /static/", http.StripPrefix("/static/", cacheFonts(s.static)))

	// Outermost first: identify the user, log the request, add security
	// headers, then reject cross-origin state changes.
	var handler http.Handler = http.NewCrossOriginProtection().Handler(mux)
	handler = securityHeaders(handler)
	handler = requestLog(s.logger, handler)
	s.handler = s.sessions.Identify(handler)
}

// cacheFonts marks the vendored fonts as immutable. Their file names carry
// the font version, so an update changes the URL. Other static files keep
// the default caching.
func cacheFonts(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "fonts/") {
			w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
		}
		next.ServeHTTP(w, r)
	})
}
