package portal

import (
	"bytes"
	"embed"
	"fmt"
	"html/template"
	"io/fs"
	"net/http"
	"strings"
	"time"

	"app/internal/auth"
	"app/internal/storage"
)

//go:embed templates/*.html
var templateFiles embed.FS

// static/htmx.min.js is htmx 2.0.11, vendored so the portal loads no script
// from a third-party CDN.
//
//go:embed static/*
var staticFiles embed.FS

// ViewData is the shared data passed to every page or fragment.
type ViewData struct {
	AppName  string
	Title    string
	Active   string
	User     auth.User
	SignedIn bool
	CanEdit  bool
	Dev      bool
	Bucket   string
	Flash    string
	Count    int
	Total    string
	Recent   []storage.Object
	Files    []storage.Object
	Query    string
	Sort     string
	File     storage.Object
	Preview  string
	Binary   bool
	Entries  []ActivityEntry
	// Sign-in page.
	LoginError     string
	LoginUsername  string
	Next           string
	DevCredentials []auth.DevCredential

	// Fragment is set for HTMX requests; NavOOB also swaps the nav out of
	// band so its current-page mark follows a partial navigation.
	Fragment bool
	NavOOB   bool
	// Now is the render time, for relative times.
	Now time.Time

	Kinds       []KindShare
	Uploaded    string
	UploadError string

	// File detail preview: PreviewKind is csv, text, image, toolarge-image
	// or binary.
	PreviewKind string
	Lines       []string
	Truncated   bool
	CSV         *CSVPreview
	IsCSV       bool
	ViewRaw     bool
	ImageURI    template.URL
}

var templateFuncs = template.FuncMap{
	"humanSize": humanSize,
	"kind":      kindOf,
	"ago":       ago,
	"initials":  initials,
	"highlight": highlight,
	"slug":      slug,
	"pct":       pct,
	"inc":       func(i int) int { return i + 1 },
	"iso": func(t time.Time) string {
		return t.UTC().Format(time.RFC3339)
	},
	"formatTime": func(t time.Time) string {
		if t.IsZero() {
			return "unknown"
		}
		return t.UTC().Format("2006-01-02 15:04 UTC")
	},
}

func (s *Server) loadTemplates() error {
	views, err := fs.Glob(templateFiles, "templates/*.html")
	if err != nil {
		return err
	}

	s.pages = make(map[string]*template.Template)
	for _, path := range views {
		name := strings.TrimSuffix(strings.TrimPrefix(path, "templates/"), ".html")
		if name == "layout" || name == "partials" {
			continue
		}
		page, err := template.New(name).Funcs(templateFuncs).ParseFS(
			templateFiles,
			"templates/layout.html",
			"templates/partials.html",
			path,
		)
		if err != nil {
			return fmt.Errorf("parse %s: %w", path, err)
		}
		s.pages[name] = page
	}
	if len(s.pages) == 0 {
		return fmt.Errorf("no page templates found")
	}

	staticRoot, err := fs.Sub(staticFiles, "static")
	if err != nil {
		return err
	}
	s.static = http.FileServer(http.FS(staticRoot))
	return nil
}

func (s *Server) render(w http.ResponseWriter, r *http.Request, view string, data ViewData) {
	s.renderStatus(w, r, view, data, http.StatusOK)
}

// renderStatus renders view with status. HTMX requests get the "fragment"
// template: the page title, the content and, when the request targets #main
// (or names no target), the nav swapped out of band.
func (s *Server) renderStatus(w http.ResponseWriter, r *http.Request, view string, data ViewData, status int) {
	page, ok := s.pages[view]
	if !ok {
		http.Error(w, "unknown view", http.StatusInternalServerError)
		return
	}

	data.AppName = AppName
	data.Dev = s.opts.Dev
	data.Active = view
	data.Now = s.now()
	if user, ok := auth.UserFrom(r.Context()); ok {
		data.User = user
		data.SignedIn = true
		data.CanEdit = user.CanEdit()
		data.Bucket = s.opts.BucketName
	}
	if data.Flash == "" {
		data.Flash = flashMessage(r.URL.Query().Get("flash"))
	}

	templateName := "layout"
	if r.Header.Get("HX-Request") == "true" {
		templateName = "fragment"
		data.Fragment = true
		target := r.Header.Get("HX-Target")
		data.NavOOB = target == "" || target == "main"
	}

	var buf bytes.Buffer
	if err := page.ExecuteTemplate(&buf, templateName, data); err != nil {
		s.logger.Error("render failed", "view", view, "error", err.Error())
		http.Error(w, "render failed", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(status)
	_, _ = buf.WriteTo(w)
}

func flashMessage(key string) string {
	switch key {
	case "uploaded":
		return "Upload complete."
	case "deleted":
		return "Document deleted."
	case "signed-in":
		return "Signed in."
	case "signed-out":
		return "Signed out."
	default:
		return ""
	}
}

func humanSize(size int64) string {
	const unit = 1024
	if size < unit {
		return fmt.Sprintf("%d B", size)
	}
	div, exp := int64(unit), 0
	for n := size / unit; n >= unit; n /= unit {
		div *= unit
		exp++
	}
	return fmt.Sprintf("%.1f %ciB", float64(size)/float64(div), "KMGTPE"[exp])
}
