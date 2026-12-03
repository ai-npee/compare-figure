package web

import (
	"errors"
	"net/http"
	"os"
	"path"
	"strconv"
	"strings"
)

// The optional web console is one fixed, pre-built bundle. Only the document
// (index.html) and same-directory assets/ files with a known extension are
// reachable; every other file in that directory stays private. Paths are
// resolved through an os.Root handle, so a symlink cannot escape the bundle,
// and the directory is never listed.
const (
	uiIndexName = "index.html"
	uiAssetsDir = "assets"
	uiMaxIndex  = 1 << 20
)

// uiCSP keeps the page same-origin only. The Vite production build emits one
// external module script and one external stylesheet, so script execution needs
// neither 'unsafe-inline' nor 'unsafe-eval'. Artifact previews use blob: URLs
// and the favicon is an inline data: image.
const uiCSP = "default-src 'none'; script-src 'self'; style-src 'self'; img-src 'self' data: blob:; font-src 'self'; connect-src 'self'; base-uri 'none'; form-action 'none'; frame-ancestors 'none'"

// uiContentTypes is the closed extension allowlist for the built bundle. A file
// with any other extension is not reachable even when it lives in assets/.
var uiContentTypes = map[string]string{
	".js":    "text/javascript; charset=utf-8",
	".mjs":   "text/javascript; charset=utf-8",
	".css":   "text/css; charset=utf-8",
	".svg":   "image/svg+xml",
	".png":   "image/png",
	".jpg":   "image/jpeg",
	".jpeg":  "image/jpeg",
	".webp":  "image/webp",
	".ico":   "image/x-icon",
	".woff2": "font/woff2",
	".woff":  "font/woff",
	".ttf":   "font/ttf",
}

// uiSourceMarkers identify a Vite source checkout rather than a built bundle.
// Serving the checkout would publish a document that loads ./src/main.ts and
// would point the console at files the helper never serves.
var uiSourceMarkers = []string{"vite.config.ts", "package.json", "tsconfig.json", "src/main.ts"}

type uiFiles struct {
	root  *os.Root
	index []byte
}

// openUI pins the built console directory for the server lifetime. An empty
// directory keeps the helper API-only.
func openUI(dir string) (*uiFiles, error) {
	if dir == "" {
		return nil, nil
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return nil, errors.New("web ui root must be an existing directory")
	}
	fail := func(err error) (*uiFiles, error) {
		_ = root.Close()
		return nil, err
	}
	info, err := root.Stat(uiIndexName)
	if err != nil || !info.Mode().IsRegular() {
		return fail(errors.New("web ui root requires a regular index.html"))
	}
	for _, marker := range uiSourceMarkers {
		if _, err := root.Stat(marker); err == nil {
			return fail(errors.New("web ui root looks like the Vite source checkout; serve the built dist directory"))
		}
	}
	if info.Size() > uiMaxIndex {
		return fail(errors.New("web ui index.html is too large"))
	}
	index, err := root.ReadFile(uiIndexName)
	if err != nil {
		return fail(errors.New("web ui index.html is unreadable"))
	}
	return &uiFiles{root: root, index: index}, nil
}

// ValidateUIRoot reports whether dir is a built console bundle. The CLI uses it
// for a specific startup error; New keeps its own handle on the directory.
func ValidateUIRoot(dir string) error {
	ui, err := openUI(dir)
	if err != nil {
		return err
	}
	return ui.Close()
}

// Close releases the pinned directory handle; a nil bundle is API-only.
func (u *uiFiles) Close() error {
	if u == nil {
		return nil
	}
	return u.root.Close()
}

// HasUI reports whether this helper also serves a built console bundle.
func (s *Server) HasUI() bool { return s.ui != nil }

// resolve maps one request path onto the fixed bundle. It returns an empty name
// for the document itself, or "assets/<file>" for a whitelisted asset.
func (u *uiFiles) resolve(requestPath string) (string, string, bool) {
	switch requestPath {
	case "/", "/index.html":
		return "", "text/html; charset=utf-8", true
	}
	rest, found := strings.CutPrefix(requestPath, "/"+uiAssetsDir+"/")
	if !found || rest == "" || strings.Contains(rest, "/") {
		return "", "", false
	}
	// Dotfiles, Windows separators, control bytes and any alias that is not
	// already its own cleaned form stay unreachable.
	if strings.HasPrefix(rest, ".") || strings.ContainsAny(rest, "\\\x00\r\n") || path.Clean(rest) != rest {
		return "", "", false
	}
	contentType, ok := uiContentTypes[strings.ToLower(path.Ext(rest))]
	if !ok {
		return "", "", false
	}
	return uiAssetsDir + "/" + rest, contentType, true
}

// serveUI answers every non-API request. The console document is public on the
// loopback origin: the access token protects /api/v1, not the page, and no
// static response ever carries the token or a token-bearing URL.
func (s *Server) serveUI(w http.ResponseWriter, r *http.Request) {
	if s.ui == nil {
		s.fail(w, http.StatusNotFound, "not_found", "route not implemented")
		return
	}
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		w.Header().Set("Allow", "GET, HEAD")
		s.fail(w, http.StatusMethodNotAllowed, "method_not_allowed", "static console accepts GET and HEAD only")
		return
	}
	w.Header().Set("Content-Security-Policy", uiCSP)
	w.Header().Set("X-Frame-Options", "DENY")
	w.Header().Set("Cross-Origin-Resource-Policy", "same-origin")
	name, contentType, ok := s.ui.resolve(r.URL.Path)
	if !ok {
		s.fail(w, http.StatusNotFound, "not_found", "route not implemented")
		return
	}
	if name == "" {
		w.Header().Set("Content-Type", contentType)
		w.Header().Set("Content-Length", strconv.Itoa(len(s.ui.index)))
		w.WriteHeader(http.StatusOK)
		if r.Method == http.MethodHead {
			return
		}
		_, _ = w.Write(s.ui.index)
		return
	}
	file, err := s.ui.root.Open(name)
	if err != nil {
		s.fail(w, http.StatusNotFound, "not_found", "route not implemented")
		return
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil || !info.Mode().IsRegular() {
		s.fail(w, http.StatusNotFound, "not_found", "route not implemented")
		return
	}
	w.Header().Set("Content-Type", contentType)
	http.ServeContent(w, r, name, info.ModTime(), file)
}
