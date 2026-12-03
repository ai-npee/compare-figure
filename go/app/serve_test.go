package app

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestServeRejectsNonLoopbackAndExtraArguments(t *testing.T) {
	for _, args := range [][]string{{"serve", "--listen", "0.0.0.0:0"}, {"serve", "--listen", ":0"}, {"serve", "--listen", "localhost:0"}, {"serve", "unexpected"}} {
		var out, errOut bytes.Buffer
		if code := Run(context.Background(), args, strings.NewReader(""), &out, &errOut); code != 2 {
			t.Fatal(args, code, out.String())
		}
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
