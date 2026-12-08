package web

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"net"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/ai-npee/compare-figure/go/runner"
)

type Options struct {
	StateDir   string
	ConfigPath string
	// Origin is the exact HTTP origin advertised by the loopback listener.
	Origin string
	// ResourceRoot is the fixed runtime resource directory for runner execution.
	ResourceRoot string
	// Environment reuses the existing toolchain probe; nil reports helper facts.
	Environment func(context.Context) (map[string]any, error)
	// Runner executes the drawing pipeline. Nil uses runner.Run; tests inject a
	// fake so lifecycle behaviour is verified without a paid model.
	Runner RunnerFunc
	// Context is the server root context; active runs are derived from it.
	Context context.Context
	// MaxBodyBytes bounds ordinary JSON requests.
	MaxBodyBytes int64
	// MaxUploadBytes bounds one image upload independently of MaxBodyBytes.
	MaxUploadBytes int64
	MaxSSE         int
	// UIRoot optionally serves one fixed, pre-built web console bundle
	// (index.html plus assets/) on the same loopback origin. Empty keeps the
	// helper API-only. The page is public; /api/v1 still requires the token.
	UIRoot string
}

type Server struct {
	store        *Store
	config       *ConfigStore
	configPath   string
	resourceRoot string
	runner       RunnerFunc
	token        string
	origin       string
	host         string
	wildcard     bool
	environment  func(context.Context) (map[string]any, error)
	bodyLimit    int64
	uploadLimit  int64
	streams      chan struct{}
	mux          *http.ServeMux
	ui           *uiFiles

	baseCtx    context.Context
	rootCancel context.CancelFunc
	runMu      sync.Mutex
	active     *execution
	closing    bool
	wg         sync.WaitGroup
	closeOnce  sync.Once
	closeDone  chan struct{}
	closeErr   error
}

// New creates a local-only service. Token() is a startup capability and must
// be delivered to the local client out-of-band, never in an API response.
func New(opts Options) (*Server, error) {
	u, err := url.Parse(opts.Origin)
	parsedIP := net.ParseIP(u.Hostname())
	if err != nil || u.Scheme != "http" || u.User != nil || u.Path != "" || u.RawQuery != "" || u.Fragment != "" || parsedIP == nil || (!parsedIP.IsLoopback() && !parsedIP.IsUnspecified()) {
		return nil, errors.New("origin must be an exact loopback or explicit wildcard HTTP origin")
	}
	if _, _, err = net.SplitHostPort(u.Host); err != nil {
		return nil, errors.New("origin must include listener port")
	}
	token, err := randomID()
	if err != nil {
		return nil, err
	}
	store, err := OpenStore(opts.StateDir)
	if err != nil {
		return nil, err
	}
	config, err := OpenConfig(opts.ConfigPath)
	if err != nil {
		store.Close()
		return nil, err
	}
	ui, err := openUI(opts.UIRoot)
	if err != nil {
		config.Close()
		store.Close()
		return nil, err
	}
	if opts.MaxBodyBytes <= 0 {
		opts.MaxBodyBytes = 1 << 20
	}
	if opts.MaxUploadBytes <= 0 {
		opts.MaxUploadBytes = MaxAssetBytes
	}
	if opts.MaxSSE <= 0 {
		opts.MaxSSE = 8
	}
	if opts.Runner == nil {
		opts.Runner = runner.Run
	}
	if opts.Context == nil {
		opts.Context = context.Background()
	}
	baseCtx, rootCancel := context.WithCancel(opts.Context)
	s := &Server{store: store, config: config, configPath: config.Path(), resourceRoot: opts.ResourceRoot, runner: opts.Runner, token: token, origin: opts.Origin, host: u.Host, wildcard: parsedIP.IsUnspecified(), environment: opts.Environment, bodyLimit: opts.MaxBodyBytes, uploadLimit: opts.MaxUploadBytes, streams: make(chan struct{}, opts.MaxSSE), mux: http.NewServeMux(), ui: ui, baseCtx: baseCtx, rootCancel: rootCancel, closeDone: make(chan struct{})}
	s.mux.HandleFunc("GET /api/v1/health", s.health)
	s.mux.HandleFunc("GET /api/v1/environment", s.env)
	s.mux.HandleFunc("GET /api/v1/config/schema", s.schema)
	s.mux.HandleFunc("GET /api/v1/config", s.readConfig)
	s.mux.HandleFunc("PUT /api/v1/config", s.writeConfig)
	s.mux.HandleFunc("POST /api/v1/assets", s.uploadAsset)
	s.mux.HandleFunc("GET /api/v1/assets/{id}", s.getAsset)
	s.mux.HandleFunc("GET /api/v1/runs", s.listRuns)
	s.mux.HandleFunc("POST /api/v1/runs", s.createRun)
	s.mux.HandleFunc("GET /api/v1/runs/{id}", s.getRun)
	s.mux.HandleFunc("POST /api/v1/runs/{id}/resume", s.resumeRun)
	s.mux.HandleFunc("POST /api/v1/runs/{id}/cancel", s.cancelRun)
	s.mux.HandleFunc("GET /api/v1/sessions/{id}/events", s.events)
	s.mux.HandleFunc("GET /api/v1/sessions/{id}/events/stream", s.stream)
	s.mux.HandleFunc("GET /api/v1/sessions/{id}/artifacts/{artifactID}", s.artifact)
	s.mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		s.fail(w, http.StatusNotFound, "not_found", "route not implemented")
	})
	return s, nil
}

func (s *Server) Token() string { return s.token }
func (s *Server) Store() *Store { return s.store }

// Close cancels active runs, waits for their goroutines, then closes stores.
func (s *Server) Close() error { return s.Shutdown(context.Background()) }

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Referrer-Policy", "no-referrer")
	if !s.wildcard && r.Host != s.host {
		s.fail(w, 403, "forbidden_host", "host is not the local listener")
		return
	}
	if !s.wildcard {
		if values := r.Header.Values("Origin"); len(values) > 1 || (len(values) == 1 && values[0] != s.origin) {
			s.fail(w, 403, "forbidden_origin", "origin is not the local listener")
			return
		}
		// Reject browser cross-site fetches when the helper is in default loopback mode.
		if site := r.Header.Get("Sec-Fetch-Site"); site != "" && site != "same-origin" && site != "none" {
			s.fail(w, 403, "forbidden_origin", "cross-site requests are disabled")
			return
		}
	}
	if !isAPIPath(r.URL.Path) {
		// The console document and its assets are public on this loopback
		// origin; only /api/v1 carries the startup token.
		s.serveUI(w, r)
		return
	}
	auth := r.Header.Get("Authorization")
	if subtle.ConstantTimeCompare([]byte(auth), []byte("Bearer "+s.token)) != 1 {
		s.fail(w, 401, "unauthorized", "local access token required")
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, s.requestLimit(r))
	s.mux.ServeHTTP(w, r)
}

// isAPIPath keeps the token boundary explicit: every /api/v1 route, including
// unknown ones, requires the Bearer token and never falls through to static
// files.
func isAPIPath(requestPath string) bool {
	return requestPath == "/api/v1" || strings.HasPrefix(requestPath, "/api/v1/")
}

// requestLimit keeps the ordinary JSON limit while allowing one image upload to
// use its own independent limit.
func (s *Server) requestLimit(r *http.Request) int64 {
	if r.Method == http.MethodPost && r.URL.Path == "/api/v1/assets" {
		return s.uploadLimit
	}
	return s.bodyLimit
}

func (s *Server) reply(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]any{"version": Version, "ok": true, "data": payload})
}
func (s *Server) fail(w http.ResponseWriter, status int, code, message string) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]any{"version": Version, "ok": false, "error": map[string]string{"code": code, "message": message}})
}
func (s *Server) decode(w http.ResponseWriter, r *http.Request, target any) bool {
	media, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || media != "application/json" {
		s.fail(w, 415, "content_type", "application/json required")
		return false
	}
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	err = decoder.Decode(target)
	if err == nil {
		var extra any
		if decoder.Decode(&extra) != io.EOF {
			err = errors.New("extra input")
		}
	}
	if err != nil {
		var tooLarge *http.MaxBytesError
		if errors.As(err, &tooLarge) {
			s.fail(w, 413, "body_limit", "request body exceeds limit")
		} else {
			s.fail(w, 400, "invalid_json", "invalid JSON request")
		}
		return false
	}
	return true
}
func (s *Server) health(w http.ResponseWriter, r *http.Request) {
	s.reply(w, 200, map[string]any{
		"status":                     "ok",
		"mode":                       "local",
		"runner_execution":           s.runner != nil,
		"runner":                     "real",
		"event_stream":               "helper-status-summary",
		"production_transcript_view": false,
		"asset_upload_bytes":         s.uploadLimit,
	})
}
func (s *Server) env(w http.ResponseWriter, r *http.Request) {
	if s.environment == nil {
		s.reply(w, 200, map[string]any{"mode": "local", "runner_execution": s.runner != nil, "runner": "real"})
		return
	}
	result, err := s.environment(r.Context())
	if err != nil {
		s.fail(w, 500, "environment_failed", "environment probe failed")
		return
	}
	s.reply(w, 200, s.environmentView(sanitize(result)))
}

// environmentView keeps availability/version facts and drops absolute tool or
// resource paths. The probe output contains local paths (render.Probe tools,
// luadraw roots, fallback logs); the helper must not echo them to the browser.
func (s *Server) environmentView(value any) any {
	switch v := value.(type) {
	case map[string]any:
		out := map[string]any{}
		for key, item := range v {
			switch key {
			case "path", "luadraw_root", "luadraw_files":
				continue
			case "packages":
				// kpsewhich returns absolute package locations. Expose presence
				// only; the local installation path is not client information.
				packages := map[string]bool{}
				if items, ok := item.(map[string]any); ok {
					for name, value := range items {
						if text, ok := value.(string); ok {
							packages[name] = text != ""
						}
					}
				}
				out[key] = packages
			default:
				out[key] = s.environmentView(item)
			}
		}
		return out
	case []any:
		out := make([]any, len(v))
		for i, item := range v {
			out[i] = s.environmentView(item)
		}
		return out
	case string:
		text := s.scrub(v)
		if filepath.IsAbs(text) {
			return "<path>"
		}
		return text
	default:
		return v
	}
}
func (s *Server) schema(w http.ResponseWriter, r *http.Request) {
	s.reply(w, 200, map[string]any{"type": "object", "required": []string{"config", "revision"}, "properties": map[string]any{"config": map[string]any{"type": "object", "description": "Local runner JSON/YAML configuration; sensitive fields are write-only and returned as [redacted]."}, "revision": map[string]string{"type": "string", "description": "Revision returned by GET config; empty only for a missing file."}}, "additionalProperties": false, "config_path_selectable": false, "secret_placeholder": redacted})
}
func (s *Server) readConfig(w http.ResponseWriter, r *http.Request) {
	view, err := s.config.Read()
	if err != nil {
		s.fail(w, 500, "config_read_failed", "cannot read local configuration")
		return
	}
	s.reply(w, 200, view)
}
func (s *Server) writeConfig(w http.ResponseWriter, r *http.Request) {
	var request struct {
		Config   map[string]any `json:"config"`
		Revision string         `json:"revision"`
	}
	if !s.decode(w, r, &request) {
		return
	}
	view, err := s.config.Write(request.Config, request.Revision)
	if errors.Is(err, ErrRevision) {
		s.fail(w, 409, "revision_conflict", "configuration changed; reload before saving")
		return
	}
	if err != nil {
		s.fail(w, 400, "config_write_failed", "cannot save local configuration")
		return
	}
	s.reply(w, 200, view)
}
func (s *Server) listRuns(w http.ResponseWriter, r *http.Request) {
	s.reply(w, 200, map[string]any{"runs": s.store.ListRuns()})
}
func (s *Server) createRun(w http.ResponseWriter, r *http.Request) {
	if s.isClosing() {
		s.fail(w, 503, "shutting_down", "helper is shutting down")
		return
	}
	var request struct {
		Label       string `json:"label"`
		AssetID     string `json:"asset_id"`
		Context     string `json:"context"`
		DrawingMode string `json:"drawing_mode"`
	}
	if !s.decode(w, r, &request) {
		return
	}
	if request.AssetID == "" {
		// Legacy register-only behaviour stays explicit and truthful.
		if request.Context != "" || request.DrawingMode != "" {
			s.fail(w, 400, "asset_required", "asset_id is required to execute a drawing run")
			return
		}
		run, err := s.store.CreateRun(request.Label)
		if err != nil {
			s.fail(w, 400, "run_create_failed", "cannot register run")
			return
		}
		w.Header().Set("Location", "/api/v1/runs/"+run.ID)
		s.reply(w, 201, run)
		return
	}
	if len(request.Context) > maxRunContextBytes || strings.ContainsRune(request.Context, '\x00') {
		s.fail(w, 400, "invalid_context", "context is too large or contains a NUL byte")
		return
	}
	asset, assetPath, err := s.store.Asset(request.AssetID)
	if errors.Is(err, os.ErrNotExist) {
		s.fail(w, 404, "asset_not_found", "uploaded asset not found")
		return
	}
	if err != nil {
		s.fail(w, 500, "asset_unavailable", "cannot read uploaded asset")
		return
	}
	mode, err := s.effectiveMode(request.DrawingMode)
	if err != nil {
		s.fail(w, 400, "invalid_drawing_mode", err.Error())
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
	completed := false
	defer func() {
		if !completed {
			s.endExecution(exec)
		}
	}()
	// Preflight runs the real runner with Check:true (no API call, no session
	// files) before any background execution starts.
	token, err := randomID()
	if err != nil {
		s.fail(w, 500, "run_create_failed", "cannot create run")
		return
	}
	checkCtx, checkCancel := context.WithTimeout(ctx, precheckTimeout)
	checkOut := filepath.Join(s.store.Dir(), "runs", ".precheck-"+token)
	_, err = s.runner(checkCtx, runner.Options{Original: assetPath, Context: request.Context, DrawingMode: mode, Config: s.configPath, ResourceRoot: s.resourceRoot, Out: checkOut, Check: true})
	checkCancel()
	if err != nil {
		if ctx.Err() != nil {
			s.fail(w, 503, "shutting_down", "helper is shutting down")
			return
		}
		s.fail(w, 422, "precheck_failed", s.scrub(err.Error(), checkOut))
		return
	}
	// Hold runMu from run creation through the launch decision. Cancel takes
	// the same lock, so it can never finalize the queued run and then let this
	// request start the paid runner anyway.
	s.runMu.Lock()
	if s.closing {
		s.runMu.Unlock()
		s.fail(w, 503, "shutting_down", "helper is shutting down")
		return
	}
	run, err := s.store.CreateRunSpec(RunSpec{Label: request.Label, Execution: "runner", DrawingMode: mode, AssetID: asset.ID, Context: request.Context})
	if err != nil {
		s.runMu.Unlock()
		s.fail(w, 500, "run_create_failed", "cannot create run")
		return
	}
	s.active.id = run.ID
	started, err := s.store.StartRun(run.ID)
	launch := err == nil && s.launchExecutionLocked(exec)
	s.runMu.Unlock()
	if err != nil {
		if current, ok := s.store.GetRun(run.ID); ok && current.Status == "cancelled" {
			s.fail(w, 409, "run_cancelled", "run was cancelled before it started")
			return
		}
		_, _ = s.store.FinishRun(run.ID, "failed", nil, &RunError{Code: "run_start_failed", Message: "cannot start runner"})
		s.fail(w, 500, "run_create_failed", "cannot start run")
		return
	}
	if !launch {
		_, _ = s.store.FinishRun(run.ID, "cancelled", nil, nil)
		s.fail(w, 409, "run_cancelled", "run was cancelled before it started")
		return
	}
	completed = true
	go s.executeRun(ctx, exec, runJob{run: started, original: assetPath, contextText: request.Context})
	w.Header().Set("Location", "/api/v1/runs/"+run.ID)
	s.reply(w, 201, started)
}
func (s *Server) isClosing() bool {
	s.runMu.Lock()
	defer s.runMu.Unlock()
	return s.closing
}
func (s *Server) getRun(w http.ResponseWriter, r *http.Request) {
	run, ok := s.store.GetRun(r.PathValue("id"))
	if !ok {
		s.fail(w, 404, "not_found", "run not found")
		return
	}
	s.reply(w, 200, map[string]any{"run": run, "artifacts": s.store.Artifacts(run.ID)})
}
func cursor(r *http.Request) (uint64, error) {
	raw := r.URL.Query().Get("after")
	if raw == "" {
		raw = r.Header.Get("Last-Event-ID")
	}
	if raw == "" {
		return 0, nil
	}
	return strconv.ParseUint(raw, 10, 64)
}
func (s *Server) events(w http.ResponseWriter, r *http.Request) {
	after, err := cursor(r)
	if err != nil {
		s.fail(w, 400, "invalid_cursor", "invalid event cursor")
		return
	}
	limit := 200
	if raw := r.URL.Query().Get("limit"); raw != "" {
		limit, err = strconv.Atoi(raw)
		if err != nil || limit < 1 || limit > 1000 {
			s.fail(w, 400, "invalid_limit", "event limit must be 1..1000")
			return
		}
	}
	events, err := s.store.Events(r.PathValue("id"), after, limit)
	if errors.Is(err, os.ErrNotExist) {
		s.fail(w, 404, "not_found", "session not found")
		return
	}
	if err != nil {
		s.fail(w, 400, "events_failed", "cannot read event cursor")
		return
	}
	next := after
	if len(events) > 0 {
		next = events[len(events)-1].Seq
	}
	s.reply(w, 200, map[string]any{"events": events, "next_after": next})
}
func (s *Server) stream(w http.ResponseWriter, r *http.Request) {
	after, err := cursor(r)
	if err != nil {
		s.fail(w, 400, "invalid_cursor", "invalid event cursor")
		return
	}
	select {
	case s.streams <- struct{}{}:
		defer func() { <-s.streams }()
	default:
		s.fail(w, 429, "stream_limit", "too many event streams")
		return
	}
	id := r.PathValue("id")
	wake, unsubscribe, err := s.store.subscribe(id)
	if err != nil {
		s.fail(w, 404, "not_found", "session not found")
		return
	}
	defer unsubscribe()
	batch, err := s.store.Events(id, after, 200)
	if err != nil {
		s.fail(w, 400, "events_failed", "cannot read event cursor")
		return
	}
	controller := http.NewResponseController(w)
	if _, ok := w.(http.Flusher); !ok {
		s.fail(w, 500, "stream_unavailable", "streaming unavailable")
		return
	}
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("X-Accel-Buffering", "no")
	heartbeat := time.NewTicker(15 * time.Second)
	defer heartbeat.Stop()
	for {
		_ = controller.SetWriteDeadline(time.Now().Add(30 * time.Second))
		for _, event := range batch {
			data, _ := json.Marshal(event)
			if _, err = fmt.Fprintf(w, "id: %d\nevent: %s\ndata: %s\n\n", event.Seq, event.Type, data); err != nil {
				return
			}
			after = event.Seq
		}
		if len(batch) == 0 {
			if _, err = io.WriteString(w, ": keepalive\n\n"); err != nil {
				return
			}
		}
		if err = controller.Flush(); err != nil {
			return
		}
		if len(batch) == 200 {
			batch, err = s.store.Events(id, after, 200)
			if err != nil {
				return
			}
			continue
		}
		select {
		case <-r.Context().Done():
			return
		case <-wake:
		case <-heartbeat.C:
		}
		batch, err = s.store.Events(id, after, 200)
		if err != nil {
			return
		}
	}
}
func (s *Server) artifact(w http.ResponseWriter, r *http.Request) {
	f, a, err := s.store.OpenArtifact(r.PathValue("id"), r.PathValue("artifactID"))
	if err != nil {
		s.fail(w, 404, "not_found", "artifact not found")
		return
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil {
		s.fail(w, 404, "not_found", "artifact not found")
		return
	}
	types := map[string]string{".png": "image/png", ".jpg": "image/jpeg", ".jpeg": "image/jpeg", ".webp": "image/webp", ".gif": "image/gif", ".pdf": "application/pdf", ".tex": "text/plain; charset=utf-8", ".lua": "text/plain; charset=utf-8", ".asy": "text/plain; charset=utf-8"}
	w.Header().Set("Content-Type", types[strings.ToLower(path.Ext(a.Name))])
	w.Header().Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": a.Name}))
	w.Header().Set("Content-Security-Policy", "sandbox; default-src 'none'")
	http.ServeContent(w, r, a.Name, st.ModTime(), f)
}
