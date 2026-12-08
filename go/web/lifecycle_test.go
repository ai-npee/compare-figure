package web

import (
	"context"
	"encoding/json"
	"errors"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/ai-npee/compare-figure/go/runner"
)

// fakeRunner records runner options and lets tests block, fail or deliver
// without a paid model. It is the only execution path used by these tests.
type fakeRunner struct {
	mu       sync.Mutex
	calls    []runner.Options
	checkErr error
	check    func(context.Context, runner.Options) (runner.Object, error)
	run      func(context.Context, runner.Options) (runner.Object, error)
}

func (f *fakeRunner) Run(ctx context.Context, opts runner.Options) (runner.Object, error) {
	f.mu.Lock()
	f.calls = append(f.calls, opts)
	f.mu.Unlock()
	if opts.Check {
		if f.checkErr != nil {
			return nil, f.checkErr
		}
		if f.check != nil {
			return f.check(ctx, opts)
		}
		return runner.Object{"ok": true, "check": true, "api_contacted": false}, nil
	}
	if f.run != nil {
		return f.run(ctx, opts)
	}
	return runner.Object{"ok": true, "submitted": true, "warnings": []string{}}, nil
}

func (f *fakeRunner) snapshot() []runner.Options {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]runner.Options(nil), f.calls...)
}

func newLifecycleService(t *testing.T, fake *fakeRunner) (*Server, string) {
	t.Helper()
	dir := t.TempDir()
	s, err := New(Options{
		StateDir:     filepath.Join(dir, "state"),
		ConfigPath:   filepath.Join(dir, "config", "runner.yaml"),
		Origin:       "http://127.0.0.1:8090",
		ResourceRoot: filepath.Join(dir, "resources"),
		Runner:       fake.Run,
		MaxSSE:       2,
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	return s, dir
}

func uploadAsset(t *testing.T, s *Server) (string, string) {
	t.Helper()
	contentType, body := multipartImage(t, "figure.png", pngBytes(t, 4, 3, false), nil)
	w := upload(t, s, contentType, body)
	if w.Code != 201 {
		t.Fatalf("asset upload: %d %s", w.Code, w.Body.String())
	}
	asset := data(t, w)["asset"].(map[string]any)
	id := asset["id"].(string)
	_, path, err := s.Store().Asset(id)
	if err != nil {
		t.Fatal(err)
	}
	return id, path
}

func createExecutionRun(t *testing.T, s *Server, assetID, contextText, mode string) map[string]any {
	t.Helper()
	body, _ := json.Marshal(map[string]string{"label": "figure", "asset_id": assetID, "context": contextText, "drawing_mode": mode})
	w := request(t, s, "POST", "/api/v1/runs", string(body))
	if w.Code != 201 {
		t.Fatalf("create run: %d %s", w.Code, w.Body.String())
	}
	return data(t, w)
}

func waitStatus(t *testing.T, s *Server, id, want string) Run {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		if run, ok := s.Store().GetRun(id); ok && run.Status == want {
			return run
		}
		time.Sleep(5 * time.Millisecond)
	}
	run, _ := s.Store().GetRun(id)
	t.Fatalf("run status %q, want %q", run.Status, want)
	return Run{}
}

func writeDeliverables(t *testing.T, out string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Join(out, "预览"), 0700); err != nil {
		t.Errorf("create preview dir: %v", err)
	}
	for name, content := range map[string]string{
		"submitted.pdf":    "pdf-bytes",
		"submitted.tex":    "tex-bytes",
		"预览/submitted.png": "png-bytes",
	} {
		if err := os.WriteFile(filepath.Join(out, filepath.FromSlash(name)), []byte(content), 0600); err != nil {
			t.Errorf("write %s: %v", name, err)
		}
	}
}

func TestRunLifecycleAcceptedArtifactsAndNoLeaks(t *testing.T) {
	fake := &fakeRunner{}
	started := make(chan runner.Options, 4)
	release := make(chan struct{})
	fake.run = func(ctx context.Context, opts runner.Options) (runner.Object, error) {
		started <- opts
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-release:
		}
		writeDeliverables(t, opts.Out)
		return runner.Object{"ok": true, "submitted": true, "best_overlap": 0.42, "scale_dev": 0.02, "uncertain": false, "accepted_as_is": false, "submit_attempts": 1, "warnings": []string{"preview rebuilt"}, "source_language": "luadraw", "engine": "lualatex", "backend": "luadraw"}, nil
	}
	s, dir := newLifecycleService(t, fake)
	assetID, assetPath := uploadAsset(t, s)
	contextText := "SECRET-CONTEXT figure 11.86"
	runData := createExecutionRun(t, s, assetID, contextText, "luadraw")
	id := runData["id"].(string)
	if runData["execution"] != "runner" || runData["status"] != "running" || runData["drawing_mode"] != "luadraw" || runData["asset_id"] != assetID {
		t.Fatalf("unexpected run: %v", runData)
	}
	if runData["context_bytes"] != float64(len(contextText)) {
		t.Fatal(runData)
	}
	encoded, _ := json.Marshal(runData)
	for _, secret := range []string{contextText, s.store.Dir(), s.config.Path(), assetPath, s.Token()} {
		if strings.Contains(string(encoded), secret) {
			t.Fatalf("run response leaked %q: %s", secret, encoded)
		}
	}
	// The single active-run lock rejects a second execution.
	secondBody, _ := json.Marshal(map[string]string{"asset_id": assetID})
	if w := request(t, s, "POST", "/api/v1/runs", string(secondBody)); w.Code != 409 || !strings.Contains(w.Body.String(), "run_busy") {
		t.Fatal(w.Code, w.Body.String())
	}
	opts := <-started
	workspace, err := s.Store().WorkspacePath(id)
	if err != nil {
		t.Fatal(err)
	}
	if opts.Out != workspace || opts.Config != s.config.Path() || opts.ResourceRoot != filepath.Join(dir, "resources") {
		t.Fatalf("runner options: %+v", opts)
	}
	if opts.Original != assetPath || opts.Context != contextText || opts.DrawingMode != "luadraw" || opts.Resume || opts.Check {
		t.Fatalf("runner options: %+v", opts)
	}
	calls := fake.snapshot()
	if len(calls) < 2 || !calls[0].Check || calls[0].Out == "" || !strings.Contains(calls[0].Out, ".precheck-") {
		t.Fatalf("precheck call missing: %+v", calls)
	}
	close(release)
	run := waitStatus(t, s, id, "accepted")
	if run.Result == nil || !run.Result.OK || !run.Result.Submitted || run.Result.BestOverlap == nil || *run.Result.BestOverlap != 0.42 {
		t.Fatalf("result summary: %+v", run.Result)
	}
	if run.Result.SourceLanguage != "luadraw" || len(run.Result.Warnings) != 1 {
		t.Fatalf("result summary: %+v", run.Result)
	}
	w := request(t, s, "GET", "/api/v1/runs/"+id, "")
	detail := data(t, w)
	artifacts := detail["artifacts"].([]any)
	names := map[string]string{}
	for _, item := range artifacts {
		artifact := item.(map[string]any)
		names[artifact["name"].(string)] = artifact["id"].(string)
	}
	if names["submitted.pdf"] == "" || names["submitted.tex"] == "" || names["submitted.png"] == "" {
		t.Fatalf("artifacts: %v", names)
	}
	artifact := request(t, s, "GET", "/api/v1/sessions/"+id+"/artifacts/"+names["submitted.pdf"], "")
	if artifact.Code != 200 || artifact.Body.String() != "pdf-bytes" {
		t.Fatal(artifact.Code, artifact.Body.String())
	}
	// The whole GET response stays path- and transcript-free.
	encoded, _ = json.Marshal(detail)
	for _, secret := range []string{workspace, s.store.Dir(), s.config.Path(), assetPath, contextText} {
		if strings.Contains(string(encoded), secret) {
			t.Fatalf("run detail leaked %q", secret)
		}
	}
	events, err := s.Store().Events(id, 0, 200)
	if err != nil {
		t.Fatal(err)
	}
	types := []string{}
	for _, event := range events {
		types = append(types, event.Type)
		payload, _ := json.Marshal(event)
		for _, secret := range []string{workspace, s.store.Dir(), assetPath, contextText} {
			if strings.Contains(string(payload), secret) {
				t.Fatalf("event %s leaked %q", event.Type, secret)
			}
		}
	}
	if strings.Join(types, ",") != "run.created,run.started,run.completed" {
		t.Fatalf("event types: %v", types)
	}
	// Cancel after completion is a truthful conflict, not a silent no-op.
	if w = request(t, s, "POST", "/api/v1/runs/"+id+"/cancel", ""); w.Code != 409 {
		t.Fatal(w.Code, w.Body.String())
	}
	if w = request(t, s, "POST", "/api/v1/runs/"+id+"/resume", ""); w.Code != 409 {
		t.Fatal(w.Code, w.Body.String())
	}
}

func TestRunCancelThenResumeSameWorkspace(t *testing.T) {
	fake := &fakeRunner{}
	started := make(chan runner.Options, 4)
	var attempt int32
	fake.run = func(ctx context.Context, opts runner.Options) (runner.Object, error) {
		started <- opts
		if atomic.AddInt32(&attempt, 1) == 1 {
			<-ctx.Done()
			return nil, ctx.Err()
		}
		writeDeliverables(t, opts.Out)
		return runner.Object{"ok": true, "submitted": true, "warnings": []string{}}, nil
	}
	s, _ := newLifecycleService(t, fake)
	assetID, assetPath := uploadAsset(t, s)
	runData := createExecutionRun(t, s, assetID, "context", "mixed")
	id := runData["id"].(string)
	first := <-started
	if w := request(t, s, "POST", "/api/v1/runs/"+id+"/cancel", ""); w.Code != 202 {
		t.Fatal(w.Code, w.Body.String())
	}
	run := waitStatus(t, s, id, "cancelled")
	if run.CancelRequested {
		t.Fatal("cancel_requested must clear after terminal status")
	}
	// Resume after an explicit cancel reuses the same workspace and stored
	// inputs; the request accepts no replacement input fields.
	if w := request(t, s, "POST", "/api/v1/runs/"+id+"/resume", `{"asset_id":"replacement"}`); w.Code != 400 {
		t.Fatal(w.Code, w.Body.String())
	}
	if w := request(t, s, "POST", "/api/v1/runs/"+id+"/resume", ""); w.Code != 202 {
		t.Fatal(w.Code, w.Body.String())
	}
	second := <-started
	if second.Out != first.Out || second.Out == "" {
		t.Fatalf("workspace changed across resume: %q vs %q", first.Out, second.Out)
	}
	if second.Resume || second.Original != assetPath || second.Context != "context" || second.DrawingMode != "mixed" {
		t.Fatalf("resume options: %+v", second)
	}
	run = waitStatus(t, s, id, "accepted")
	if run.Result == nil || !run.Result.OK {
		t.Fatal(run.Result)
	}
	if w := request(t, s, "POST", "/api/v1/runs/"+id+"/resume", ""); w.Code != 409 {
		t.Fatal(w.Code, w.Body.String())
	}
	// Legacy register-only runs cannot be cancelled or resumed as executions.
	legacy := data(t, request(t, s, "POST", "/api/v1/runs", `{"label":"legacy"}`))
	legacyID := legacy["id"].(string)
	if legacy["execution"] != "unconfigured" {
		t.Fatal(legacy)
	}
	if w := request(t, s, "POST", "/api/v1/runs/"+legacyID+"/cancel", ""); w.Code != 409 {
		t.Fatal(w.Code, w.Body.String())
	}
	if w := request(t, s, "POST", "/api/v1/runs/"+legacyID+"/resume", ""); w.Code != 409 {
		t.Fatal(w.Code, w.Body.String())
	}
	if w := request(t, s, "POST", "/api/v1/runs/"+strings.Repeat("f", 48)+"/cancel", ""); w.Code != 404 {
		t.Fatal(w.Code)
	}
}

func TestRunPrecheckFailureCreatesNoRunAndLeaksNothing(t *testing.T) {
	fake := &fakeRunner{}
	s, dir := newLifecycleService(t, fake)
	fake.checkErr = errors.New("no usable toolchain under " + filepath.Join(dir, "state", "runs", ".precheck-x") + "; api_key=sk-supersecret123; Authorization: Bearer topsecret")
	assetID, _ := uploadAsset(t, s)
	body, _ := json.Marshal(map[string]string{"asset_id": assetID, "context": "x"})
	w := request(t, s, "POST", "/api/v1/runs", string(body))
	if w.Code != 422 || !strings.Contains(w.Body.String(), "precheck_failed") {
		t.Fatal(w.Code, w.Body.String())
	}
	for _, secret := range []string{"sk-supersecret123", "topsecret", filepath.Join(dir, "state"), "sk-"} {
		if strings.Contains(w.Body.String(), secret) {
			t.Fatalf("precheck error leaked %q: %s", secret, w.Body.String())
		}
	}
	if !strings.Contains(w.Body.String(), "[redacted]") {
		t.Fatalf("credential-shaped text was not redacted: %s", w.Body.String())
	}
	runs := data(t, request(t, s, "GET", "/api/v1/runs", ""))["runs"]
	if list, _ := runs.([]any); len(list) != 0 {
		t.Fatalf("precheck failure created a run: %v", list)
	}
	calls := fake.snapshot()
	if len(calls) != 1 || !calls[0].Check {
		t.Fatalf("expected one precheck call, got %+v", calls)
	}
}

func TestRunResumeUsesExistingRunJSONAndScrubsFailure(t *testing.T) {
	fake := &fakeRunner{}
	started := make(chan runner.Options, 4)
	var attempt int32
	fake.run = func(ctx context.Context, opts runner.Options) (runner.Object, error) {
		started <- opts
		if atomic.AddInt32(&attempt, 1) == 1 {
			if err := os.WriteFile(filepath.Join(opts.Out, "run.json"), []byte(`{"version":3}`), 0600); err != nil {
				t.Errorf("write run.json: %v", err)
			}
			return nil, errors.New("compile failed at " + opts.Out + " with Bearer secret-token")
		}
		writeDeliverables(t, opts.Out)
		return runner.Object{"ok": true, "submitted": true, "warnings": []string{"warning at " + opts.Out}}, nil
	}
	s, _ := newLifecycleService(t, fake)
	assetID, _ := uploadAsset(t, s)
	runData := createExecutionRun(t, s, assetID, "context", "latex")
	id := runData["id"].(string)
	first := <-started
	run := waitStatus(t, s, id, "failed")
	if run.Error == nil || run.Error.Code != "run_failed" {
		t.Fatalf("failure metadata: %+v", run.Error)
	}
	if strings.Contains(run.Error.Detail, first.Out) || strings.Contains(run.Error.Detail, "secret-token") {
		t.Fatalf("failure detail leaked: %q", run.Error.Detail)
	}
	if !strings.Contains(run.Error.Detail, "<path>") {
		t.Fatalf("workspace path was not replaced: %q", run.Error.Detail)
	}
	if w := request(t, s, "POST", "/api/v1/runs/"+id+"/resume", ""); w.Code != 202 {
		t.Fatal(w.Code, w.Body.String())
	}
	second := <-started
	if !second.Resume || second.Original != "" || second.Context != "" || second.Out != first.Out {
		t.Fatalf("resume options: %+v", second)
	}
	run = waitStatus(t, s, id, "accepted")
	if run.Result == nil || len(run.Result.Warnings) != 1 {
		t.Fatal(run.Result)
	}
	if strings.Contains(run.Result.Warnings[0], first.Out) {
		t.Fatalf("warning leaked workspace path: %q", run.Result.Warnings[0])
	}
}

func TestRunRequestValidation(t *testing.T) {
	fake := &fakeRunner{}
	s, _ := newLifecycleService(t, fake)
	assetID, _ := uploadAsset(t, s)
	cases := []struct {
		name string
		body string
		want int
	}{
		{"unknown field", `{"label":"x","config":"/etc/hosts"}`, 400},
		{"context without asset", `{"context":"x"}`, 400},
		{"mode without asset", `{"drawing_mode":"mixed"}`, 400},
		{"missing asset", `{"asset_id":"` + strings.Repeat("a", 48) + `"}`, 404},
		{"invalid mode", `{"asset_id":"` + assetID + `","drawing_mode":"tikz"}`, 400},
		{"oversized context", `{"asset_id":"` + assetID + `","context":"` + strings.Repeat("x", maxRunContextBytes+1) + `"}`, 400},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			w := request(t, s, "POST", "/api/v1/runs", tc.body)
			if w.Code != tc.want {
				t.Fatalf("%d %s", w.Code, w.Body.String())
			}
		})
	}
	if len(fake.snapshot()) != 0 {
		t.Fatal("invalid requests reached the runner")
	}
}

func TestShutdownCancelsActiveRunAndWaits(t *testing.T) {
	fake := &fakeRunner{}
	started := make(chan runner.Options, 2)
	var returned int32
	fake.run = func(ctx context.Context, opts runner.Options) (runner.Object, error) {
		started <- opts
		<-ctx.Done()
		atomic.StoreInt32(&returned, 1)
		return nil, ctx.Err()
	}
	s, _ := newLifecycleService(t, fake)
	assetID, _ := uploadAsset(t, s)
	runData := createExecutionRun(t, s, assetID, "context", "luadraw")
	id := runData["id"].(string)
	<-started
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := s.Shutdown(ctx); err != nil {
		t.Fatal(err)
	}
	if atomic.LoadInt32(&returned) != 1 {
		t.Fatal("shutdown did not wait for the runner goroutine")
	}
	run, ok := s.Store().GetRun(id)
	if !ok || run.Status != "cancelled" {
		t.Fatalf("status after shutdown: %+v", run)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
}

func TestStoreMarksInterruptedRunnerRunResumable(t *testing.T) {
	dir := t.TempDir()
	store, err := OpenStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	run, err := store.CreateRunSpec(RunSpec{Label: "crash", Execution: "runner", DrawingMode: "luadraw", AssetID: strings.Repeat("a", 48)})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = store.StartRun(run.ID); err != nil {
		t.Fatal(err)
	}
	store.Close()
	store, err = OpenStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	loaded, ok := store.GetRun(run.ID)
	if !ok || loaded.Status != "resumable" {
		t.Fatalf("interrupted status: %+v", loaded)
	}
	events, err := store.Events(run.ID, 0, 100)
	if err != nil {
		t.Fatal(err)
	}
	if len(events) == 0 || events[len(events)-1].Type != "run.interrupted" {
		t.Fatalf("events: %+v", events)
	}
}

func TestShutdownWaitsForPrecheck(t *testing.T) {
	fake := &fakeRunner{}
	checkStarted := make(chan struct{})
	checkDone := make(chan struct{})
	fake.check = func(ctx context.Context, opts runner.Options) (runner.Object, error) {
		close(checkStarted)
		<-ctx.Done()
		close(checkDone)
		return nil, ctx.Err()
	}
	s, _ := newLifecycleService(t, fake)
	assetID, _ := uploadAsset(t, s)
	body, _ := json.Marshal(map[string]string{"asset_id": assetID})
	response := make(chan *httptest.ResponseRecorder, 1)
	go func() { response <- request(t, s, "POST", "/api/v1/runs", string(body)) }()
	select {
	case <-checkStarted:
	case w := <-response:
		t.Fatalf("create returned before precheck: %d %s", w.Code, w.Body.String())
	case <-time.After(5 * time.Second):
		t.Fatal("precheck did not start")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := s.Shutdown(ctx); err != nil {
		t.Fatal(err)
	}
	select {
	case <-checkDone:
	default:
		t.Fatal("shutdown returned before the precheck stopped")
	}
	w := <-response
	if w.Code != 503 || !strings.Contains(w.Body.String(), "shutting_down") {
		t.Fatalf("%d %s", w.Code, w.Body.String())
	}
	if runs := data(t, request(t, s, "GET", "/api/v1/runs", ""))["runs"].([]any); len(runs) != 0 {
		t.Fatalf("shutdown precheck created a run: %v", runs)
	}
}

func TestShutdownRejectsNewRuns(t *testing.T) {
	fake := &fakeRunner{}
	s, _ := newLifecycleService(t, fake)
	assetID, _ := uploadAsset(t, s)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := s.Shutdown(ctx); err != nil {
		t.Fatal(err)
	}
	body, _ := json.Marshal(map[string]string{"asset_id": assetID})
	w := request(t, s, "POST", "/api/v1/runs", string(body))
	if w.Code != 503 || !strings.Contains(w.Body.String(), "shutting_down") {
		t.Fatalf("%d %s", w.Code, w.Body.String())
	}
}

func TestRunUsesConfiguredDefaultDrawingMode(t *testing.T) {
	fake := &fakeRunner{}
	started := make(chan runner.Options, 2)
	fake.run = func(ctx context.Context, opts runner.Options) (runner.Object, error) {
		started <- opts
		return runner.Object{"ok": true, "submitted": true, "warnings": []string{}}, nil
	}
	s, _ := newLifecycleService(t, fake)
	if _, err := s.config.Write(map[string]any{"drawing": map[string]any{"mode": "mixed"}}, ""); err != nil {
		t.Fatal(err)
	}
	assetID, _ := uploadAsset(t, s)
	body, _ := json.Marshal(map[string]string{"asset_id": assetID})
	w := request(t, s, "POST", "/api/v1/runs", string(body))
	if w.Code != 201 {
		t.Fatal(w.Code, w.Body.String())
	}
	run := data(t, w)
	if run["drawing_mode"] != "mixed" {
		t.Fatalf("configured default mode not pinned: %v", run)
	}
	if opts := <-started; opts.DrawingMode != "mixed" {
		t.Fatalf("runner mode: %+v", opts)
	}
	waitStatus(t, s, run["id"].(string), "accepted")
}

func TestCancelBeforeLaunchSuppressesRunner(t *testing.T) {
	fake := &fakeRunner{}
	s, _ := newLifecycleService(t, fake)
	_, exec, err := s.beginExecution()
	if err != nil {
		t.Fatal(err)
	}
	s.runMu.Lock()
	s.active.id = "run-before-launch"
	cancelled := s.requestCancelExecutionLocked("run-before-launch")
	launched := s.launchExecutionLocked(exec)
	s.runMu.Unlock()
	if !cancelled {
		t.Fatal("bound execution was not found for cancellation")
	}
	if launched {
		t.Fatal("cancelled execution was allowed to launch")
	}
	s.endExecution(exec)
	if calls := fake.snapshot(); len(calls) != 0 {
		t.Fatalf("runner called after cancel: %+v", calls)
	}
}

func TestCancelledQueuedRunCannotBeStarted(t *testing.T) {
	fake := &fakeRunner{}
	s, _ := newLifecycleService(t, fake)
	assetID, _ := uploadAsset(t, s)
	run, err := s.store.CreateRunSpec(RunSpec{Execution: "runner", DrawingMode: "luadraw", AssetID: assetID, Context: "queued"})
	if err != nil {
		t.Fatal(err)
	}
	if _, requested, err := s.store.RequestCancel(run.ID); err != nil || !requested {
		t.Fatalf("request cancel: %v %v", requested, err)
	}
	if _, err := s.store.FinishRun(run.ID, "cancelled", nil, nil); err != nil {
		t.Fatal(err)
	}
	if _, err := s.store.StartRun(run.ID); err == nil {
		t.Fatal("StartRun resurrected a cancelled run")
	}
	if calls := fake.snapshot(); len(calls) != 0 {
		t.Fatalf("runner called: %+v", calls)
	}
}

func TestResumeClearsStaleArtifacts(t *testing.T) {
	fake := &fakeRunner{}
	s, _ := newLifecycleService(t, fake)
	assetID, _ := uploadAsset(t, s)
	run, err := s.store.CreateRunSpec(RunSpec{Execution: "runner", DrawingMode: "luadraw", AssetID: assetID, Context: "old attempt"})
	if err != nil {
		t.Fatal(err)
	}
	workspace, err := s.store.WorkspacePath(run.ID)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(workspace, "submitted.pdf"), []byte("old-pdf"), 0600); err != nil {
		t.Fatal(err)
	}
	artifact, err := s.store.RegisterArtifact(run.ID, "submitted.pdf")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.store.FinishRun(run.ID, "failed", nil, &RunError{Code: "run_failed", Message: "old attempt"}); err != nil {
		t.Fatal(err)
	}
	queued, err := s.store.SetResumeQueued(run.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(queued.Artifacts) != 0 {
		t.Fatalf("resume kept stale artifacts: %+v", queued.Artifacts)
	}
	if _, _, err := s.store.OpenArtifact(run.ID, artifact.ID); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("old artifact still resolvable: %v", err)
	}
	if got := s.store.Artifacts(run.ID); len(got) != 0 {
		t.Fatalf("artifact index not cleared: %+v", got)
	}
	raw, err := os.ReadFile(filepath.Join(s.store.Dir(), "runs", run.ID, "job.json"))
	if err != nil {
		t.Fatal(err)
	}
	var disk diskRun
	if err := json.Unmarshal(raw, &disk); err != nil {
		t.Fatal(err)
	}
	if len(disk.Artifacts) != 0 {
		t.Fatalf("persisted artifact index not cleared: %+v", disk.Artifacts)
	}
}

func TestExecuteRunDoesNotCallRunnerAfterCancel(t *testing.T) {
	fake := &fakeRunner{}
	s, _ := newLifecycleService(t, fake)
	assetID, _ := uploadAsset(t, s)
	run, err := s.store.CreateRunSpec(RunSpec{Execution: "runner", DrawingMode: "luadraw", AssetID: assetID, Context: "cancelled"})
	if err != nil {
		t.Fatal(err)
	}
	ctx, exec, err := s.beginExecution()
	if err != nil {
		t.Fatal(err)
	}
	s.runMu.Lock()
	s.active.id = run.ID
	if !s.requestCancelExecutionLocked(run.ID) {
		t.Fatal("execution not found")
	}
	s.runMu.Unlock()
	s.executeRun(ctx, exec, runJob{run: run})
	if calls := fake.snapshot(); len(calls) != 0 {
		t.Fatalf("runner called after cancellation: %+v", calls)
	}
	got, ok := s.store.GetRun(run.ID)
	if !ok || got.Status != "cancelled" {
		t.Fatalf("status: %+v", got)
	}
}
