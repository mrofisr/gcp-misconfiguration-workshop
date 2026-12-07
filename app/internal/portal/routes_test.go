package portal

import (
	"os"
	"strings"
	"testing"
)

// TestDataRoutesShareAuthorizationWrapper is the documented source check for
// task 4.2: every data route lives on the mux that is wrapped in the single
// authorization helper. Adding a data route outside that block fails here.
func TestDataRoutesShareAuthorizationWrapper(t *testing.T) {
	source, err := os.ReadFile("portal.go")
	if err != nil {
		t.Fatalf("read portal.go: %v", err)
	}
	text := string(source)

	const wrapper = `mux.Handle("/", s.protected(data.ServeHTTP))`
	if !strings.Contains(text, wrapper) {
		t.Fatalf("data routes are not wrapped in security.RequireAllowedUser")
	}

	start := strings.Index(text, "data := http.NewServeMux()")
	if start < 0 {
		t.Fatalf("could not find the data mux declaration")
	}
	end := strings.Index(text[start:], wrapper)
	if end < 0 {
		t.Fatalf("could not find the end of the data route block")
	}
	block := text[start : start+end]

	dataRoutes := []string{
		`data.HandleFunc("GET /{$}", s.handleDashboard)`,
		`data.HandleFunc("GET /files", s.handleFiles)`,
		`data.HandleFunc("GET /file", s.handleFile)`,
		`data.HandleFunc("GET /download", s.handleDownload)`,
		`data.HandleFunc("GET /upload", s.handleUploadForm)`,
		`data.HandleFunc("POST /upload", s.handleUpload)`,
		`data.HandleFunc("GET /activity", s.handleActivity)`,
		`data.HandleFunc("GET /admin", s.handleAdmin)`,
		`data.HandleFunc("POST /admin/delete", s.handleAdminDelete)`,
	}
	for _, route := range dataRoutes {
		if !strings.Contains(block, route) {
			t.Errorf("protected route missing from the authorized mux: %s", route)
		}
	}

	handlers := []string{
		"handleDashboard", "handleFiles", "handleFile", "handleDownload",
		"handleUploadForm", "handleUpload", "handleActivity", "handleAdmin",
		"handleAdminDelete",
	}
	for _, line := range strings.Split(text, "\n") {
		if !strings.Contains(line, "mux.HandleFunc") {
			continue
		}
		for _, handler := range handlers {
			if strings.Contains(line, handler) {
				t.Errorf("data handler registered on the public mux: %s", strings.TrimSpace(line))
			}
		}
	}
}
