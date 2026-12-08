package web

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/ai-npee/compare-figure/go/render"
	"github.com/ai-npee/compare-figure/go/runner"
)

// RunnerFunc is the drawing entry point. The default is runner.Run; tests
// inject a fake so the complete lifecycle is exercised without a paid model.
type RunnerFunc func(context.Context, runner.Options) (runner.Object, error)

var (
	// ErrRunActive means the single active-run slot is already occupied.
	ErrRunActive = errors.New("another drawing run is active")
	// ErrShuttingDown means the helper no longer accepts new executions.
	ErrShuttingDown = errors.New("helper is shutting down")
)

const (
	precheckTimeout  = 60 * time.Second
	maxWarnings      = 20
	maxWarningRunes  = 400
	maxDetailRunes   = 600
	maxDrawingModeLn = 64
)

// execution is the single in-flight run slot. The HTTP disconnect never
// cancels it; only explicit cancel or shutdown does. id and launched are
// guarded by Server.runMu; wanted/cancel are additionally guarded by mu.
type execution struct {
	id       string
	cancel   context.CancelFunc
	mu       sync.Mutex
	wanted   bool
	launched bool
}

func (e *execution) cancelRequested() bool {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.wanted
}

// runJob carries exactly the inputs already persisted for a run. A resume with
// an existing run.json passes resume=true and no replacement inputs.
type runJob struct {
	run         Run
	resume      bool
	original    string
	contextText string
}

func (s *Server) effectiveMode(requested string) (string, error) {
	mode := strings.TrimSpace(requested)
	if len(mode) > maxDrawingModeLn {
		return "", errors.New("invalid drawing mode")
	}
	if mode == "" {
		// A missing configuration file is valid: the runner then applies its
		// built-in defaults. A present but unreadable/invalid file is not.
		if _, statErr := os.Stat(s.configPath); statErr == nil {
			config, err := runner.LoadConfig(s.configPath)
			if err != nil {
				return "", errors.New("local configuration is invalid")
			}
			mode = runner.Str(runner.Obj(config, "drawing"), "mode", "")
		} else if !errors.Is(statErr, os.ErrNotExist) {
			return "", errors.New("local configuration is unavailable")
		}
	}
	normalized, err := render.NormalizeMode(mode)
	if err != nil {
		return "", errors.New("drawing mode must be luadraw, mixed, latex, or asymptote")
	}
	return normalized, nil
}

func (s *Server) beginExecution() (context.Context, *execution, error) {
	s.runMu.Lock()
	defer s.runMu.Unlock()
	if s.closing {
		return nil, nil, ErrShuttingDown
	}
	if s.active != nil {
		return nil, nil, ErrRunActive
	}
	ctx, cancel := context.WithCancel(s.baseCtx)
	e := &execution{cancel: cancel}
	s.active = e
	s.wg.Add(1)
	return ctx, e, nil
}

// launchExecutionLocked marks the runner goroutine as allowed to start. It
// returns false when a cancel was recorded first, so create/resume can finish
// the run as cancelled without ever calling the runner. Caller holds runMu.
func (s *Server) launchExecutionLocked(e *execution) bool {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.wanted || e.launched {
		return false
	}
	e.launched = true
	return true
}

func (s *Server) endExecution(e *execution) {
	s.runMu.Lock()
	e.mu.Lock()
	e.wanted = true
	e.cancel()
	e.mu.Unlock()
	if s.active == e {
		s.active = nil
	}
	s.runMu.Unlock()
	s.wg.Done()
}

// requestCancelExecutionLocked cancels the execution bound to id while the
// caller holds runMu, serializing the decision with launchExecutionLocked.
// A false result means no goroutine owns that run any more.
func (s *Server) requestCancelExecutionLocked(id string) bool {
	e := s.active
	if e == nil || e.id != id {
		return false
	}
	e.mu.Lock()
	if !e.wanted {
		e.wanted = true
		e.cancel()
	}
	e.mu.Unlock()
	return true
}

// Shutdown cancels every active run, waits for its goroutine and only then
// closes the private stores. Close is the unbounded form used by tests.
func (s *Server) Shutdown(ctx context.Context) error {
	s.closeOnce.Do(func() {
		s.runMu.Lock()
		s.closing = true
		if s.active != nil {
			s.active.mu.Lock()
			s.active.wanted = true
			s.active.cancel()
			s.active.mu.Unlock()
		}
		s.runMu.Unlock()
		s.rootCancel()
		go func() {
			s.wg.Wait()
			s.closeErr = errors.Join(s.config.Close(), s.store.Close(), s.ui.Close())
			close(s.closeDone)
		}()
	})
	select {
	case <-s.closeDone:
		return s.closeErr
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (s *Server) executeRun(ctx context.Context, exec *execution, job runJob) {
	defer s.endExecution(exec)
	// The goroutine may be scheduled after a cancel has already been recorded.
	// Do not call the runner in that window; finish the run as cancelled.
	if exec.cancelRequested() || ctx.Err() != nil {
		s.finishFailure(ctx, exec, job.run, context.Canceled, "")
		return
	}
	workspace, err := s.store.WorkspacePath(job.run.ID)
	if err != nil {
		s.finishFailure(ctx, exec, job.run, errors.New("run workspace unavailable"), "")
		return
	}
	opts := runner.Options{Out: workspace, Config: s.configPath, ResourceRoot: s.resourceRoot, DrawingMode: job.run.DrawingMode}
	if job.resume {
		opts.Resume = true
	} else {
		opts.Original = job.original
		opts.Context = job.contextText
	}
	result, err := s.runner(ctx, opts)
	if err != nil {
		s.finishFailure(ctx, exec, job.run, err, workspace)
		return
	}
	s.finishResult(ctx, exec, job.run, result)
}

func (s *Server) finishFailure(ctx context.Context, exec *execution, run Run, err error, workspace string) {
	if ctx.Err() != nil || exec.cancelRequested() {
		_, _ = s.store.FinishRun(run.ID, "cancelled", nil, nil)
		return
	}
	_, _ = s.store.FinishRun(run.ID, "failed", nil, &RunError{Code: "run_failed", Message: "runner execution failed", Detail: s.scrub(err.Error(), workspace)})
}

func (s *Server) finishResult(ctx context.Context, exec *execution, run Run, result runner.Object) {
	workspace, _ := s.store.WorkspacePath(run.ID)
	summary := summarizeResult(result, func(text string) string { return s.scrub(text, workspace) })
	ok, submitted := truth(result["ok"]), truth(result["submitted"])
	status := "failed"
	switch {
	case ok && submitted:
		status = "accepted"
		s.registerDeliverables(run.ID)
		var rasters []EmbeddedImage
		var notes []string
		summary.ContainsRaster, rasters, notes = s.registerEmbeddedAssets(run.ID, result)
		summary.EmbeddedImages = rasters
		summary.Warnings = appendWarnings(summary.Warnings, notes, func(text string) string { return s.scrub(text, workspace) })
	case ctx.Err() != nil || exec.cancelRequested():
		status = "cancelled"
	case !submitted:
		status = "resumable"
	}
	var stored *RunResult
	if status != "cancelled" {
		stored = &summary
	}
	var runErr *RunError
	if status == "failed" {
		runErr = &RunError{Code: "run_failed", Message: "runner did not deliver an accepted drawing"}
	}
	_, _ = s.store.FinishRun(run.ID, status, stored, runErr)
}

// registerDeliverables exposes only real, regular deliverable files. Missing
// files are skipped; registering the same path twice keeps one opaque ID.
func (s *Server) registerDeliverables(id string) {
	for _, name := range []string{"submitted.pdf", "submitted.tex", "submitted.body.tex", "submitted.lua", "submitted.asy", "预览/submitted.png", "submitted.png"} {
		_, _ = s.store.RegisterArtifact(id, name)
	}
}

// registerEmbeddedAssets publishes ONLY the local crops that the accepted
// result itself lists under embedded_images. It never walks media/, never
// looks at the reference image and never publishes anything the drawing stage
// did not report as actually embedded in the final figure.
//
// Every candidate must pass the store's fixed media/embedded/crop-*.png path
// rule; when the result reports a sha256 the bytes must still match. Rejected
// candidates never expose their path in the summary or in a warning.
func (s *Server) registerEmbeddedAssets(id string, result runner.Object) (bool, []EmbeddedImage, []string) {
	containsRaster := truth(result["contains_raster"])
	images := []EmbeddedImage{}
	notes := []string{}
	listed, ok := result["embedded_images"].([]any)
	if !ok {
		return containsRaster, images, notes
	}
	rejected := 0
	seen := map[string]bool{}
	for i, raw := range listed {
		if i >= embeddedAssetMaxCount {
			break
		}
		item, ok := raw.(map[string]any)
		if !ok {
			rejected++
			continue
		}
		rel := stringValue(item["path"])
		if rel == "" || seen[rel] {
			rejected++
			continue
		}
		seen[rel] = true
		if !EmbeddedAssetPath(rel) {
			rejected++
			continue
		}
		artifact, err := s.store.RegisterEmbeddedArtifact(id, rel, stringValue(item["sha256"]))
		if err != nil {
			rejected++
			continue
		}
		image := EmbeddedImage{Name: artifact.Name, ArtifactID: artifact.ID}
		if format := stringValue(item["format"]); format != "" && format != "png" && format != "jpeg" && format != "jpg" {
			image.Format = ""
		} else {
			image.Format = format
		}
		if value, ok := numberValue(item["bytes"]); ok && value > 0 && value <= embeddedAssetMaxBytes {
			image.Bytes = int64(value)
		}
		if value, ok := numberValue(item["width_px"]); ok && value > 0 && value <= 100000 {
			image.WidthPx = int(value)
		}
		if value, ok := numberValue(item["height_px"]); ok && value > 0 && value <= 100000 {
			image.HeightPx = int(value)
		}
		if sha := strings.ToLower(stringValue(item["sha256"])); sha256Pattern.MatchString(sha) {
			image.SHA256 = sha
		}
		images = append(images, image)
	}
	if rejected > 0 {
		notes = append(notes, fmt.Sprintf("This figure reports an embedded raster but %d listed crop asset(s) could not be validated and were not published.", rejected))
	}
	return containsRaster || len(images) > 0, images, notes
}

// appendWarnings adds path-scrubbed, capped notes to an existing summary list.
func appendWarnings(existing, extra []string, scrub func(string) string) []string {
	out := existing
	for _, note := range extra {
		if len(out) >= maxWarnings {
			break
		}
		out = append(out, scrub(truncateRunes(note, maxWarningRunes)))
	}
	return out
}

func (s *Server) cancelRun(w http.ResponseWriter, r *http.Request) {
	if s.isClosing() {
		s.fail(w, 503, "shutting_down", "helper is shutting down")
		return
	}
	id := r.PathValue("id")
	// Hold runMu across the metadata transition and the execution decision so
	// a run cannot be finalized as cancelled while create/resume is still
	// about to launch the paid runner. Re-check closing under the lock because
	// shutdown may have started after the cheap check above.
	s.runMu.Lock()
	if s.closing {
		s.runMu.Unlock()
		s.fail(w, 503, "shutting_down", "helper is shutting down")
		return
	}
	run, ok := s.store.GetRun(id)
	if !ok {
		s.runMu.Unlock()
		s.fail(w, 404, "not_found", "run not found")
		return
	}
	if run.Execution != "runner" {
		s.runMu.Unlock()
		s.fail(w, 409, "not_executing", "run has no drawing execution")
		return
	}
	updated, requested, err := s.store.RequestCancel(id)
	if err != nil {
		s.runMu.Unlock()
		s.fail(w, 500, "cancel_failed", "cannot record cancellation")
		return
	}
	if !requested {
		s.runMu.Unlock()
		s.fail(w, 409, "not_running", "run is not running")
		return
	}
	live := s.requestCancelExecutionLocked(id)
	if !live {
		// Metadata says running but no goroutine owns it (for example after an
		// unexpected helper restart). Finalize instead of leaving it stuck.
		updated, _ = s.store.FinishRun(id, "cancelled", nil, nil)
	}
	s.runMu.Unlock()
	s.reply(w, 202, updated)
}

func (s *Server) resumeRun(w http.ResponseWriter, r *http.Request) {
	if s.isClosing() {
		s.fail(w, 503, "shutting_down", "helper is shutting down")
		return
	}
	var none struct{}
	if r.ContentLength != 0 && !s.decode(w, r, &none) {
		return
	}
	id := r.PathValue("id")
	run, ok := s.store.GetRun(id)
	if !ok {
		s.fail(w, 404, "not_found", "run not found")
		return
	}
	if run.Execution != "runner" {
		s.fail(w, 409, "not_executing", "run has no drawing execution")
		return
	}
	switch run.Status {
	case "failed", "cancelled", "resumable":
	default:
		s.fail(w, 409, "not_resumable", "run is not resumable")
		return
	}
	ctx, exec, err := s.beginExecution()
	if errors.Is(err, ErrRunActive) {
		s.fail(w, 409, "run_busy", "another drawing run is active")
		return
	}
	if err != nil {
		s.fail(w, 503, "shutting_down", "helper is shutting down")
		return
	}
	started := false
	defer func() {
		if !started {
			s.endExecution(exec)
		}
	}()
	workspace, err := s.store.WorkspacePath(id)
	if err != nil {
		s.fail(w, 500, "resume_failed", "run workspace unavailable")
		return
	}
	resume := fileExists(filepath.Join(workspace, "run.json"))
	original, contextText := "", ""
	if !resume {
		_, assetPath, err := s.store.Asset(run.AssetID)
		if err != nil {
			s.fail(w, 409, "asset_unavailable", "run input asset is no longer available")
			return
		}
		original, contextText = assetPath, run.Context
	}
	s.runMu.Lock()
	if s.closing {
		s.runMu.Unlock()
		s.fail(w, 503, "shutting_down", "helper is shutting down")
		return
	}
	s.active.id = id
	queued, err := s.store.SetResumeQueued(id)
	launch := err == nil && s.launchExecutionLocked(exec)
	s.runMu.Unlock()
	if err != nil {
		s.fail(w, 500, "resume_failed", "cannot reset run for resume")
		return
	}
	if !launch {
		_, _ = s.store.FinishRun(id, "cancelled", nil, nil)
		s.fail(w, 409, "run_cancelled", "run was cancelled before it restarted")
		return
	}
	started = true
	go s.executeRun(ctx, exec, runJob{run: queued, resume: resume, original: original, contextText: contextText})
	w.Header().Set("Location", "/api/v1/runs/"+id)
	s.reply(w, 202, queued)
}

func summarizeResult(result runner.Object, scrub func(string) string) RunResult {
	summary := RunResult{OK: truth(result["ok"]), Submitted: truth(result["submitted"]), Warnings: []string{}}
	if value, ok := numberValue(result["best_overlap"]); ok {
		summary.BestOverlap = &value
	}
	if value, ok := numberValue(result["scale_dev"]); ok {
		summary.ScaleDev = &value
	}
	if value, ok := boolValue(result["uncertain"]); ok {
		summary.Uncertain = &value
	}
	if value, ok := boolValue(result["accepted_as_is"]); ok {
		summary.AcceptedAsIs = &value
	}
	if value, ok := intValue(result["submit_attempts"]); ok {
		summary.SubmitAttempts = &value
	}
	summary.SourceLanguage = stringValue(result["source_language"])
	summary.Engine = stringValue(result["engine"])
	summary.Backend = stringValue(result["backend"])
	for i, warning := range warningList(result["warnings"]) {
		if i >= maxWarnings {
			break
		}
		summary.Warnings = append(summary.Warnings, scrub(truncateRunes(warning, maxWarningRunes)))
	}
	return summary
}

func truth(value any) bool {
	b, _ := value.(bool)
	return b
}

func numberValue(value any) (float64, bool) {
	switch n := value.(type) {
	case float64:
		return n, true
	case float32:
		return float64(n), true
	case int:
		return float64(n), true
	case int64:
		return float64(n), true
	case json.Number:
		v, err := n.Float64()
		return v, err == nil
	}
	return 0, false
}

func boolValue(value any) (bool, bool) {
	b, ok := value.(bool)
	return b, ok
}

func intValue(value any) (int, bool) {
	number, ok := numberValue(value)
	if !ok {
		return 0, false
	}
	return int(number), true
}

func stringValue(value any) string {
	text, _ := value.(string)
	return text
}

func warningList(value any) []string {
	switch list := value.(type) {
	case []string:
		return list
	case []any:
		out := make([]string, 0, len(list))
		for _, item := range list {
			if text, ok := item.(string); ok {
				out = append(out, text)
			}
		}
		return out
	}
	return nil
}

var (
	bearerPattern  = regexp.MustCompile(`(?i)\b(bearer\s+)[^\s"']+`)
	secretPattern  = regexp.MustCompile(`(?i)\b((?:api[_-]?key|token|secret|password)\s*[:=]\s*)[^\s"',}]+`)
	skPattern      = regexp.MustCompile(`\bsk-[A-Za-z0-9_-]{8,}`)
	urlUserPattern = regexp.MustCompile(`(?i)(https?://)[^/\s@]+@`)
	urlKeyPattern  = regexp.MustCompile(`(?i)([?&](?:api[_-]?key|token|secret|key)=)[^&\s"']+`)
)

// scrub removes local paths and credential-shaped fragments before a runner
// error or warning can reach HTTP clients or helper events.
func (s *Server) scrub(text string, extra ...string) string {
	for _, prefix := range extra {
		if prefix != "" {
			text = strings.ReplaceAll(text, prefix, "<path>")
		}
	}
	if s.store != nil && s.store.dir != "" {
		text = strings.ReplaceAll(text, s.store.dir, "<state>")
	}
	if s.configPath != "" {
		text = strings.ReplaceAll(text, s.configPath, "<config>")
	}
	if s.resourceRoot != "" {
		text = strings.ReplaceAll(text, s.resourceRoot, "<resources>")
	}
	if home, err := os.UserHomeDir(); err == nil && home != "" && home != "/" {
		text = strings.ReplaceAll(text, home, "<home>")
	}
	text = urlUserPattern.ReplaceAllString(text, "${1}[redacted]@")
	text = urlKeyPattern.ReplaceAllString(text, "${1}[redacted]")
	text = bearerPattern.ReplaceAllString(text, "${1}[redacted]")
	text = secretPattern.ReplaceAllString(text, "${1}[redacted]")
	text = skPattern.ReplaceAllString(text, "[redacted]")
	return truncateRunes(text, maxDetailRunes)
}

func truncateRunes(text string, limit int) string {
	runes := []rune(text)
	if len(runes) <= limit {
		return text
	}
	return string(runes[:limit]) + "…"
}
