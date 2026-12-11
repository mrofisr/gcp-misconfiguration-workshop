package portal

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	"app/internal/auth"
	"app/internal/storage"
)

type fakeStore struct {
	mu      sync.Mutex
	objects map[string]storage.Object
	data    map[string][]byte
	calls   int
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
	f.calls++
	objects := make([]storage.Object, 0, len(f.objects))
	for _, object := range f.objects {
		objects = append(objects, object)
	}
	return objects, nil
}

func (f *fakeStore) Stat(_ context.Context, name string) (storage.Object, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls++
	object, ok := f.objects[name]
	if !ok {
		return storage.Object{}, storage.ErrNotFound
	}
	return object, nil
}

func (f *fakeStore) Read(_ context.Context, name string) (io.ReadCloser, storage.Object, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls++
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
	f.calls++
	f.objects[name] = storage.Object{Name: name, Size: int64(len(data)), Updated: time.Now().UTC(), ContentType: contentType}
	f.data[name] = data
	return nil
}

func (f *fakeStore) Delete(_ context.Context, name string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls++
	if _, ok := f.objects[name]; !ok {
		return storage.ErrNotFound
	}
	delete(f.objects, name)
	delete(f.data, name)
	return nil
}

func (f *fakeStore) callCount() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.calls
}

var (
	testSessions = auth.NewSessions([]byte(strings.Repeat("k", 32)))
	ayu          = auth.User{Name: "ayu", Role: auth.Editor}
	bima         = auth.User{Name: "bima", Role: auth.Viewer}
)

type testServer struct {
	*Server
	store *fakeStore
	logs  *bytes.Buffer
}

func newTestServer(t *testing.T, opts Options) testServer {
	t.Helper()
	store := newFakeStore()
	store.add("alpha.txt", "text/plain; charset=utf-8", []byte("alpha body"))
	store.add("beta.bin", "application/octet-stream", []byte{0x00, 0x01, 0x02})
	if opts.BucketName == "" {
		opts.BucketName = "test-bucket"
	}
	logs := &bytes.Buffer{}
	server, err := New(store, testSessions, opts, NewLogger(logs))
	if err != nil {
		t.Fatalf("New() error: %v", err)
	}
	return testServer{Server: server, store: store, logs: logs}
}

type req struct {
	method  string
	target  string
	body    io.Reader
	as      *auth.User
	headers map[string]string
}

func (s testServer) do(r req) *httptest.ResponseRecorder {
	if r.method == "" {
		r.method = http.MethodGet
	}
	request := httptest.NewRequest(r.method, r.target, r.body)
	for key, value := range r.headers {
		request.Header.Set(key, value)
	}
	if r.as != nil {
		request.AddCookie(&http.Cookie{Name: auth.CookieName, Value: testSessions.Encode(*r.as)})
	}
	recorder := httptest.NewRecorder()
	s.Handler().ServeHTTP(recorder, request)
	return recorder
}

var form = map[string]string{"Content-Type": "application/x-www-form-urlencoded"}

func TestViewsRenderForSignedInUsers(t *testing.T) {
	server := newTestServer(t, Options{})

	tests := []struct {
		name   string
		target string
		want   []string
	}{
		{"dashboard", "/", []string{"Shared documents", "alpha.txt", "test-bucket"}},
		{"files", "/files", []string{"Files", "alpha.txt", "beta.bin"}},
		{"search", "/files?q=alpha", []string{"alpha.txt"}},
		{"file detail", "/file?name=alpha.txt", []string{"alpha body", "Download"}},
		{"binary detail", "/file?name=beta.bin", []string{"Binary file"}},
		{"activity", "/activity", []string{"Activity"}},
		{"admin", "/admin", []string{"Admin", "Delete a document", "alpha.txt"}},
		{"upload form", "/upload", []string{"Upload a file"}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			response := server.do(req{target: test.target, as: &ayu})
			if response.Code != http.StatusOK {
				t.Fatalf("%s status = %d, want 200", test.target, response.Code)
			}
			for _, want := range test.want {
				if !strings.Contains(response.Body.String(), want) {
					t.Errorf("%s body does not contain %q", test.target, want)
				}
			}
		})
	}
}

func TestSignedOutVisitorsAreSentToSignIn(t *testing.T) {
	server := newTestServer(t, Options{})
	for _, target := range []string{"/", "/files", "/file?name=alpha.txt", "/download?name=alpha.txt", "/activity", "/admin", "/upload"} {
		response := server.do(req{target: target})
		if response.Code != http.StatusSeeOther || response.Header().Get("Location") != "/login" {
			t.Errorf("%s: status %d location %q, want redirect to /login", target, response.Code, response.Header().Get("Location"))
		}
	}

	htmx := server.do(req{target: "/files", headers: map[string]string{"HX-Request": "true"}})
	if htmx.Code != http.StatusUnauthorized || htmx.Header().Get("HX-Redirect") != "/login" {
		t.Errorf("htmx: status %d HX-Redirect %q", htmx.Code, htmx.Header().Get("HX-Redirect"))
	}
}

func TestForgedCookieIsSignedOut(t *testing.T) {
	server := newTestServer(t, Options{})
	other := auth.NewSessions([]byte(strings.Repeat("x", 32))).Encode(ayu)
	response := server.do(req{target: "/", headers: map[string]string{"Cookie": auth.CookieName + "=" + other}})
	if response.Code != http.StatusSeeOther {
		t.Fatalf("forged cookie status = %d, want 303 to sign-in", response.Code)
	}
}

func TestViewerIsReadOnly(t *testing.T) {
	server := newTestServer(t, Options{})

	for _, target := range []string{"/", "/files", "/admin"} {
		body := server.do(req{target: target, as: &bima}).Body.String()
		if strings.Contains(body, `href="/upload"`) || strings.Contains(body, `action="/admin/delete"`) {
			t.Errorf("%s shows upload or delete controls to a viewer", target)
		}
	}

	if got := server.do(req{target: "/upload", as: &bima}).Code; got != http.StatusForbidden {
		t.Errorf("viewer GET /upload = %d, want 403", got)
	}
	del := server.do(req{method: http.MethodPost, target: "/admin/delete", body: strings.NewReader("name=alpha.txt"), as: &bima, headers: form})
	if del.Code != http.StatusForbidden {
		t.Errorf("viewer delete = %d, want 403", del.Code)
	}
	if _, err := server.store.Stat(context.Background(), "alpha.txt"); err != nil {
		t.Errorf("viewer delete removed the object")
	}
	if got := server.do(req{target: "/download?name=alpha.txt", as: &bima}).Code; got != http.StatusOK {
		t.Errorf("viewer download = %d, want 200", got)
	}
}

func TestSignInAndOut(t *testing.T) {
	server := newTestServer(t, Options{})

	login := server.do(req{method: http.MethodPost, target: "/login", body: strings.NewReader("user=bima"), headers: form})
	if login.Code != http.StatusSeeOther {
		t.Fatalf("login status = %d, want 303", login.Code)
	}
	cookies := login.Result().Cookies()
	if len(cookies) == 0 || cookies[0].Name != auth.CookieName {
		t.Fatalf("login cookies = %#v", cookies)
	}
	if user, ok := testSessions.Decode(cookies[0].Value); !ok || user != bima {
		t.Fatalf("login cookie decodes to %v %v, want bima", user, ok)
	}

	dashboard := server.do(req{target: "/", as: &bima})
	if !strings.Contains(dashboard.Body.String(), "bima") || !strings.Contains(dashboard.Body.String(), "viewer") {
		t.Errorf("dashboard does not show the signed-in user and role")
	}

	unknown := server.do(req{method: http.MethodPost, target: "/login", body: strings.NewReader("user=mallory"), headers: form})
	if unknown.Code != http.StatusBadRequest || len(unknown.Result().Cookies()) != 0 {
		t.Errorf("unknown user: status %d cookies %d, want 400 and none", unknown.Code, len(unknown.Result().Cookies()))
	}

	logout := server.do(req{method: http.MethodPost, target: "/logout", as: &bima})
	if logout.Code != http.StatusSeeOther || logout.Result().Cookies()[0].MaxAge >= 0 {
		t.Errorf("logout did not clear the cookie")
	}
}

func TestLoginPageListsDemoUsers(t *testing.T) {
	body := newTestServer(t, Options{}).do(req{target: "/login"}).Body.String()
	for _, want := range []string{"Demo sign-in", "ayu", "bima", "editor", "viewer"} {
		if !strings.Contains(body, want) {
			t.Errorf("login page missing %q", want)
		}
	}
	if strings.Contains(body, "test-bucket") {
		t.Errorf("login page reveals the bucket name to anonymous visitors")
	}
}

func TestUnsafeNamesNeverReachStorage(t *testing.T) {
	server := newTestServer(t, Options{})
	for _, target := range []string{"/file?name=../secret.txt", "/download?name=%2Fetc%2Fpasswd", "/file?name=a%5Cb", "/file?name="} {
		before := server.store.callCount()
		response := server.do(req{target: target, as: &ayu})
		if response.Code != http.StatusBadRequest {
			t.Errorf("%s status = %d, want 400", target, response.Code)
		}
		if server.store.callCount() != before {
			t.Errorf("%s reached storage", target)
		}
	}
	del := server.do(req{method: http.MethodPost, target: "/admin/delete", body: strings.NewReader("name=../alpha.txt"), as: &ayu, headers: form})
	if del.Code != http.StatusBadRequest {
		t.Errorf("unsafe delete status = %d, want 400", del.Code)
	}
}

func multipartBody(t *testing.T, filename string, data []byte) (*bytes.Buffer, string) {
	t.Helper()
	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	part, err := writer.CreateFormFile("file", filename)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := part.Write(data); err != nil {
		t.Fatal(err)
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	return &body, writer.FormDataContentType()
}

func TestUploadWriteAndOversize(t *testing.T) {
	server := newTestServer(t, Options{})

	body, contentType := multipartBody(t, "notes.txt", []byte("hello upload"))
	response := server.do(req{method: http.MethodPost, target: "/upload", body: body, as: &ayu, headers: map[string]string{"Content-Type": contentType}})
	if response.Code != http.StatusSeeOther {
		t.Fatalf("upload status = %d, want 303; body=%s", response.Code, response.Body.String())
	}
	if _, err := server.store.Stat(context.Background(), "notes.txt"); err != nil {
		t.Fatalf("uploaded object not found: %v", err)
	}

	large, largeType := multipartBody(t, "large.bin", bytes.Repeat([]byte("a"), maxUploadBytes+1))
	tooLarge := server.do(req{method: http.MethodPost, target: "/upload", body: large, as: &ayu, headers: map[string]string{"Content-Type": largeType}})
	if tooLarge.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("oversized upload status = %d, want 413", tooLarge.Code)
	}
	if _, err := server.store.Stat(context.Background(), "large.bin"); err != storage.ErrNotFound {
		t.Errorf("oversized upload wrote an object: %v", err)
	}

	viewerBody, viewerType := multipartBody(t, "viewer.txt", []byte("nope"))
	viewer := server.do(req{method: http.MethodPost, target: "/upload", body: viewerBody, as: &bima, headers: map[string]string{"Content-Type": viewerType}})
	if viewer.Code != http.StatusForbidden {
		t.Errorf("viewer upload = %d, want 403", viewer.Code)
	}
}

func TestDownloadIsAttachment(t *testing.T) {
	server := newTestServer(t, Options{})
	download := server.do(req{target: "/download?name=alpha.txt", as: &ayu})
	if download.Code != http.StatusOK || download.Body.String() != "alpha body" {
		t.Fatalf("download = %d %q", download.Code, download.Body.String())
	}
	if got := download.Header().Get("Content-Disposition"); !strings.HasPrefix(got, "attachment") || !strings.Contains(got, "alpha.txt") {
		t.Errorf("Content-Disposition = %q", got)
	}
}

func TestDeleteAppearsInActivity(t *testing.T) {
	server := newTestServer(t, Options{})
	server.do(req{target: "/files", as: &ayu})

	del := server.do(req{method: http.MethodPost, target: "/admin/delete", body: strings.NewReader("name=alpha.txt"), as: &ayu, headers: form})
	if del.Code != http.StatusSeeOther {
		t.Fatalf("delete status = %d, want 303", del.Code)
	}
	if _, err := server.store.Stat(context.Background(), "alpha.txt"); err != storage.ErrNotFound {
		t.Errorf("alpha.txt still exists after delete: %v", err)
	}

	entries := server.activity.Recent()
	if len(entries) == 0 || entries[0].User != "ayu" || entries[0].Action != "deleted" || entries[0].Target != "alpha.txt" {
		t.Errorf("newest activity entry = %+v, want ayu deleted alpha.txt", entries)
	}
	if !strings.Contains(server.do(req{target: "/activity", as: &ayu}).Body.String(), "deleted") {
		t.Errorf("activity page does not show the delete")
	}
}

func TestHTMXFragmentsAndFullPage(t *testing.T) {
	server := newTestServer(t, Options{})
	hx := map[string]string{"HX-Request": "true"}

	fragment := server.do(req{target: "/files", as: &ayu, headers: hx})
	if fragment.Code != http.StatusOK || strings.Contains(fragment.Body.String(), "<html") {
		t.Errorf("HTMX response returned a full page (status %d)", fragment.Code)
	}
	if !strings.Contains(server.do(req{target: "/files", as: &ayu}).Body.String(), "<html") {
		t.Errorf("direct response did not return the full layout")
	}

	del := server.do(req{method: http.MethodPost, target: "/admin/delete", body: strings.NewReader("name=beta.bin"), as: &ayu,
		headers: map[string]string{"Content-Type": form["Content-Type"], "HX-Request": "true"}})
	if del.Code != http.StatusOK || strings.Contains(del.Body.String(), "<html") || !strings.Contains(del.Body.String(), "Deleted beta.bin") {
		t.Errorf("HTMX delete = %d, body %q", del.Code, del.Body.String())
	}
}

func TestCrossSiteStateChangesAreBlocked(t *testing.T) {
	server := newTestServer(t, Options{})
	del := server.do(req{method: http.MethodPost, target: "/admin/delete", body: strings.NewReader("name=alpha.txt"), as: &ayu,
		headers: map[string]string{"Content-Type": form["Content-Type"], "Sec-Fetch-Site": "cross-site"}})
	if del.Code != http.StatusForbidden {
		t.Errorf("cross-site delete = %d, want 403", del.Code)
	}
	if _, err := server.store.Stat(context.Background(), "alpha.txt"); err != nil {
		t.Errorf("cross-site delete removed the object")
	}

	login := server.do(req{method: http.MethodPost, target: "/login", body: strings.NewReader("user=ayu"),
		headers: map[string]string{"Content-Type": form["Content-Type"], "Sec-Fetch-Site": "cross-site"}})
	if login.Code != http.StatusForbidden {
		t.Errorf("cross-site login = %d, want 403", login.Code)
	}
}

var externalScript = regexp.MustCompile(`<script[^>]+src="https?:`)

func TestSecurityHeadersAndSelfHostedAssets(t *testing.T) {
	server := newTestServer(t, Options{})
	for _, response := range []*httptest.ResponseRecorder{
		server.do(req{target: "/login"}),
		server.do(req{target: "/files", as: &ayu}),
	} {
		header := response.Header()
		if header.Get("Content-Security-Policy") != ContentSecurityPolicy ||
			header.Get("X-Content-Type-Options") != "nosniff" ||
			header.Get("Referrer-Policy") != "same-origin" {
			t.Errorf("missing security headers: %v", header)
		}
		if externalScript.MatchString(response.Body.String()) {
			t.Errorf("page loads a third-party script")
		}
	}

	htmx := server.do(req{target: "/static/htmx.min.js"})
	if htmx.Code != http.StatusOK || !strings.Contains(htmx.Body.String(), "htmx") {
		t.Errorf("vendored htmx not served: %d", htmx.Code)
	}
	css := server.do(req{target: "/static/app.css"})
	if css.Code != http.StatusOK || !strings.Contains(css.Body.String(), ":root") {
		t.Errorf("embedded stylesheet not served: %d", css.Code)
	}
}

func TestHealthRevealsNothing(t *testing.T) {
	server := newTestServer(t, Options{})
	health := server.do(req{target: "/health"})
	if health.Code != http.StatusOK || strings.TrimSpace(health.Body.String()) != `{"status":"ok"}` {
		t.Errorf("health = %d %q, want 200 {\"status\":\"ok\"}", health.Code, health.Body.String())
	}
	if got := server.do(req{target: "/healthz"}).Code; got == http.StatusOK {
		t.Errorf("/healthz still answers 200")
	}
}

func TestDevBadgeOnlyInDevelopment(t *testing.T) {
	dev := newTestServer(t, Options{Dev: true}).do(req{target: "/login"}).Body.String()
	cloud := newTestServer(t, Options{}).do(req{target: "/login"}).Body.String()
	if !strings.Contains(dev, "local development") {
		t.Errorf("development page has no badge")
	}
	if strings.Contains(cloud, "dev-badge") {
		t.Errorf("cloud page shows the development badge")
	}
}

func TestRequestLogLine(t *testing.T) {
	server := newTestServer(t, Options{})
	server.do(req{target: "/files", as: &ayu})

	lines := strings.Split(strings.TrimSpace(server.logs.String()), "\n")
	var entry map[string]any
	if err := json.Unmarshal([]byte(lines[len(lines)-1]), &entry); err != nil {
		t.Fatalf("log line is not JSON: %v", err)
	}
	for _, key := range []string{"severity", "message", "method", "path", "status", "latency_ms", "user"} {
		if _, ok := entry[key]; !ok {
			t.Errorf("log line missing %q: %v", key, entry)
		}
	}
	if entry["user"] != "ayu" || entry["path"] != "/files" {
		t.Errorf("log line = %v", entry)
	}
	if strings.Contains(server.logs.String(), testSessions.Encode(ayu)[:20]) {
		t.Errorf("log contains the session cookie value")
	}
}

func TestAdminHidesServiceAccount(t *testing.T) {
	body := newTestServer(t, Options{}).do(req{target: "/admin", as: &ayu}).Body.String()
	if strings.Contains(strings.ToLower(body), "service account") || strings.Contains(body, "iam.gserviceaccount.com") {
		t.Errorf("admin page mentions a service account")
	}
}
