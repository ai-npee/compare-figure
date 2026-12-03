package web

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeUIBundle(t *testing.T, files map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	for name, body := range files {
		full := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func uiBundleFiles() map[string]string {
	return map[string]string{
		"index.html":              `<!doctype html><html><head><script type="module" src="./assets/index-abc123.js"></script><link rel="stylesheet" href="./assets/index-abc123.css"></head><body><div id="app"></div></body></html>`,
		"assets/index-abc123.js":  "console.log('console-bundle')\n",
		"assets/index-abc123.css": "body{margin:0}\n",
		"assets/logo.svg":         `<svg xmlns="http://www.w3.org/2000/svg"></svg>`,
		"assets/secret.json":      `{"api_key":"asset-secret"}`,
		"runner.yaml":             "model: private\n",
		".env":                    "API_KEY=env-secret\n",
		"nested/other.js":         "console.log('nested')\n",
	}
}

func newUIService(t *testing.T, root string) *Server {
	t.Helper()
	dir := t.TempDir()
	s, err := New(Options{StateDir: filepath.Join(dir, "state"), ConfigPath: filepath.Join(dir, "config", "runner.yaml"), Origin: "http://127.0.0.1:8090", UIRoot: root})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	return s
}

// publicRequest sends a request without the access token, as a browser loading
// the console page would.
func publicRequest(t *testing.T, s *Server, method, target string) *httptest.ResponseRecorder {
	t.Helper()
	r := httptest.NewRequest(method, "http://127.0.0.1:8090"+target, nil)
	w := httptest.NewRecorder()
	s.ServeHTTP(w, r)
	return w
}

func TestUIStaticServesDocumentAndWhitelistedAssets(t *testing.T) {
	s := newUIService(t, writeUIBundle(t, uiBundleFiles()))
	if !s.HasUI() {
		t.Fatal("ui root configured but HasUI is false")
	}
	w := publicRequest(t, s, "GET", "/")
	if w.Code != http.StatusOK {
		t.Fatalf("%d %s", w.Code, w.Body.String())
	}
	if ct := w.Header().Get("Content-Type"); ct != "text/html; charset=utf-8" {
		t.Fatalf("content type %q", ct)
	}
	if !strings.Contains(w.Body.String(), `id="app"`) {
		t.Fatalf("document not served: %s", w.Body.String())
	}
	csp := w.Header().Get("Content-Security-Policy")
	if csp != uiCSP {
		t.Fatalf("csp %q", csp)
	}
	if strings.Contains(csp, "unsafe-inline") || strings.Contains(csp, "unsafe-eval") {
		t.Fatalf("csp allows inline/eval: %q", csp)
	}
	if !strings.Contains(csp, "script-src 'self'") {
		t.Fatalf("csp does not restrict scripts to the origin: %q", csp)
	}
	if w.Header().Get("X-Frame-Options") != "DENY" || w.Header().Get("X-Content-Type-Options") != "nosniff" || w.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("missing security headers: %v", w.Header())
	}
	if w.Header().Get("Set-Cookie") != "" {
		t.Fatal("static response set a cookie")
	}
	if strings.Contains(w.Body.String(), s.Token()) || strings.Contains(w.Header().Get("Location"), s.Token()) {
		t.Fatal("token leaked into the console document")
	}
	// The document is also reachable by its file name, but only there.
	if w = publicRequest(t, s, "GET", "/index.html"); w.Code != http.StatusOK {
		t.Fatalf("index.html %d", w.Code)
	}
	w = publicRequest(t, s, "HEAD", "/")
	if w.Code != http.StatusOK || w.Body.Len() != 0 || w.Header().Get("Content-Length") == "" {
		t.Fatalf("HEAD document %d %d %q", w.Code, w.Body.Len(), w.Header().Get("Content-Length"))
	}
	for _, tc := range []struct{ target, contentType, marker string }{
		{"/assets/index-abc123.js", "text/javascript; charset=utf-8", "console-bundle"},
		{"/assets/index-abc123.js?v=1", "text/javascript; charset=utf-8", "console-bundle"},
		{"/assets/index-abc123.css", "text/css; charset=utf-8", "margin:0"},
		{"/assets/logo.svg", "image/svg+xml", "svg"},
	} {
		w = publicRequest(t, s, "GET", tc.target)
		if w.Code != http.StatusOK {
			t.Fatalf("%s: %d %s", tc.target, w.Code, w.Body.String())
		}
		if got := w.Header().Get("Content-Type"); got != tc.contentType {
			t.Fatalf("%s: content type %q", tc.target, got)
		}
		if !strings.Contains(w.Body.String(), tc.marker) {
			t.Fatalf("%s: unexpected body %q", tc.target, w.Body.String())
		}
		if strings.Contains(w.Body.String(), s.Token()) {
			t.Fatalf("%s: token leaked into an asset", tc.target)
		}
	}
	w = publicRequest(t, s, "HEAD", "/assets/index-abc123.js")
	if w.Code != http.StatusOK || w.Body.Len() != 0 {
		t.Fatalf("HEAD asset %d %d", w.Code, w.Body.Len())
	}
	// ServeContent keeps byte ranges working for large bundles.
	r := httptest.NewRequest("GET", "http://127.0.0.1:8090/assets/index-abc123.js", nil)
	r.Header.Set("Range", "bytes=0-3")
	w = httptest.NewRecorder()
	s.ServeHTTP(w, r)
	if w.Code != http.StatusPartialContent {
		t.Fatalf("range request %d %s", w.Code, w.Body.String())
	}
	for _, method := range []string{"POST", "PUT", "DELETE", "PATCH"} {
		w = publicRequest(t, s, method, "/")
		if w.Code != http.StatusMethodNotAllowed {
			t.Fatalf("%s /: %d", method, w.Code)
		}
		if allow := w.Header().Get("Allow"); allow != "GET, HEAD" {
			t.Fatalf("%s /: allow %q", method, allow)
		}
	}
}

func TestUIStaticHidesEverythingOutsideTheWhitelist(t *testing.T) {
	s := newUIService(t, writeUIBundle(t, uiBundleFiles()))
	for _, target := range []string{
		"/assets/secret.json", // extension outside the allowlist
		"/assets/",            // directory, never listed
		"/assets",             // directory without a trailing slash
		"/assets/nested/x.js", // nested paths are not part of the bundle
		"/assets/../runner.yaml",
		"/assets/%2e%2e/runner.yaml",
		"/runner.yaml",
		"/.env",
		"/package.json",
		"/nested/other.js",
		"/assets/index-abc123.js/extra",
		"/../etc/passwd",
		"//assets/index-abc123.js",
		"/assets/.hidden.js",
	} {
		w := publicRequest(t, s, "GET", target)
		if w.Code != http.StatusNotFound {
			t.Fatalf("%s: %d %s", target, w.Code, w.Body.String())
		}
		for _, secret := range []string{"asset-secret", "private", "env-secret", "root:"} {
			if strings.Contains(w.Body.String(), secret) {
				t.Fatalf("%s leaked %q: %s", target, secret, w.Body.String())
			}
		}
	}
}

func TestUIStaticSymlinkCannotEscapeBundle(t *testing.T) {
	parent := t.TempDir()
	bundle := filepath.Join(parent, "dist")
	if err := os.MkdirAll(filepath.Join(bundle, "assets"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(bundle, "index.html"), []byte("<!doctype html><div id=\"app\"></div>"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(bundle, "assets", "index.js"), []byte("console.log(1)\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	outside := filepath.Join(parent, "outside.js")
	if err := os.WriteFile(outside, []byte("OUTSIDE-SECRET"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(bundle, "assets", "absolute.js")); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	if err := os.Symlink("../../outside.js", filepath.Join(bundle, "assets", "relative.js")); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	if err := os.Symlink("/etc/passwd", filepath.Join(bundle, "assets", "passwd.js")); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	s := newUIService(t, bundle)
	for _, target := range []string{"/assets/absolute.js", "/assets/relative.js", "/assets/passwd.js"} {
		w := publicRequest(t, s, "GET", target)
		if w.Code != http.StatusNotFound {
			t.Fatalf("%s: %d %s", target, w.Code, w.Body.String())
		}
		if strings.Contains(w.Body.String(), "OUTSIDE-SECRET") || strings.Contains(w.Body.String(), "root:") {
			t.Fatalf("%s served bytes from outside the bundle", target)
		}
	}
	if w := publicRequest(t, s, "GET", "/assets/index.js"); w.Code != http.StatusOK {
		t.Fatalf("regular asset %d", w.Code)
	}
}

func TestUIRootValidation(t *testing.T) {
	newService := func(root string) (*Server, error) {
		dir := t.TempDir()
		return New(Options{StateDir: filepath.Join(dir, "state"), ConfigPath: filepath.Join(dir, "config", "runner.yaml"), Origin: "http://127.0.0.1:8090", UIRoot: root})
	}
	empty := t.TempDir()
	if s, err := newService(empty); err == nil {
		s.Close()
		t.Fatal("accepted a directory without index.html")
	}
	source := writeUIBundle(t, map[string]string{"index.html": "<!doctype html>", "vite.config.ts": "export default {}\n", "package.json": "{}\n"})
	if s, err := newService(source); err == nil {
		s.Close()
		t.Fatal("accepted the Vite source checkout")
	} else if !strings.Contains(err.Error(), "source checkout") {
		t.Fatalf("unexpected error %v", err)
	}
	file := filepath.Join(t.TempDir(), "index.html")
	if err := os.WriteFile(file, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if s, err := newService(file); err == nil {
		s.Close()
		t.Fatal("accepted a regular file as the bundle root")
	}
	if err := ValidateUIRoot(empty); err == nil {
		t.Fatal("validated a directory without index.html")
	}
	if err := ValidateUIRoot(source); err == nil {
		t.Fatal("validated the Vite source checkout")
	}
	if err := ValidateUIRoot(writeUIBundle(t, uiBundleFiles())); err != nil {
		t.Fatal(err)
	}
	if err := ValidateUIRoot(""); err != nil {
		t.Fatalf("an empty root must stay API-only: %v", err)
	}
	// The default helper stays API-only: non-API paths are JSON 404s, never a
	// file from the working directory.
	s, err := newService("")
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if s.HasUI() {
		t.Fatal("api-only helper reports a ui")
	}
	for _, target := range []string{"/", "/index.html", "/assets/index.js"} {
		w := publicRequest(t, s, "GET", target)
		if w.Code != http.StatusNotFound || !strings.Contains(w.Body.String(), "route not implemented") {
			t.Fatalf("%s: %d %s", target, w.Code, w.Body.String())
		}
	}
}

func TestUIStaticSharesAuthorityChecksAndKeepsAPIAuth(t *testing.T) {
	s := newUIService(t, writeUIBundle(t, uiBundleFiles()))
	for _, tc := range []struct {
		name, host, origin, site string
		want                     int
	}{
		{"host rebinding", "attacker.example:8090", "", "", 403},
		{"cross origin", "127.0.0.1:8090", "https://attacker.example", "", 403},
		{"null origin", "127.0.0.1:8090", "null", "", 403},
		{"cross site", "127.0.0.1:8090", "", "cross-site", 403},
		{"same origin", "127.0.0.1:8090", "http://127.0.0.1:8090", "same-origin", 200},
		{"local CLI", "127.0.0.1:8090", "", "", 200},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := httptest.NewRequest("GET", "http://127.0.0.1:8090/", nil)
			r.Host = tc.host
			if tc.origin != "" {
				r.Header.Set("Origin", tc.origin)
			}
			if tc.site != "" {
				r.Header.Set("Sec-Fetch-Site", tc.site)
			}
			w := httptest.NewRecorder()
			s.ServeHTTP(w, r)
			if w.Code != tc.want {
				t.Fatalf("%d: %s", w.Code, w.Body.String())
			}
			if strings.Contains(w.Body.String(), s.Token()) {
				t.Fatal("token echoed")
			}
		})
	}
	// The page is public, the API is not: /api/v1 never falls through to files.
	if w := publicRequest(t, s, "GET", "/api/v1/health"); w.Code != http.StatusUnauthorized {
		t.Fatalf("api without token %d %s", w.Code, w.Body.String())
	}
	if w := request(t, s, "GET", "/api/v1/health", ""); w.Code != http.StatusOK {
		t.Fatalf("api with token %d %s", w.Code, w.Body.String())
	}
	if w := publicRequest(t, s, "GET", "/api/v1/nope"); w.Code != http.StatusUnauthorized {
		t.Fatalf("unknown api without token %d", w.Code)
	}
	if w := request(t, s, "GET", "/api/v1/nope", ""); w.Code != http.StatusNotFound {
		t.Fatalf("unknown api with token %d", w.Code)
	}
	// A token in the query string authenticates nothing, and the page never
	// echoes it back.
	if w := publicRequest(t, s, "GET", "/?token="+s.Token()); w.Code != http.StatusOK || strings.Contains(w.Body.String(), s.Token()) {
		t.Fatalf("query token %d", w.Code)
	}
}
