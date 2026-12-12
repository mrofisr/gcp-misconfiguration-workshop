package portal

import (
	"bytes"
	"context"
	"image"
	"image/color"
	"image/png"
	"net/http"
	"os"
	"regexp"
	"sort"
	"strings"
	"testing"
	"time"

	"app/internal/storage"
)

var hx = map[string]string{"HX-Request": "true"}

// allViews lists every page a signed-in user can open.
var allViews = []string{"/", "/files", "/files?q=alpha", "/files?q=zzz", "/file?name=alpha.txt", "/file?name=beta.bin", "/activity", "/admin", "/upload"}

var (
	styleAttr      = regexp.MustCompile(`(?i)\sstyle\s*=`)
	hxOnAttr       = regexp.MustCompile(`(?i)\shx-on`)
	triggerFilter  = regexp.MustCompile(`hx-trigger="[^"]*\[`)
	scriptTag      = regexp.MustCompile(`(?is)<script\b[^>]*>`)
	sameOriginSrc  = regexp.MustCompile(`src="/static/[^"]+"`)
	markupProblems = func(t *testing.T, label, body string) {
		t.Helper()
		if styleAttr.MatchString(body) {
			t.Errorf("%s has a style attribute", label)
		}
		if hxOnAttr.MatchString(body) {
			t.Errorf("%s has an hx-on attribute", label)
		}
		if triggerFilter.MatchString(body) {
			t.Errorf("%s has an hx-trigger filter expression", label)
		}
		for _, tag := range scriptTag.FindAllString(body, -1) {
			if !sameOriginSrc.MatchString(tag) {
				t.Errorf("%s has a script without a same-origin src: %s", label, tag)
			}
		}
	}
)

func TestRenderedMarkupIsCSPSafe(t *testing.T) {
	server := newTestServer(t, Options{Dev: true})
	server.store.add("anggota.csv", "text/csv", []byte("nama,nim\nayu,1\n"))
	server.do(req{target: "/files", as: &ayu}) // give the activity feed entries
	for _, user := range []*struct {
		name string
	}{{"ayu"}, {"bima"}} {
		as := &ayu
		if user.name == "bima" {
			as = &bima
		}
		for _, target := range append(allViews, "/file?name=anggota.csv", "/file?name=anggota.csv&view=raw") {
			if as == &bima && target == "/upload" {
				continue
			}
			full := server.do(req{target: target, as: as})
			markupProblems(t, user.name+" "+target, full.Body.String())
			fragment := server.do(req{target: target, as: as, headers: hx})
			markupProblems(t, user.name+" "+target+" (fragment)", fragment.Body.String())
		}
	}
	markupProblems(t, "login", server.do(req{target: "/login"}).Body.String())
}

func TestFontsAreServedAndCached(t *testing.T) {
	server := newTestServer(t, Options{})
	entries, err := os.ReadDir("static/fonts")
	if err != nil {
		t.Fatal(err)
	}
	fonts := 0
	for _, entry := range entries {
		if !strings.HasSuffix(entry.Name(), ".woff2") {
			continue
		}
		fonts++
		if !strings.HasPrefix(entry.Name(), "google-sans-") {
			t.Errorf("unexpected font file %s; the portal uses Google Sans and Google Sans Code", entry.Name())
		}
		response := server.do(req{target: "/static/fonts/" + entry.Name()})
		if response.Code != http.StatusOK {
			t.Errorf("%s = %d", entry.Name(), response.Code)
		}
		if got := response.Header().Get("Cache-Control"); got != "public, max-age=31536000, immutable" {
			t.Errorf("%s Cache-Control = %q", entry.Name(), got)
		}
	}
	if fonts != 5 {
		t.Errorf("found %d woff2 files, want 5", fonts)
	}
	css := server.do(req{target: "/static/app.css"}).Body.String()
	for _, match := range regexp.MustCompile(`/static/fonts/[\w.-]+\.woff2`).FindAllString(css, -1) {
		if server.do(req{target: match}).Code != http.StatusOK {
			t.Errorf("app.css refers to missing font %s", match)
		}
	}
	if got := server.do(req{target: "/static/app.css"}).Header().Get("Cache-Control"); got != "" {
		t.Errorf("app.css Cache-Control = %q, want none", got)
	}
	if server.do(req{target: "/static/fonts/OFL.txt"}).Code != http.StatusOK {
		t.Errorf("font licence not served")
	}
}

func TestFragmentCarriesTitleAndNav(t *testing.T) {
	server := newTestServer(t, Options{})
	body := server.do(req{target: "/files", as: &ayu, headers: map[string]string{"HX-Request": "true", "HX-Target": "main"}}).Body.String()
	for _, want := range []string{"<title>Files · HimaDocs</title>", `id="nav"`, `hx-swap-oob="true"`, `href="/files" hx-get="/files" hx-target="#main" hx-push-url="true" aria-current="page"`} {
		if !strings.Contains(body, want) {
			t.Errorf("fragment missing %q", want)
		}
	}
	if strings.Contains(body, "<html") {
		t.Errorf("fragment contains <html")
	}
	if strings.Count(body, `aria-current="page"`) != 1 {
		t.Errorf("fragment marks %d current pages, want 1", strings.Count(body, `aria-current="page"`))
	}

	// A swap aimed at a region (live search, the activity feed) leaves the
	// nav alone, so keyboard focus in it survives.
	region := server.do(req{target: "/files?q=a", as: &ayu, headers: map[string]string{"HX-Request": "true", "HX-Target": "results"}}).Body.String()
	if strings.Contains(region, `id="nav"`) {
		t.Errorf("region swap re-sends the nav")
	}

	full := server.do(req{target: "/files", as: &ayu}).Body.String()
	if strings.Contains(full, "hx-swap-oob") {
		t.Errorf("full page nav is marked out of band")
	}
}

func TestTemplateFuncs(t *testing.T) {
	kinds := []struct{ name, contentType, want string }{
		{"a.csv", "", "CSV"},
		{"b.XLSX", "", "XLSX"},
		{"logo.png", "", "PNG"},
		{"readme.md", "", "MD"},
		{"notes.weird", "text/plain", "TXT"},
		{"blob", "", "BIN"},
	}
	for _, k := range kinds {
		if got := kindOf(k.name, k.contentType).Label; got != k.want {
			t.Errorf("kindOf(%q, %q) = %q, want %q", k.name, k.contentType, got, k.want)
		}
	}

	now := time.Date(2026, 12, 12, 12, 0, 0, 0, time.UTC)
	agos := []struct {
		d    time.Duration
		want string
	}{
		{30 * time.Second, "just now"},
		{5 * time.Minute, "5 min ago"},
		{3 * time.Hour, "3 h ago"},
		{48 * time.Hour, "2 days ago"},
		{40 * 24 * time.Hour, "2026-11-02"},
	}
	for _, a := range agos {
		if got := ago(now.Add(-a.d), now); got != a.want {
			t.Errorf("ago(-%v) = %q, want %q", a.d, got, a.want)
		}
	}

	if got := initials("ayu"); got != "AY" {
		t.Errorf("initials(ayu) = %q", got)
	}
	if got := initials("Ayu Lestari"); got != "AL" {
		t.Errorf("initials(Ayu Lestari) = %q", got)
	}
}

func TestHighlight(t *testing.T) {
	got := highlight("Alpha.txt", "alpha")
	if len(got) != 2 || !got[0].Match || got[0].Text != "Alpha" || got[1].Text != ".txt" {
		t.Errorf("highlight = %+v", got)
	}
	if got := highlight("İstanbul.txt", "ist"); len(got) != 1 || got[0].Match {
		t.Errorf("length-changing name was split: %+v", got)
	}

	server := newTestServer(t, Options{})
	server.store.add("<b>x</b>.txt", "text/plain", []byte("x"))
	body := server.do(req{target: "/files?q=x", as: &ayu}).Body.String()
	if strings.Contains(body, "<b>x</b>") {
		t.Errorf("file name markup was not escaped")
	}
	if !strings.Contains(body, "&lt;b&gt;<mark>x</mark>&lt;/b&gt;") {
		t.Errorf("escaped highlight not found")
	}
}

func TestFilesPageStates(t *testing.T) {
	server := newTestServer(t, Options{})

	none := server.do(req{target: "/files?q=zzz", as: &ayu}).Body.String()
	if !strings.Contains(none, "No file names contain “zzz”") || !strings.Contains(none, `href="/files"`) || !strings.Contains(none, "Clear search") {
		t.Errorf("no-match state missing")
	}

	one := server.do(req{target: "/files?q=alpha", as: &ayu}).Body.String()
	if !strings.Contains(one, "1 file matching “alpha”") {
		t.Errorf("result count missing")
	}

	bySize := server.do(req{target: "/files?sort=size", as: &ayu}).Body.String()
	if !strings.Contains(bySize, `aria-sort="descending">Size`) {
		t.Errorf("Size header has no aria-sort")
	}
	if !strings.Contains(bySize, `aria-label="Download alpha.txt"`) {
		t.Errorf("download control has no file name in its accessible name")
	}
	if !strings.Contains(bySize, `<time datetime="2026-01-02T03:04:05Z"`) {
		t.Errorf("relative time has no machine-readable datetime")
	}
}

func TestLiveSearchIsNotListedActivity(t *testing.T) {
	server := newTestServer(t, Options{})
	server.do(req{target: "/files?q=a", as: &ayu, headers: map[string]string{"HX-Request": "true", "HX-Target": "results"}})
	if n := server.activity.Len(); n != 0 {
		t.Errorf("live search added %d activity entries", n)
	}
	server.do(req{target: "/files", as: &ayu})
	if n := server.activity.Len(); n != 1 {
		t.Errorf("plain list added %d activity entries, want 1", n)
	}
}

func uploadAs(server testServer, filename string, data []byte, headers map[string]string) (int, string) {
	var body bytes.Buffer
	contentType := "multipart/form-data; boundary=b"
	body.WriteString("--b\r\nContent-Disposition: form-data; name=\"file\"; filename=\"" + filename + "\"\r\nContent-Type: text/plain\r\n\r\n")
	body.Write(data)
	body.WriteString("\r\n--b--\r\n")
	all := map[string]string{"Content-Type": contentType}
	for k, v := range headers {
		all[k] = v
	}
	response := server.do(req{method: http.MethodPost, target: "/upload", body: &body, as: &ayu, headers: all})
	return response.Code, response.Body.String()
}

func TestUploadErrorsShowAtTheField(t *testing.T) {
	for _, mode := range []map[string]string{nil, hx} {
		server := newTestServer(t, Options{})

		code, body := uploadAs(server, "large.bin", bytes.Repeat([]byte("a"), maxUploadBytes+1), mode)
		if code != http.StatusRequestEntityTooLarge || !strings.Contains(body, "The file is larger than 10 MiB.") || !strings.Contains(body, `id="file-error"`) {
			t.Errorf("oversize (htmx=%v): %d, message shown=%v", mode != nil, code, strings.Contains(body, "larger than 10 MiB"))
		}
		if _, err := server.store.Stat(context.Background(), "large.bin"); err != storage.ErrNotFound {
			t.Errorf("oversized upload stored")
		}

		code, body = uploadAs(server, `a\b.txt`, []byte("x"), mode)
		if code != http.StatusBadRequest || !strings.Contains(body, "be stored. Rename it") {
			t.Errorf("invalid name (htmx=%v): %d", mode != nil, code)
		}

		missing := server.do(req{method: http.MethodPost, target: "/upload", body: strings.NewReader("--b--\r\n"), as: &ayu,
			headers: mergeHeaders(mode, map[string]string{"Content-Type": "multipart/form-data; boundary=b"})})
		if missing.Code != http.StatusBadRequest || !strings.Contains(missing.Body.String(), "Choose a file to upload.") {
			t.Errorf("missing file (htmx=%v): %d", mode != nil, missing.Code)
		}
		if mode != nil && strings.Contains(body, "<html") {
			t.Errorf("htmx upload error returned a full page")
		}
	}
}

func mergeHeaders(a, b map[string]string) map[string]string {
	out := map[string]string{}
	for k, v := range a {
		out[k] = v
	}
	for k, v := range b {
		out[k] = v
	}
	return out
}

func TestUploadSuccessLinksToFile(t *testing.T) {
	server := newTestServer(t, Options{})
	code, body := uploadAs(server, "notulen.txt", []byte("rapat"), hx)
	if code != http.StatusOK {
		t.Fatalf("htmx upload = %d", code)
	}
	for _, want := range []string{"Uploaded <span class=\"mono break\">notulen.txt</span>.", `href="/file?name=notulen.txt"`, "Upload another file"} {
		if !strings.Contains(body, want) {
			t.Errorf("success state missing %q", want)
		}
	}
}

var jsKindKey = regexp.MustCompile(`"([a-z0-9]+)":\s*\["([A-Z]+)",\s*"([a-z]+)"\]`)

func TestKindTablesMatch(t *testing.T) {
	source, err := os.ReadFile("static/app.js")
	if err != nil {
		t.Fatal(err)
	}
	start := bytes.Index(source, []byte("const KINDS = {"))
	end := bytes.Index(source[start:], []byte("};"))
	if start < 0 || end < 0 {
		t.Fatal("KINDS literal not found in app.js")
	}
	js := map[string]Kind{}
	for _, m := range jsKindKey.FindAllStringSubmatch(string(source[start:start+end]), -1) {
		js[m[1]] = Kind{m[2], m[3]}
	}
	var missing []string
	for ext, kind := range kindByExt {
		if js[ext] != kind {
			missing = append(missing, ext)
		}
	}
	for ext := range js {
		if _, ok := kindByExt[ext]; !ok {
			missing = append(missing, ext)
		}
	}
	sort.Strings(missing)
	if len(missing) > 0 {
		t.Errorf("app.js KINDS and kindByExt differ for %v", missing)
	}
}

const seedCSV = "# FAKE SAMPLE DATA - nama fiktif\nnama,nim,angkatan\nAyu Lestari,A11.2024.00001,2024\nBima Prasetyo,A11.2024.00002,2024\n"

func TestCSVPreview(t *testing.T) {
	server := newTestServer(t, Options{})
	server.store.add("anggota.csv", "text/csv", []byte(seedCSV))

	body := server.do(req{target: "/file?name=anggota.csv", as: &ayu}).Body.String()
	for _, want := range []string{`<th scope="col">nama</th>`, "FAKE SAMPLE DATA", `<th scope="col" class="num">angkatan</th>`, "2 rows.", "Raw text"} {
		if !strings.Contains(body, want) {
			t.Errorf("CSV preview missing %q", want)
		}
	}

	raw := server.do(req{target: "/file?name=anggota.csv&view=raw", as: &ayu}).Body.String()
	if strings.Contains(raw, `<table class="csv">`) || !strings.Contains(raw, `<ol class="code">`) {
		t.Errorf("raw view did not show text")
	}

	var big strings.Builder
	big.WriteString("a,b\n")
	for i := range 250 {
		big.WriteString("x,")
		big.WriteString(strings.Repeat("1", i%3+1))
		big.WriteString("\n")
	}
	server.store.add("big.csv", "text/csv", []byte(big.String()))
	if !strings.Contains(server.do(req{target: "/file?name=big.csv", as: &ayu}).Body.String(), "Showing 200 of 250 rows.") {
		t.Errorf("row cap not stated")
	}

	server.store.add("one.csv", "text/csv", []byte("only\n1\n2\n"))
	if !strings.Contains(server.do(req{target: "/file?name=one.csv", as: &ayu}).Body.String(), `<ol class="code">`) {
		t.Errorf("one-column CSV did not fall back to text")
	}

	semi := parseCSV("a;b\n1;2\n", false)
	if semi == nil || len(semi.Header) != 2 {
		t.Errorf("semicolon CSV not parsed: %+v", semi)
	}
}

func TestTextPreviewLines(t *testing.T) {
	server := newTestServer(t, Options{})
	server.store.add("three.txt", "text/plain", []byte("one\ntwo\nthree\n"))
	body := server.do(req{target: "/file?name=three.txt", as: &ayu}).Body.String()
	if n := strings.Count(body, "<li><span>"); n != 3 {
		t.Errorf("three-line file rendered %d lines", n)
	}
	if strings.Contains(body, "Preview stops at 64 KiB") {
		t.Errorf("short file says it was truncated")
	}

	server.store.add("long.txt", "text/plain", bytes.Repeat([]byte("line\n"), 14*1024))
	if !strings.Contains(server.do(req{target: "/file?name=long.txt", as: &ayu}).Body.String(), "Preview stops at 64 KiB") {
		t.Errorf("70 KiB file has no truncation notice")
	}
}

func pngBytes(t *testing.T) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 4, 4))
	img.Set(1, 1, color.RGBA{255, 224, 102, 255})
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestImagePreview(t *testing.T) {
	server := newTestServer(t, Options{})
	server.store.add("logo.png", "image/png", pngBytes(t))
	server.store.add("fake.png", "image/png", []byte(`<svg xmlns="http://www.w3.org/2000/svg" onload="alert(1)"></svg>`))
	server.store.add("drawing.svg", "image/svg+xml", []byte(`<svg xmlns="http://www.w3.org/2000/svg"><script>alert(1)</script></svg>`))
	server.store.add("huge.png", "image/png", append(pngBytes(t), make([]byte, 3<<19)...))

	logo := server.do(req{target: "/file?name=logo.png", as: &ayu}).Body.String()
	if !strings.Contains(logo, `<img src="data:image/png;base64,`) || !strings.Contains(logo, `alt="Preview of logo.png"`) {
		t.Errorf("PNG not previewed")
	}

	for _, name := range []string{"fake.png", "drawing.svg"} {
		body := server.do(req{target: "/file?name=" + name, as: &ayu}).Body.String()
		if strings.Contains(body, "<img") || strings.Contains(body, "<svg xmlns") || strings.Contains(body, "<script>alert") {
			t.Errorf("%s was rendered as markup or an image", name)
		}
	}

	if !strings.Contains(server.do(req{target: "/file?name=huge.png", as: &ayu}).Body.String(), "larger than 1 MiB") {
		t.Errorf("large image has no notice")
	}
	if !strings.Contains(server.do(req{target: "/file?name=beta.bin", as: &ayu}).Body.String(), "Binary file — preview unavailable") {
		t.Errorf("binary notice missing")
	}
}

func TestDashboardBreakdown(t *testing.T) {
	server := newTestServer(t, Options{})
	server.store.add("a.csv", "text/csv", []byte("a,b\n1,2\n"))
	server.store.add("b.csv", "text/csv", []byte("a,b\n"))
	server.store.add("logo.png", "image/png", pngBytes(t))
	server.do(req{target: "/files", as: &ayu})

	body := server.do(req{target: "/", as: &ayu}).Body.String()
	for _, want := range []string{`<rect class="k-sheet"`, `<rect class="k-img"`, "CSV · 2 files", "Latest activity", "listed"} {
		if !strings.Contains(body, want) {
			t.Errorf("dashboard missing %q", want)
		}
	}

	shares := kindShares([]storage.Object{{Name: "a.csv", Size: 1000}, {Name: "b.txt", Size: 1}})
	var sum float64
	for _, share := range shares {
		if share.Width < 0.99 {
			t.Errorf("%s width %.2f below the 1%% floor", share.Label, share.Width)
		}
		sum += share.Width
	}
	if sum < 99.99 || sum > 100.01 {
		t.Errorf("widths sum to %.2f", sum)
	}
}

func TestActivityPollsOnlyTheFeed(t *testing.T) {
	server := newTestServer(t, Options{})
	server.do(req{target: "/files", as: &ayu})
	body := server.do(req{target: "/activity", as: &ayu}).Body.String()
	if !strings.Contains(body, `id="feed"`) || !strings.Contains(body, `hx-target="#feed"`) {
		t.Errorf("feed polling not scoped to #feed")
	}
	if regexp.MustCompile(`hx-trigger="every[^"]*"[^>]*hx-target="#main"`).MatchString(body) {
		t.Errorf("a poller still targets #main")
	}
	if !strings.Contains(body, `<span class="verb v-listed">listed</span>`) {
		t.Errorf("entry has no verb badge")
	}
}

func TestAccountMenuAndNav(t *testing.T) {
	server := newTestServer(t, Options{})

	editor := server.do(req{target: "/", as: &ayu}).Body.String()
	for _, want := range []string{`<details class="account" data-account>`, `aria-label="Account: ayu"`, `class="account-name">ayu<`, `class="role-chip">editor<`, `action="/logout"`, `aria-label="Upload a file"`} {
		if !strings.Contains(editor, want) {
			t.Errorf("editor page missing %q", want)
		}
	}

	viewer := server.do(req{target: "/", as: &bima}).Body.String()
	nav := viewer[strings.Index(viewer, `<nav id="nav"`):]
	nav = nav[:strings.Index(nav, "</nav>")]
	if strings.Contains(nav, "/upload") {
		t.Errorf("viewer nav links to /upload")
	}
	if !strings.Contains(viewer, `class="role-chip">viewer<`) {
		t.Errorf("viewer account menu does not show the viewer role")
	}
}
