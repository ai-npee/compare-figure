package web

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func testService(t *testing.T, maxSSE int) *Server {
	t.Helper()
	dir := t.TempDir()
	s, err := New(Options{StateDir: filepath.Join(dir, "state"), ConfigPath: filepath.Join(dir, "config", "runner.yaml"), Origin: "http://127.0.0.1:8090", MaxSSE: maxSSE, Environment: func(context.Context) (map[string]any, error) {
		return map[string]any{"ready": true, "api_key": "probe-secret"}, nil
	}})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	return s
}
func request(t *testing.T, s *Server, method, target, body string) *httptest.ResponseRecorder {
	t.Helper()
	r := httptest.NewRequest(method, "http://127.0.0.1:8090"+target, strings.NewReader(body))
	r.Header.Set("Authorization", "Bearer "+s.Token())
	if body != "" {
		r.Header.Set("Content-Type", "application/json")
	}
	w := httptest.NewRecorder()
	s.ServeHTTP(w, r)
	return w
}
func data(t *testing.T, w *httptest.ResponseRecorder) map[string]any {
	t.Helper()
	var result struct {
		Data map[string]any `json:"data"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &result); err != nil {
		t.Fatal(err)
	}
	return result.Data
}

func TestWildcardAllowsSelectedHostAndOrigin(t *testing.T) {
	dir := t.TempDir()
	s, err := New(Options{StateDir: filepath.Join(dir, "state"), ConfigPath: filepath.Join(dir, "config", "runner.yaml"), Origin: "http://0.0.0.0:8090"})
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	r := httptest.NewRequest("GET", "http://10.115.110.241:8090/api/v1/health", nil)
	r.Host = "10.115.110.241:8090"
	r.Header.Set("Origin", "http://10.115.110.241:8090")
	r.Header.Set("Authorization", "Bearer "+s.Token())
	r.Header.Set("Sec-Fetch-Site", "cross-site")
	w := httptest.NewRecorder()
	s.ServeHTTP(w, r)
	if w.Code != http.StatusOK {
		t.Fatalf("wildcard request rejected: %d %s", w.Code, w.Body.String())
	}
}

func TestAuthOriginHostAndBodyBoundary(t *testing.T) {
	s := testService(t, 1)
	for _, tc := range []struct {
		name, host, origin, auth, site string
		want                           int
	}{
		{"missing token", "127.0.0.1:8090", "", "", "", 401},
		{"query token rejected", "127.0.0.1:8090", "", "", "", 401},
		{"host rebinding", "attacker.example:8090", "", "valid", "", 403},
		{"cross origin", "127.0.0.1:8090", "https://attacker.example", "valid", "", 403},
		{"null origin", "127.0.0.1:8090", "null", "valid", "", 403},
		{"cross site", "127.0.0.1:8090", "", "valid", "cross-site", 403},
		{"same origin", "127.0.0.1:8090", "http://127.0.0.1:8090", "valid", "same-origin", 200},
		{"local CLI", "127.0.0.1:8090", "", "valid", "", 200},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := httptest.NewRequest("GET", "http://127.0.0.1:8090/api/v1/health?token="+s.Token(), nil)
			r.Host = tc.host
			if tc.origin != "" {
				r.Header.Set("Origin", tc.origin)
			}
			if tc.auth != "" {
				r.Header.Set("Authorization", "Bearer "+s.Token())
			}
			r.Header.Set("Sec-Fetch-Site", tc.site)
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
	if w := request(t, s, "POST", "/api/v1/runs", `{"label":"x","workspace":"/etc"}`); w.Code != 400 {
		t.Fatal(w.Code, w.Body.String())
	}
	if w := request(t, s, "POST", "/api/v1/runs", `{"label":"`+strings.Repeat("x", 1<<20)+`"}`); w.Code != 413 {
		t.Fatal(w.Code, w.Body.String())
	}
	if w := request(t, s, "GET", "/api/v1/environment", ""); w.Code != 200 || strings.Contains(w.Body.String(), "probe-secret") {
		t.Fatal(w.Code, w.Body.String())
	}
}

func TestConfigSecretRoundTripRevisionPermissionsAndPaths(t *testing.T) {
	s := testService(t, 1)
	w := request(t, s, "PUT", "/api/v1/config", `{"revision":"","config":{"models":{"drawing":{"model":"mock","api_key":"test-secret-key","api_key_env":"MY_KEY","headers":{"Authorization":"Bearer header-secret"},"base_url":"https://user:pass@model.example/v1?key=url-secret"}},"session":{"max_turns":128}}}`)
	if w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	for _, secret := range []string{"test-secret-key", "header-secret", "url-secret", "user:pass"} {
		if strings.Contains(w.Body.String(), secret) {
			t.Fatalf("secret echoed %s", w.Body.String())
		}
	}
	view := data(t, w)
	revision := view["revision"].(string)
	cfg := view["config"].(map[string]any)
	cfg["session"].(map[string]any)["max_turns"] = float64(64)
	b, _ := json.Marshal(map[string]any{"revision": revision, "config": cfg})
	if w = request(t, s, "PUT", "/api/v1/config", string(b)); w.Code != 200 {
		t.Fatal(w.Body.String())
	}
	disk, err := s.config.root.ReadFile(s.config.name)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(disk, []byte("test-secret-key")) || !bytes.Contains(disk, []byte("header-secret")) || !bytes.Contains(disk, []byte("url-secret")) {
		t.Fatal("redacted placeholder lost secret")
	}
	st, err := s.config.root.Stat(s.config.name)
	if err != nil || st.Mode().Perm() != 0600 {
		t.Fatalf("mode %v %v", st, err)
	}
	if w = request(t, s, "PUT", "/api/v1/config", string(b)); w.Code != 409 {
		t.Fatal(w.Code, w.Body.String())
	}
	if w = request(t, s, "PUT", "/api/v1/config", `{"revision":"","config":{},"path":"/etc/hosts"}`); w.Code != 400 {
		t.Fatal(w.Code, w.Body.String())
	}
	if w = request(t, s, "GET", "/api/v1/config?path=/etc/hosts", ""); strings.Contains(w.Body.String(), "localhost") {
		t.Fatal("path query read external file")
	}
}

func TestConfigSymlinkAndMalformedSecretsNeverEcho(t *testing.T) {
	dir := t.TempDir()
	outside := filepath.Join(dir, "outside.json")
	if err := os.WriteFile(outside, []byte(`{"api_key":"private-value"}`), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(dir, "runner.json")); err != nil {
		t.Skip(err)
	}
	if c, err := OpenConfig(filepath.Join(dir, "runner.json")); err == nil {
		c.Close()
		t.Fatal("symlink config accepted")
	}
	s := testService(t, 1)
	if err := s.config.root.WriteFile(s.config.name, []byte("api_key: [private-value\n"), 0600); err != nil {
		t.Fatal(err)
	}
	w := request(t, s, "GET", "/api/v1/config", "")
	if w.Code != 500 || strings.Contains(w.Body.String(), "private-value") {
		t.Fatal(w.Code, w.Body.String())
	}
}

func TestRunStorePersistenceHalfTailAndIsolatedWorkspaces(t *testing.T) {
	dir := t.TempDir()
	store, err := OpenStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	first, err := store.CreateRun("first")
	if err != nil {
		t.Fatal(err)
	}
	second, err := store.CreateRun("second")
	if err != nil {
		t.Fatal(err)
	}
	if first.ID == second.ID || first.Execution != "unconfigured" {
		t.Fatal(first, second)
	}
	a, _ := store.Workspace(first.ID)
	b, _ := store.Workspace(second.ID)
	if err = a.WriteFile("figure.tex", []byte("one"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err = b.ReadFile("figure.tex"); !os.IsNotExist(err) {
		t.Fatal("workspaces overlap", err)
	}
	a.Close()
	b.Close()
	if _, err = store.AppendEvent(first.ID, "tool.completed", map[string]any{"ok": true}); err != nil {
		t.Fatal(err)
	}
	filename := filepath.Join(dir, "runs", first.ID, "events.jsonl")
	f, err := os.OpenFile(filename, os.O_APPEND|os.O_WRONLY, 0600)
	if err != nil {
		t.Fatal(err)
	}
	_, err = f.WriteString(`{"seq":3`)
	f.Close()
	if err != nil {
		t.Fatal(err)
	}
	before, _ := os.ReadFile(filename)
	events, err := store.Events(first.ID, 1, 200)
	if err != nil || len(events) != 1 || events[0].Seq != 2 {
		t.Fatal(events, err)
	}
	after, _ := os.ReadFile(filename)
	if !bytes.Equal(before, after) {
		t.Fatal("history read mutated incomplete tail")
	}
	store.Close()
	store, err = OpenStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	if len(store.ListRuns()) != 2 {
		t.Fatal(store.ListRuns())
	}
	event, err := store.AppendEvent(first.ID, "run.status", map[string]string{"status": "queued"})
	if err != nil || event.Seq != 3 {
		t.Fatal(event, err)
	}
	events, err = store.Events(first.ID, 0, 1)
	if err != nil || len(events) != 1 || events[0].Seq != 1 {
		t.Fatal(events, err)
	}
	if _, err = store.Events(first.ID, 99, 10); err == nil {
		t.Fatal("future cursor accepted")
	}
}

func TestArtifactOpaqueIDsContainmentAndRanges(t *testing.T) {
	s := testService(t, 1)
	run, err := s.store.CreateRun("artifact")
	if err != nil {
		t.Fatal(err)
	}
	root, err := s.store.Workspace(run.ID)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	if err = root.WriteFile("figure.tex", []byte("source-text"), 0600); err != nil {
		t.Fatal(err)
	}
	a, err := s.store.RegisterArtifact(run.ID, "figure.tex")
	if err != nil {
		t.Fatal(err)
	}
	target := "/api/v1/sessions/" + run.ID + "/artifacts/" + a.ID
	w := request(t, s, "GET", target, "")
	if w.Code != 200 || w.Body.String() != "source-text" {
		t.Fatal(w.Code, w.Body.String())
	}
	if !strings.Contains(w.Header().Get("Content-Disposition"), "attachment") || !strings.Contains(w.Header().Get("Content-Type"), "text/plain") {
		t.Fatal(w.Header())
	}
	for _, name := range []string{"../figure.tex", "/etc/hosts", "C:/secret.tex", "foo\\secret.tex", "runner.yaml", "session.jsonl", "index.html"} {
		if _, err = s.store.RegisterArtifact(run.ID, name); err == nil {
			t.Fatalf("accepted %q", name)
		}
	}
	if w = request(t, s, "GET", "/api/v1/sessions/"+run.ID+"/artifacts/figure.tex", ""); w.Code != 404 {
		t.Fatal(w.Code)
	}
	outside := filepath.Join(t.TempDir(), "secret.tex")
	if err = os.WriteFile(outside, []byte("outside-secret"), 0600); err != nil {
		t.Fatal(err)
	}
	if err = root.Symlink(outside, "escape.tex"); err != nil {
		t.Skip(err)
	}
	if _, err = s.store.RegisterArtifact(run.ID, "escape.tex"); err == nil {
		t.Fatal("escaping symlink registered")
	}
	// Replace an already registered regular file with an escaping symlink: open
	// must enforce containment again, rather than rely on registration checks.
	if err = root.Remove("figure.tex"); err != nil {
		t.Fatal(err)
	}
	if err = root.Symlink(outside, "figure.tex"); err != nil {
		t.Fatal(err)
	}
	if w = request(t, s, "GET", target, ""); w.Code != 404 || strings.Contains(w.Body.String(), "outside-secret") {
		t.Fatal(w.Code, w.Body.String())
	}
}

func TestSSEReplayLiveReconnectAndConnectionLimit(t *testing.T) {
	s := testService(t, 1)
	run, err := s.store.CreateRun("events")
	if err != nil {
		t.Fatal(err)
	}
	// Rewrite only the test request's Host to the server's configured loopback
	// authority; httptest listener's assigned port differs.
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { r.Host = "127.0.0.1:8090"; s.ServeHTTP(w, r) }))
	defer ts.Close()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	req, _ := http.NewRequestWithContext(ctx, "GET", ts.URL+"/api/v1/sessions/"+run.ID+"/events/stream", nil)
	req.Header.Set("Authorization", "Bearer "+s.Token())
	response, err := ts.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	if response.StatusCode != 200 || !strings.HasPrefix(response.Header.Get("Content-Type"), "text/event-stream") {
		t.Fatal(response.Status, response.Header)
	}
	reader := bufio.NewReader(response.Body)
	readEvent := func() string {
		t.Helper()
		var lines strings.Builder
		for {
			line, e := reader.ReadString('\n')
			if e != nil {
				t.Fatal(e)
			}
			lines.WriteString(line)
			if line == "\n" {
				return lines.String()
			}
		}
	}
	if got := readEvent(); !strings.Contains(got, "id: 1\n") || !strings.Contains(got, "run.created") {
		t.Fatal(got)
	}
	second, _ := http.NewRequest("GET", req.URL.String(), nil)
	second.Header.Set("Authorization", "Bearer "+s.Token())
	denied, err := ts.Client().Do(second)
	if err != nil {
		t.Fatal(err)
	}
	io.Copy(io.Discard, denied.Body)
	denied.Body.Close()
	if denied.StatusCode != 429 {
		t.Fatal(denied.Status)
	}
	event, err := s.store.AppendEvent(run.ID, "tool.completed", map[string]bool{"ok": true})
	if err != nil {
		t.Fatal(err)
	}
	if got := readEvent(); !strings.Contains(got, fmt.Sprintf("id: %d\n", event.Seq)) {
		t.Fatal(got)
	}
	cancel()
	response.Body.Close()
	w := request(t, s, "GET", "/api/v1/sessions/"+run.ID+"/events?after=1", "")
	if w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	events := data(t, w)["events"].([]any)
	if len(events) != 1 || events[0].(map[string]any)["seq"] != float64(2) {
		t.Fatal(events)
	}
	if _, ok := s.store.GetRun(run.ID); !ok {
		t.Fatal("HTTP disconnect removed task")
	}
}

func TestConcurrentEventSequencesAndStoreReload(t *testing.T) {
	dir := t.TempDir()
	s, err := OpenStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	run, err := s.CreateRun("concurrent")
	if err != nil {
		t.Fatal(err)
	}
	errs := make(chan error, 20)
	for i := 0; i < 20; i++ {
		go func(i int) { _, err := s.AppendEvent(run.ID, "message.completed", map[string]int{"n": i}); errs <- err }(i)
	}
	for i := 0; i < 20; i++ {
		select {
		case err := <-errs:
			if err != nil {
				t.Fatal(err)
			}
		case <-time.After(5 * time.Second):
			t.Fatal("event append blocked")
		}
	}
	s.Close()
	s, err = OpenStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	events, err := s.Events(run.ID, 0, 100)
	if err != nil || len(events) != 21 {
		t.Fatal(len(events), err)
	}
	for i, e := range events {
		if e.Seq != uint64(i+1) {
			t.Fatal(e)
		}
	}
}

func TestEnvironmentDropsLocalPathsAndHome(t *testing.T) {
	dir := t.TempDir()
	stateDir := filepath.Join(dir, "state")
	resourceRoot := filepath.Join(dir, "resources")
	home, err := os.UserHomeDir()
	if err != nil {
		t.Fatal(err)
	}
	s, err := New(Options{
		StateDir:     stateDir,
		ConfigPath:   filepath.Join(dir, "config", "runner.yaml"),
		Origin:       "http://127.0.0.1:8090",
		ResourceRoot: resourceRoot,
		Environment: func(context.Context) (map[string]any, error) {
			return map[string]any{
				"drawing_mode":  "luadraw",
				"usable":        true,
				"luadraw_root":  resourceRoot,
				"luadraw_files": filepath.Join(resourceRoot, "luadraw"),
				"tools": map[string]any{
					"lualatex": map[string]any{"path": filepath.Join(home, "bin", "lualatex"), "usable": true, "version": "LuaTeX 1.18"},
				},
				"packages":  map[string]any{"luadraw.sty": filepath.Join(resourceRoot, "luadraw.sty")},
				"probe_log": "root=" + resourceRoot + " home=" + filepath.Join(home, ".texlive") + " state=" + stateDir,
				"fallback_candidates": []any{
					map[string]any{"lua": "texlua", "usable": true, "log": filepath.Join(home, "cache", "probe.log")},
				},
			}, nil
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	w := request(t, s, "GET", "/api/v1/environment", "")
	if w.Code != 200 {
		t.Fatalf("%d %s", w.Code, w.Body.String())
	}
	body := w.Body.String()
	for _, secret := range []string{stateDir, resourceRoot, home, filepath.Join(home, ".texlive")} {
		if secret != "" && strings.Contains(body, secret) {
			t.Fatalf("environment leaked %q: %s", secret, body)
		}
	}
	data := data(t, w)
	if data["luadraw_root"] != nil {
		t.Fatalf("luadraw_root must be omitted: %v", data)
	}
	tools := data["tools"].(map[string]any)
	lualatex := tools["lualatex"].(map[string]any)
	if lualatex["usable"] != true || lualatex["path"] != nil {
		t.Fatalf("tool projection: %v", lualatex)
	}
	packages := data["packages"].(map[string]any)
	if packages["luadraw.sty"] != true {
		t.Fatalf("package presence not projected: %v", packages)
	}
	log, _ := data["probe_log"].(string)
	for _, marker := range []string{"<state>", "<resources>", "<home>"} {
		if !strings.Contains(log, marker) {
			t.Fatalf("probe log missing %s: %s", marker, log)
		}
	}
}
