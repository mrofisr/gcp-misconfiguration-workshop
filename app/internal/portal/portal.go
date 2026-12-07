// Package portal implements the lab's HTMX document portal.
package portal

import (
	"html/template"
	"net/http"

	"app/internal/security"
	"app/internal/storage"
)

// Config is the portal's runtime configuration.
type Config struct {
	BucketName          string
	ServiceAccountEmail string
}

// Server owns the portal routes, templates, and activity feed.
type Server struct {
	store    storage.ObjectStore
	config   Config
	activity *ActivityLog
	pages    map[string]*template.Template
	static   http.Handler
	mux      *http.ServeMux
}

// New builds a portal server around an object store.
func New(store storage.ObjectStore, cfg Config) (*Server, error) {
	s := &Server{
		store:    store,
		config:   cfg,
		activity: NewActivityLog(20),
	}
	if err := s.loadTemplates(); err != nil {
		return nil, err
	}
	s.routes()
	return s, nil
}

// Handler returns the portal's HTTP handler.
func (s *Server) Handler() http.Handler {
	return s.mux
}

func (s *Server) routes() {
	mux := http.NewServeMux()

	// Every data route is registered on this mux, and the whole mux is wrapped
	// in the single authorization helper. A new data route cannot bypass it.
	data := http.NewServeMux()
	data.HandleFunc("GET /{$}", s.handleDashboard)
	data.HandleFunc("GET /files", s.handleFiles)
	data.HandleFunc("GET /file", s.handleFile)
	data.HandleFunc("GET /download", s.handleDownload)
	data.HandleFunc("GET /upload", s.handleUploadForm)
	data.HandleFunc("POST /upload", s.handleUpload)
	data.HandleFunc("GET /activity", s.handleActivity)
	data.HandleFunc("GET /admin", s.handleAdmin)
	data.HandleFunc("POST /admin/delete", s.handleAdminDelete)
	mux.Handle("/", s.protected(data.ServeHTTP))

	mux.HandleFunc("GET /login", s.handleLogin)
	mux.HandleFunc("POST /login", s.handleLoginSubmit)
	mux.HandleFunc("POST /logout", s.handleLogout)
	// Cloud Run reserves the exact /healthz path, so /health is the
	// reachable health endpoint. /healthz stays as a local alias.
	mux.HandleFunc("GET /health", s.handleHealth)
	mux.HandleFunc("GET /healthz", s.handleHealth)

	mux.Handle("GET /static/", http.StripPrefix("/static/", s.static))
	s.mux = mux
}

// protected is the single authorization choke point for portal data routes.
func (s *Server) protected(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !security.RequireAllowedUser(w, r) {
			return
		}
		next(w, r)
	}
}
