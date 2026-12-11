package portal

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"path"
	"sort"
	"strings"

	"app/internal/auth"
	"app/internal/objectname"
	"app/internal/storage"
)

const (
	maxUploadBytes = 10 << 20
	maxBodyBytes   = maxUploadBytes + (1 << 20)
	previewBytes   = 64 << 10
)

func currentUserName(r *http.Request) string {
	if user, ok := auth.UserFrom(r.Context()); ok {
		return user.Name
	}
	return ""
}

func (s *Server) handleDashboard(w http.ResponseWriter, r *http.Request) {
	objects, err := s.store.List(r.Context())
	if err != nil {
		s.fail(w, r, "list objects", err)
		return
	}

	sort.SliceStable(objects, func(i, j int) bool {
		return objects[i].Updated.After(objects[j].Updated)
	})

	recent := objects
	if len(recent) > 5 {
		recent = recent[:5]
	}
	var total int64
	for _, object := range objects {
		total += object.Size
	}

	s.render(w, r, "dashboard", ViewData{
		Title:  "Dashboard",
		Count:  len(objects),
		Total:  humanSize(total),
		Recent: recent,
	})
}

func (s *Server) handleFiles(w http.ResponseWriter, r *http.Request) {
	objects, err := s.store.List(r.Context())
	if err != nil {
		s.fail(w, r, "list objects", err)
		return
	}

	query := strings.TrimSpace(r.URL.Query().Get("q"))
	if query != "" {
		needle := strings.ToLower(query)
		filtered := objects[:0]
		for _, object := range objects {
			if strings.Contains(strings.ToLower(object.Name), needle) {
				filtered = append(filtered, object)
			}
		}
		objects = filtered
	}

	sortParam := r.URL.Query().Get("sort")
	switch sortParam {
	case "size":
		sort.SliceStable(objects, func(i, j int) bool {
			return objects[i].Size > objects[j].Size
		})
	case "updated":
		sort.SliceStable(objects, func(i, j int) bool {
			return objects[i].Updated.After(objects[j].Updated)
		})
	default:
		sortParam = "name"
		sortByName(objects)
	}

	s.activity.Add(currentUserName(r), "listed", fmt.Sprintf("%d files", len(objects)))
	s.render(w, r, "files", ViewData{
		Title: "Files",
		Files: objects,
		Query: query,
		Sort:  sortParam,
	})
}

// objectName validates the name from the request and writes HTTP 400 when it
// is unsafe. Storage is never contacted for a rejected name.
func objectName(w http.ResponseWriter, raw string) (string, bool) {
	name, err := objectname.Validate(raw)
	if err != nil {
		http.Error(w, "invalid object name", http.StatusBadRequest)
		return "", false
	}
	return name, true
}

func (s *Server) handleFile(w http.ResponseWriter, r *http.Request) {
	name, ok := objectName(w, r.URL.Query().Get("name"))
	if !ok {
		return
	}

	object, err := s.store.Stat(r.Context(), name)
	if errors.Is(err, storage.ErrNotFound) {
		http.NotFound(w, r)
		return
	}
	if err != nil {
		s.fail(w, r, "stat object", err)
		return
	}

	data := ViewData{Title: object.Name, File: object}
	if isTextObject(object) {
		reader, _, err := s.store.Read(r.Context(), name)
		if errors.Is(err, storage.ErrNotFound) {
			http.NotFound(w, r)
			return
		}
		if err != nil {
			s.fail(w, r, "read object", err)
			return
		}
		defer reader.Close()

		preview, err := io.ReadAll(io.LimitReader(reader, previewBytes+1))
		if err != nil {
			s.fail(w, r, "read preview", err)
			return
		}
		if len(preview) > previewBytes {
			data.Preview = string(preview[:previewBytes]) + "\n\n… preview truncated …"
		} else {
			data.Preview = string(preview)
		}
	} else {
		data.Binary = true
	}

	s.activity.Add(currentUserName(r), "viewed", name)
	s.render(w, r, "file", data)
}

func (s *Server) handleDownload(w http.ResponseWriter, r *http.Request) {
	name, ok := objectName(w, r.URL.Query().Get("name"))
	if !ok {
		return
	}

	reader, object, err := s.store.Read(r.Context(), name)
	if errors.Is(err, storage.ErrNotFound) {
		http.NotFound(w, r)
		return
	}
	if err != nil {
		s.fail(w, r, "read object", err)
		return
	}
	defer reader.Close()

	contentType := object.ContentType
	if contentType == "" {
		contentType = "application/octet-stream"
	}
	w.Header().Set("Content-Type", contentType)
	w.Header().Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": path.Base(name)}))
	s.activity.Add(currentUserName(r), "downloaded", name)
	if _, err := io.Copy(w, reader); err != nil {
		s.logger.Warn("download interrupted", "error", err.Error())
	}
}

func (s *Server) handleUploadForm(w http.ResponseWriter, r *http.Request) {
	s.render(w, r, "upload", ViewData{Title: "Upload"})
}

func (s *Server) handleUpload(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, maxBodyBytes)
	if err := r.ParseMultipartForm(maxBodyBytes); err != nil {
		var tooLarge *http.MaxBytesError
		if errors.As(err, &tooLarge) {
			http.Error(w, "upload is larger than 10 MiB", http.StatusRequestEntityTooLarge)
			return
		}
		http.Error(w, "invalid upload form", http.StatusBadRequest)
		return
	}
	if r.MultipartForm != nil {
		defer r.MultipartForm.RemoveAll()
	}

	file, header, err := r.FormFile("file")
	if err != nil {
		http.Error(w, "choose a file to upload", http.StatusBadRequest)
		return
	}
	defer file.Close()

	data, err := io.ReadAll(io.LimitReader(file, maxUploadBytes+1))
	if err != nil {
		http.Error(w, "could not read upload", http.StatusBadRequest)
		return
	}
	if len(data) > maxUploadBytes {
		http.Error(w, "upload is larger than 10 MiB", http.StatusRequestEntityTooLarge)
		return
	}

	name, ok := objectName(w, strings.TrimSpace(header.Filename))
	if !ok {
		return
	}

	contentType := header.Header.Get("Content-Type")
	if contentType == "" {
		contentType = http.DetectContentType(data)
	}
	if err := s.store.Write(r.Context(), name, bytes.NewReader(data), contentType); err != nil {
		s.fail(w, r, "write object", err)
		return
	}
	s.activity.Add(currentUserName(r), "uploaded", name)

	if r.Header.Get("HX-Request") == "true" {
		s.render(w, r, "upload", ViewData{
			Title: "Upload",
			Flash: fmt.Sprintf("Uploaded %s.", name),
		})
		return
	}
	http.Redirect(w, r, "/files?flash=uploaded", http.StatusSeeOther)
}

func (s *Server) handleActivity(w http.ResponseWriter, r *http.Request) {
	s.render(w, r, "activity", ViewData{
		Title:   "Activity",
		Entries: s.activity.Recent(),
	})
}

func (s *Server) handleAdmin(w http.ResponseWriter, r *http.Request) {
	objects, err := s.store.List(r.Context())
	if err != nil {
		s.fail(w, r, "list objects", err)
		return
	}
	sortByName(objects)
	s.render(w, r, "admin", ViewData{
		Title: "Admin",
		Files: objects,
	})
}

func (s *Server) handleAdminDelete(w http.ResponseWriter, r *http.Request) {
	name, ok := objectName(w, r.FormValue("name"))
	if !ok {
		return
	}

	err := s.store.Delete(r.Context(), name)
	if errors.Is(err, storage.ErrNotFound) {
		http.NotFound(w, r)
		return
	}
	if err != nil {
		s.fail(w, r, "delete object", err)
		return
	}
	s.activity.Add(currentUserName(r), "deleted", name)

	if r.Header.Get("HX-Request") == "true" {
		objects, err := s.store.List(r.Context())
		if err != nil {
			s.fail(w, r, "list objects", err)
			return
		}
		sortByName(objects)
		s.render(w, r, "admin", ViewData{
			Title: "Admin",
			Files: objects,
			Flash: fmt.Sprintf("Deleted %s.", name),
		})
		return
	}
	http.Redirect(w, r, "/admin?flash=deleted", http.StatusSeeOther)
}

func (s *Server) handleLogin(w http.ResponseWriter, r *http.Request) {
	s.render(w, r, "login", ViewData{Title: "Sign in", DemoUsers: auth.DemoUsers})
}

func (s *Server) handleLoginSubmit(w http.ResponseWriter, r *http.Request) {
	user, ok := auth.LookupDemoUser(r.FormValue("user"))
	if !ok {
		http.Error(w, "choose one of the listed demo users", http.StatusBadRequest)
		return
	}
	s.sessions.SetCookie(w, r, user)
	s.activity.Add(user.Name, "signed in", string(user.Role))
	http.Redirect(w, r, "/?flash=signed-in", http.StatusSeeOther)
}

func (s *Server) handleLogout(w http.ResponseWriter, r *http.Request) {
	s.sessions.ClearCookie(w, r)
	http.Redirect(w, r, "/login?flash=signed-out", http.StatusSeeOther)
}

// handleHealth answers liveness checks. It reveals no configuration.
func (s *Server) handleHealth(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]string{"status": "ok"})
}

func (s *Server) fail(w http.ResponseWriter, r *http.Request, action string, err error) {
	s.logger.ErrorContext(r.Context(), "request failed", "action", action, "error", err.Error())
	http.Error(w, "the portal could not complete that request", http.StatusInternalServerError)
}

func sortByName(objects []storage.Object) {
	sort.SliceStable(objects, func(i, j int) bool {
		return strings.ToLower(objects[i].Name) < strings.ToLower(objects[j].Name)
	})
}

func isTextObject(object storage.Object) bool {
	contentType := strings.ToLower(object.ContentType)
	if contentType == "" {
		return true
	}
	if index := strings.Index(contentType, ";"); index >= 0 {
		contentType = contentType[:index]
	}
	return strings.HasPrefix(contentType, "text/") ||
		strings.Contains(contentType, "json") ||
		strings.Contains(contentType, "xml") ||
		strings.Contains(contentType, "yaml") ||
		strings.Contains(contentType, "javascript") ||
		strings.Contains(contentType, "csv")
}
