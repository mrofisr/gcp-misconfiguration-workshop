package portal

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"html/template"
	"io"
	"math"
	"mime"
	"net/http"
	"path"
	"sort"
	"strconv"
	"strings"

	"app/internal/auth"
	"app/internal/objectname"
	"app/internal/storage"
)

const (
	maxUploadBytes = 10 << 20
	maxBodyBytes   = maxUploadBytes + (1 << 20)
	previewBytes   = 64 << 10
	// maxImagePreview is the largest image shown inline on a detail page.
	maxImagePreview = 1 << 20
)

// Upload error messages, shown under the file field.
const (
	msgTooLarge    = "The file is larger than 10 MiB."
	msgNoFile      = "Choose a file to upload."
	msgUnreadable  = "The upload could not be read. Try again."
	msgInvalidName = `This file name can't be stored. Rename it without "..", a leading "/", a "\" or control characters.`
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

	entries := s.activity.Recent()
	if len(entries) > 5 {
		entries = entries[:5]
	}

	s.render(w, r, "dashboard", ViewData{
		Title:   "Dashboard",
		Count:   len(objects),
		Total:   humanSize(total),
		Recent:  recent,
		Kinds:   kindShares(objects),
		Entries: entries,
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

	// Live search refreshes only #results while the user types. Those are
	// not list actions a person took, so they stay out of the feed.
	if r.Header.Get("HX-Target") != "results" {
		s.activity.Add(currentUserName(r), "listed", fmt.Sprintf("%d files", len(objects)))
	}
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

	data := ViewData{
		Title:   object.Name,
		File:    object,
		IsCSV:   isCSVObject(object),
		ViewRaw: r.URL.Query().Get("view") == "raw",
	}
	switch {
	case looksLikeImage(object):
		if err := s.previewImage(r, name, &data); err != nil {
			s.previewFailed(w, r, err)
			return
		}
	case isTextObject(object):
		if err := s.previewText(r, name, &data); err != nil {
			s.previewFailed(w, r, err)
			return
		}
	default:
		data.PreviewKind = "binary"
	}

	s.activity.Add(currentUserName(r), "viewed", name)
	s.render(w, r, "file", data)
}

func (s *Server) previewFailed(w http.ResponseWriter, r *http.Request, err error) {
	if errors.Is(err, storage.ErrNotFound) {
		http.NotFound(w, r)
		return
	}
	s.fail(w, r, "read preview", err)
}

// previewText reads the first 64 KiB. A CSV becomes a table unless the raw
// view was asked for or it does not parse; everything else is numbered lines.
func (s *Server) previewText(r *http.Request, name string, data *ViewData) error {
	reader, _, err := s.store.Read(r.Context(), name)
	if err != nil {
		return err
	}
	defer reader.Close()

	preview, err := io.ReadAll(io.LimitReader(reader, previewBytes+1))
	if err != nil {
		return err
	}
	if len(preview) > previewBytes {
		preview = preview[:previewBytes]
		data.Truncated = true
	}
	text := strings.ToValidUTF8(string(preview), "")
	data.Preview = text
	if data.IsCSV && !data.ViewRaw {
		if table := parseCSV(text, data.Truncated); table != nil {
			data.PreviewKind = "csv"
			data.CSV = table
			return nil
		}
	}
	data.PreviewKind = "text"
	data.Lines = previewLines(text)
	return nil
}

// previewImage embeds a raster image of up to 1 MiB as a data: URI. The type
// comes from the bytes, never from the stored content type, and
// http.DetectContentType never reports SVG, so no markup is ever rendered.
func (s *Server) previewImage(r *http.Request, name string, data *ViewData) error {
	reader, _, err := s.store.Read(r.Context(), name)
	if err != nil {
		return err
	}
	defer reader.Close()

	raw, err := io.ReadAll(io.LimitReader(reader, maxImagePreview+1))
	if err != nil {
		return err
	}
	sniffed := http.DetectContentType(raw)
	switch {
	case !rasterTypes[sniffed]:
		data.PreviewKind = "binary"
	case len(raw) > maxImagePreview:
		data.PreviewKind = "toolarge-image"
	default:
		data.PreviewKind = "image"
		data.ImageURI = template.URL("data:" + sniffed + ";base64," + base64.StdEncoding.EncodeToString(raw))
	}
	return nil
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

// renderUploadError shows message under the upload form's file field and
// keeps status, so 413 and 400 mean what they always did.
func (s *Server) renderUploadError(w http.ResponseWriter, r *http.Request, status int, message string) {
	s.renderStatus(w, r, "upload", ViewData{Title: "Upload", UploadError: message}, status)
}

func (s *Server) handleUpload(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, maxBodyBytes)
	if err := r.ParseMultipartForm(maxBodyBytes); err != nil {
		var tooLarge *http.MaxBytesError
		if errors.As(err, &tooLarge) {
			s.renderUploadError(w, r, http.StatusRequestEntityTooLarge, msgTooLarge)
			return
		}
		s.renderUploadError(w, r, http.StatusBadRequest, msgUnreadable)
		return
	}
	if r.MultipartForm != nil {
		defer r.MultipartForm.RemoveAll()
	}

	file, header, err := r.FormFile("file")
	if err != nil {
		s.renderUploadError(w, r, http.StatusBadRequest, msgNoFile)
		return
	}
	defer file.Close()

	data, err := io.ReadAll(io.LimitReader(file, maxUploadBytes+1))
	if err != nil {
		s.renderUploadError(w, r, http.StatusBadRequest, msgUnreadable)
		return
	}
	if len(data) > maxUploadBytes {
		s.renderUploadError(w, r, http.StatusRequestEntityTooLarge, msgTooLarge)
		return
	}

	name, err := objectname.Validate(strings.TrimSpace(header.Filename))
	if err != nil {
		s.renderUploadError(w, r, http.StatusBadRequest, msgInvalidName)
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
		s.render(w, r, "upload", ViewData{Title: "Upload", Uploaded: name})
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

// Sign-in messages. One message covers an unknown username and a wrong
// password, so the page never reveals which accounts exist.
const (
	msgLoginEmpty = "Enter your username and password."
	msgLoginWrong = "Wrong username or password."
	maxLoginBody  = 4 << 10
)

func (s *Server) handleLogin(w http.ResponseWriter, r *http.Request) {
	if _, ok := auth.UserFrom(r.Context()); ok {
		http.Redirect(w, r, "/", http.StatusSeeOther)
		return
	}
	s.renderLogin(w, r, http.StatusOK, "", r.URL.Query().Get("next"), "")
}

func (s *Server) renderLogin(w http.ResponseWriter, r *http.Request, status int, username, next, message string) {
	data := ViewData{
		Title:         "Sign in",
		LoginError:    message,
		LoginUsername: username,
		Next:          auth.SafeNext(next),
	}
	if s.opts.DevAccounts {
		data.DevCredentials = auth.DevCredentials
	}
	s.renderStatus(w, r, "login", data, status)
}

func (s *Server) handleLoginSubmit(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, maxLoginBody)
	if err := r.ParseForm(); err != nil {
		s.renderLogin(w, r, http.StatusBadRequest, "", "", msgLoginEmpty)
		return
	}
	username := strings.TrimSpace(r.PostFormValue("username"))
	password := r.PostFormValue("password")
	next := r.PostFormValue("next")
	if username == "" || password == "" {
		s.renderLogin(w, r, http.StatusBadRequest, username, next, msgLoginEmpty)
		return
	}

	account, client := strings.ToLower(username), s.sessions.ClientKey(r, username)
	if wait, blocked := s.throttle.Blocked(account, client); blocked {
		minutes := int(math.Ceil(wait.Minutes()))
		w.Header().Set("Retry-After", strconv.Itoa(int(math.Ceil(wait.Seconds()))))
		s.logSignInFailed(r, username, "throttled")
		message := fmt.Sprintf("Too many attempts. Try again in %d minutes.", minutes)
		if minutes == 1 {
			message = "Too many attempts. Try again in 1 minute."
		}
		s.renderLogin(w, r, http.StatusTooManyRequests, username, next, message)
		return
	}

	user, ok := s.opts.Accounts.Authenticate(username, password)
	if !ok {
		s.throttle.Fail(account, client)
		reason := "wrong"
		if _, known := s.opts.Accounts.Lookup(username); !known {
			reason = "unknown"
		}
		s.logSignInFailed(r, username, reason)
		s.renderLogin(w, r, http.StatusUnauthorized, username, next, msgLoginWrong)
		return
	}

	s.throttle.Clear(account, client)
	s.sessions.SetCookie(w, r, user)
	s.sessions.SetDeviceCookie(w, r, user.Name)
	s.activity.Add(user.Name, "signed in", string(user.Role))

	target := auth.SafeNext(next)
	separator := "?"
	if strings.Contains(target, "?") {
		separator = "&"
	}
	http.Redirect(w, r, target+separator+"flash=signed-in", http.StatusSeeOther)
}

// logSignInFailed records a failed sign-in for Cloud Logging. It never logs
// the password, and it logs the username only when it is a configured
// account: people sometimes type their password into the username field.
func (s *Server) logSignInFailed(r *http.Request, username, reason string) {
	name := "(not an account)"
	if user, ok := s.opts.Accounts.Lookup(username); ok {
		name = user.Name
	}
	s.logger.WarnContext(r.Context(), "sign-in failed", "username", name, "reason", reason)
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
