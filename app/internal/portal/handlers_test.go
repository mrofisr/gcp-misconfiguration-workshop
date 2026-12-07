package portal

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"app/internal/storage"
)

type fakeStore struct {
	mu      sync.Mutex
	objects map[string]storage.Object
	data    map[string][]byte
}

func newFakeStore() *fakeStore {
	return &fakeStore{
		objects: make(map[string]storage.Object),
		data:    make(map[string][]byte),
	}
}

func (f *fakeStore) add(name, contentType string, data []byte) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.objects[name] = storage.Object{
		Name:        name,
		Size:        int64(len(data)),
		Updated:     time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC),
		ContentType: contentType,
	}
	f.data[name] = append([]byte(nil), data...)
}

func (f *fakeStore) List(context.Context) ([]storage.Object, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	objects := make([]storage.Object, 0, len(f.objects))
	for _, object := range f.objects {
		objects = append(objects, object)
	}
	return objects, nil
}

func (f *fakeStore) Stat(_ context.Context, name string) (storage.Object, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	object, ok := f.objects[name]
	if !ok {
		return storage.Object{}, storage.ErrNotFound
	}
	return object, nil
}

func (f *fakeStore) Read(_ context.Context, name string) (io.ReadCloser, storage.Object, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	object, ok := f.objects[name]
	if !ok {
		return nil, storage.Object{}, storage.ErrNotFound
	}
	return io.NopCloser(bytes.NewReader(f.data[name])), object, nil
}

func (f *fakeStore) Write(_ context.Context, name string, r io.Reader, contentType string) error {
	data, err := io.ReadAll(r)
	if err != nil {
		return err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	f.objects[name] = storage.Object{
		Name:        name,
		Size:        int64(len(data)),
		Updated:     time.Now().UTC(),
		ContentType: contentType,
	}
	f.data[name] = data
	return nil
}

func (f *fakeStore) Delete(_ context.Context, name string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if _, ok := f.objects[name]; !ok {
		return storage.ErrNotFound
	}
	delete(f.objects, name)
	delete(f.data, name)
	return nil
}

func newTestServer(t *testing.T) (*Server, *fakeStore) {
	t.Helper()
	store := newFakeStore()
	store.add("alpha.txt", "text/plain; charset=utf-8", []byte("alpha body"))
	store.add("beta.bin", "application/octet-stream", []byte{0x00, 0x01, 0x02})
	server, err := New(store, Config{
		BucketName:          "test-bucket",
		ServiceAccountEmail: "lab@example.com",
	})
	if err != nil {
		t.Fatalf("New() error: %v", err)
	}
	return server, store
}

func serve(server *Server, method, target string, body io.Reader, headers map[string]string) *httptest.ResponseRecorder {
	request := httptest.NewRequest(method, target, body)
	for key, value := range headers {
		request.Header.Set(key, value)
	}
	recorder := httptest.NewRecorder()
	server.Handler().ServeHTTP(recorder, request)
	return recorder
}

func TestPortalViewsRender(t *testing.T) {
	server, _ := newTestServer(t)

	tests := []struct {
		name       string
		target     string
		wantStatus int
		want       []string
	}{
		{"dashboard", "/", http.StatusOK, []string{"Dashboard", "alpha.txt", "test-bucket"}},
		{"files", "/files", http.StatusOK, []string{"Files", "alpha.txt", "beta.bin"}},
		{"search", "/files?q=alpha", http.StatusOK, []string{"alpha.txt"}},
		{"file detail", "/file?name=alpha.txt", http.StatusOK, []string{"alpha body", "Download"}},
		{"binary detail", "/file?name=beta.bin", http.StatusOK, []string{"Binary file"}},
		{"activity", "/activity", http.StatusOK, []string{"Activity"}},
		{"admin", "/admin", http.StatusOK, []string{"Admin", "Delete an object", "alpha.txt"}},
		{"login", "/login", http.StatusOK, []string{"Choose a lab user", "allowed", "guest"}},
		{"health alias", "/healthz", http.StatusOK, []string{"\"status\":\"ok\""}},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			response := serve(server, http.MethodGet, test.target, nil, nil)
			if response.Code != test.wantStatus {
				t.Fatalf("%s status = %d, want %d", test.target, response.Code, test.wantStatus)
			}
			for _, want := range test.want {
				if !strings.Contains(response.Body.String(), want) {
					t.Errorf("%s body does not contain %q", test.target, want)
				}
			}
		})
	}
}

func TestFilesSearchAndSort(t *testing.T) {
	server, _ := newTestServer(t)

	search := serve(server, http.MethodGet, "/files?q=BETA", nil, nil)
	if strings.Contains(search.Body.String(), "alpha.txt") {
		t.Errorf("search for BETA still includes alpha.txt")
	}
	if !strings.Contains(search.Body.String(), "beta.bin") {
		t.Errorf("search for BETA does not include beta.bin")
	}

	fallback := serve(server, http.MethodGet, "/files?sort=not-a-sort", nil, nil)
	if !strings.Contains(fallback.Body.String(), `<option value="name" selected>`) {
		t.Errorf("invalid sort did not fall back to name sorting")
	}
}

func TestDownloadAndHealth(t *testing.T) {
	server, _ := newTestServer(t)

	static := serve(server, http.MethodGet, "/static/app.css", nil, nil)
	if static.Code != http.StatusOK {
		t.Fatalf("static status = %d, want 200", static.Code)
	}
	if !strings.Contains(static.Body.String(), ":root") {
		t.Errorf("embedded stylesheet was not served")
	}

	download := serve(server, http.MethodGet, "/download?name=alpha.txt", nil, nil)
	if download.Code != http.StatusOK {
		t.Fatalf("download status = %d, want 200", download.Code)
	}
	if download.Body.String() != "alpha body" {
		t.Errorf("download body = %q, want alpha body", download.Body.String())
	}
	if got := download.Header().Get("Content-Disposition"); !strings.Contains(got, "alpha.txt") {
		t.Errorf("Content-Disposition = %q, want alpha.txt", got)
	}

	health := serve(server, http.MethodGet, "/health", nil, nil)
	if health.Code != http.StatusOK {
		t.Fatalf("health status = %d, want 200", health.Code)
	}
	var payload map[string]string
	if err := json.Unmarshal(health.Body.Bytes(), &payload); err != nil {
		t.Fatalf("health JSON: %v", err)
	}
	if payload["status"] != "ok" {
		t.Errorf("health status = %q, want ok", payload["status"])
	}
}

func TestLoginAndLogout(t *testing.T) {
	server, _ := newTestServer(t)

	form := strings.NewReader("user=guest")
	login := serve(server, http.MethodPost, "/login", form, map[string]string{
		"Content-Type": "application/x-www-form-urlencoded",
	})
	if login.Code != http.StatusSeeOther {
		t.Fatalf("login status = %d, want 303", login.Code)
	}
	cookies := login.Result().Cookies()
	if len(cookies) == 0 || cookies[0].Name != "lab_user" || cookies[0].Value != "guest" {
		t.Fatalf("login cookies = %#v, want lab_user=guest", cookies)
	}

	dashboard := serve(server, http.MethodGet, "/", nil, map[string]string{
		"Cookie": "lab_user=guest",
	})
	if !strings.Contains(dashboard.Body.String(), "guest") {
		t.Errorf("dashboard does not show the signed-in guest user")
	}

	logout := serve(server, http.MethodPost, "/logout", nil, nil)
	if logout.Code != http.StatusSeeOther {
		t.Fatalf("logout status = %d, want 303", logout.Code)
	}
}

func TestUploadWriteAndOversize(t *testing.T) {
	server, store := newTestServer(t)

	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	part, err := writer.CreateFormFile("file", "notes.txt")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := part.Write([]byte("hello upload")); err != nil {
		t.Fatal(err)
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}

	response := serve(server, http.MethodPost, "/upload", &body, map[string]string{
		"Content-Type": writer.FormDataContentType(),
	})
	if response.Code != http.StatusSeeOther {
		t.Fatalf("upload status = %d, want 303; body=%s", response.Code, response.Body.String())
	}
	if _, err := store.Stat(context.Background(), "notes.txt"); err != nil {
		t.Fatalf("uploaded object not found: %v", err)
	}

	large := bytes.Repeat([]byte("a"), maxUploadBytes+1)
	var oversized bytes.Buffer
	largeWriter := multipart.NewWriter(&oversized)
	largePart, err := largeWriter.CreateFormFile("file", "large.bin")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := largePart.Write(large); err != nil {
		t.Fatal(err)
	}
	if err := largeWriter.Close(); err != nil {
		t.Fatal(err)
	}

	tooLarge := serve(server, http.MethodPost, "/upload", &oversized, map[string]string{
		"Content-Type": largeWriter.FormDataContentType(),
	})
	if tooLarge.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("oversized upload status = %d, want 413", tooLarge.Code)
	}
	if _, err := store.Stat(context.Background(), "large.bin"); err != storage.ErrNotFound {
		t.Errorf("oversized upload wrote an object: %v", err)
	}
}

func TestAdminDeleteAndActivity(t *testing.T) {
	server, store := newTestServer(t)

	list := serve(server, http.MethodGet, "/files", nil, nil)
	if list.Code != http.StatusOK {
		t.Fatalf("files status = %d, want 200", list.Code)
	}

	deleteResponse := serve(server, http.MethodPost, "/admin/delete", strings.NewReader("name=alpha.txt"), map[string]string{
		"Content-Type": "application/x-www-form-urlencoded",
	})
	if deleteResponse.Code != http.StatusSeeOther {
		t.Fatalf("delete status = %d, want 303", deleteResponse.Code)
	}
	if _, err := store.Stat(context.Background(), "alpha.txt"); err != storage.ErrNotFound {
		t.Errorf("alpha.txt still exists after delete: %v", err)
	}

	activity := serve(server, http.MethodGet, "/activity", nil, nil)
	if !strings.Contains(activity.Body.String(), "listed") || !strings.Contains(activity.Body.String(), "deleted") {
		t.Errorf("activity feed does not contain the list and delete actions")
	}
}

func TestHTMXFragmentsAndFullPageFallback(t *testing.T) {
	server, _ := newTestServer(t)

	fragment := serve(server, http.MethodGet, "/files", nil, map[string]string{"HX-Request": "true"})
	if fragment.Code != http.StatusOK {
		t.Fatalf("fragment status = %d, want 200", fragment.Code)
	}
	if strings.Contains(fragment.Body.String(), "<!doctype html>") {
		t.Errorf("HTMX response returned a full page")
	}
	if !strings.Contains(fragment.Body.String(), "Search") {
		t.Errorf("HTMX response is missing the files content")
	}

	full := serve(server, http.MethodGet, "/files", nil, nil)
	if !strings.Contains(full.Body.String(), "<!doctype html>") {
		t.Errorf("direct response did not return the full layout")
	}

	htmxDelete := serve(server, http.MethodPost, "/admin/delete", strings.NewReader("name=beta.bin"), map[string]string{
		"Content-Type": "application/x-www-form-urlencoded",
		"HX-Request":   "true",
	})
	if htmxDelete.Code != http.StatusOK {
		t.Fatalf("HTMX delete status = %d, want 200", htmxDelete.Code)
	}
	if strings.Contains(htmxDelete.Body.String(), "<!doctype html>") {
		t.Errorf("HTMX delete returned a full page")
	}
	if !strings.Contains(htmxDelete.Body.String(), "Deleted beta.bin") {
		t.Errorf("HTMX delete did not report the deletion")
	}
}
