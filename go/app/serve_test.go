package app

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestServeRejectsInvalidListenAndAllowsExplicitWildcard(t *testing.T) {
	for _, args := range [][]string{{"serve", "--listen", ":0"}, {"serve", "--listen", "localhost:0"}, {"serve", "unexpected"}} {
		var out, errOut bytes.Buffer
		if code := Run(context.Background(), args, strings.NewReader(""), &out, &errOut); code != 2 {
			t.Fatal(args, code, out.String())
		}
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	lines := make(chan []byte, 2)
	done := make(chan int, 1)
	state := filepath.Join(t.TempDir(), "state")
	go func() {
		done <- Run(ctx, []string{"serve", "--listen", "0.0.0.0:0", "--state-dir", state}, strings.NewReader(""), startupWriter{lines}, &bytes.Buffer{})
	}()
	var startup struct {
		URL     string `json:"url"`
		Warning string `json:"network_warning"`
	}
	select {
	case line := <-lines:
		if err := json.Unmarshal(line, &startup); err != nil {
			t.Fatal(err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("wildcard serve did not start")
	}
	if !strings.Contains(startup.Warning, "WARNING") || !strings.Contains(startup.Warning, "firewall") {
		t.Fatalf("missing wildcard listen warning: %+v", startup)
	}
	cancel()
	select {
	case code := <-done:
		if code != 0 {
			t.Fatalf("serve exit=%d", code)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("serve did not stop")
	}
}

func TestServeRequiresUsableResourceRoot(t *testing.T) {
	dir := t.TempDir()
	var out, errOut bytes.Buffer
	args := []string{"serve", "--listen", "127.0.0.1:0", "--state-dir", filepath.Join(dir, "state"), "--resource-root", filepath.Join(dir, "missing-resources")}
	if code := Run(context.Background(), args, strings.NewReader(""), &out, &errOut); code != 2 {
		t.Fatalf("invalid resource root accepted: %d %s %s", code, out.String(), errOut.String())
	}
	if strings.Contains(out.String(), "access_token") {
		t.Fatal("failed startup emitted a token")
	}
}

// startupWriter hands one startup line to the test without sharing bytes.Buffer
// with the serving goroutine; the token is used only in the Authorization header.
type startupWriter struct{ line chan []byte }

func (w startupWriter) Write(b []byte) (int, error) {
	w.line <- append([]byte(nil), b...)
	return len(b), nil
}

func TestServeStartupHealthAndGracefulShutdown(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	lines := make(chan []byte, 4)
	done := make(chan int, 1)
	go func() {
		done <- Run(ctx, []string{"serve", "--listen", "127.0.0.1:0", "--state-dir", filepath.Join(t.TempDir(), "state")}, strings.NewReader(""), startupWriter{lines}, &bytes.Buffer{})
	}()
	var startup struct {
		URL         string `json:"url"`
		Token       string `json:"access_token"`
		Runner      bool   `json:"runner_execution"`
		RunnerKind  string `json:"runner"`
		EventStream string `json:"event_stream"`
	}
	select {
	case b := <-lines:
		if err := json.Unmarshal(b, &startup); err != nil {
			t.Fatal(err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("serve did not start")
	}
	if startup.URL == "" || startup.Token == "" || !startup.Runner || startup.RunnerKind != "real" || startup.EventStream != "helper-status-summary" {
		t.Fatalf("invalid startup %+v", startup)
	}
	req, err := http.NewRequest("GET", startup.URL+"/api/v1/health", nil)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Authorization", fmt.Sprintf("Bearer %s", startup.Token))
	client := &http.Client{Timeout: 5 * time.Second}
	response, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	healthBody, _ := io.ReadAll(response.Body)
	response.Body.Close()
	if response.StatusCode != 200 || !strings.Contains(string(healthBody), `"runner_execution":true`) {
		t.Fatalf("%s %s", response.Status, healthBody)
	}
	cancel()
	select {
	case code := <-done:
		if code != 0 {
			t.Fatal(code)
		}
	case <-time.After(6 * time.Second):
		t.Fatal("serve shutdown blocked")
	}
}

func writeBuiltConsole(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	files := map[string]string{
		"index.html":    `<!doctype html><html><body><div id="app"></div><script type="module" src="./assets/app.js"></script></body></html>`,
		"assets/app.js": "console.log('console-bundle')\n",
	}
	for name, body := range files {
		full := filepath.Join(root, name)
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

func TestServeRejectsInvalidWebRoot(t *testing.T) {
	empty := t.TempDir()
	source := t.TempDir()
	for name, body := range map[string]string{"index.html": "<!doctype html>", "vite.config.ts": "export default {}\n", "package.json": "{}\n"} {
		if err := os.WriteFile(filepath.Join(source, name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	file := filepath.Join(t.TempDir(), "index.html")
	if err := os.WriteFile(file, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, root := range []string{empty, source, file, filepath.Join(t.TempDir(), "missing")} {
		var out, errOut bytes.Buffer
		args := []string{"serve", "--listen", "127.0.0.1:0", "--state-dir", filepath.Join(t.TempDir(), "state"), "--web-root", root}
		if code := Run(context.Background(), args, strings.NewReader(""), &out, &errOut); code != 2 {
			t.Fatalf("%s accepted: %d %s %s", root, code, out.String(), errOut.String())
		}
		if strings.Contains(out.String(), "access_token") {
			t.Fatalf("%s: failed startup emitted a token", root)
		}
	}
}

func TestServeServesBuiltConsoleAndKeepsAPIAuth(t *testing.T) {
	root := writeBuiltConsole(t)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	lines := make(chan []byte, 4)
	done := make(chan int, 1)
	go func() {
		done <- Run(ctx, []string{"serve", "--listen", "127.0.0.1:0", "--state-dir", filepath.Join(t.TempDir(), "state"), "--web-root", root}, strings.NewReader(""), startupWriter{lines}, &bytes.Buffer{})
	}()
	var startup struct {
		URL   string `json:"url"`
		Token string `json:"access_token"`
		UIURL string `json:"ui_url"`
		UI    bool   `json:"ui"`
	}
	select {
	case b := <-lines:
		if err := json.Unmarshal(b, &startup); err != nil {
			t.Fatal(err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("serve did not start")
	}
	if !startup.UI || startup.UIURL != startup.URL+"/" {
		t.Fatalf("invalid ui startup %+v", startup)
	}
	client := &http.Client{Timeout: 5 * time.Second}
	// The console document and its assets are public on the loopback origin.
	response, err := client.Get(startup.UIURL)
	if err != nil {
		t.Fatal(err)
	}
	document, _ := io.ReadAll(response.Body)
	response.Body.Close()
	if response.StatusCode != http.StatusOK || !strings.Contains(string(document), `id="app"`) {
		t.Fatalf("document %s %s", response.Status, document)
	}
	if strings.Contains(string(document), startup.Token) {
		t.Fatal("token leaked into the console document")
	}
	if csp := response.Header.Get("Content-Security-Policy"); csp == "" || strings.Contains(csp, "unsafe-inline") || strings.Contains(csp, "unsafe-eval") {
		t.Fatalf("unexpected csp %q", csp)
	}
	response, err = client.Get(startup.URL + "/assets/app.js")
	if err != nil {
		t.Fatal(err)
	}
	asset, _ := io.ReadAll(response.Body)
	response.Body.Close()
	if response.StatusCode != http.StatusOK || !strings.Contains(string(asset), "console-bundle") {
		t.Fatalf("asset %s %s", response.Status, asset)
	}
	// The API boundary is unchanged: no token, no data.
	response, err = client.Get(startup.URL + "/api/v1/health")
	if err != nil {
		t.Fatal(err)
	}
	unauthorized, _ := io.ReadAll(response.Body)
	response.Body.Close()
	if response.StatusCode != http.StatusUnauthorized {
		t.Fatalf("api without token %s %s", response.Status, unauthorized)
	}
	req, err := http.NewRequest("GET", startup.URL+"/api/v1/health", nil)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Authorization", fmt.Sprintf("Bearer %s", startup.Token))
	response, err = client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	health, _ := io.ReadAll(response.Body)
	response.Body.Close()
	if response.StatusCode != http.StatusOK || !strings.Contains(string(health), `"runner_execution":true`) {
		t.Fatalf("api with token %s %s", response.Status, health)
	}
	cancel()
	select {
	case code := <-done:
		if code != 0 {
			t.Fatal(code)
		}
	case <-time.After(6 * time.Second):
		t.Fatal("serve shutdown blocked")
	}
}
