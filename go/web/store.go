package web

import (
	"bufio"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"
)

const maxEventBytes = 256 << 10

// Run is helper metadata, separate from runner's run.json. Fields are limited
// to state and sanitized summaries: no workspace path, transcript or credential
// is ever serialized on the HTTP wire.
type Run struct {
	ID              string              `json:"id"`
	SessionID       string              `json:"session_id"`
	Label           string              `json:"label,omitempty"`
	Status          string              `json:"status"`
	Execution       string              `json:"execution"`
	DrawingMode     string              `json:"drawing_mode,omitempty"`
	AssetID         string              `json:"asset_id,omitempty"`
	ContextBytes    int                 `json:"context_bytes,omitempty"`
	CancelRequested bool                `json:"cancel_requested,omitempty"`
	Result          *RunResult          `json:"result,omitempty"`
	Error           *RunError           `json:"error,omitempty"`
	CreatedAt       time.Time           `json:"created_at"`
	UpdatedAt       time.Time           `json:"updated_at"`
	Artifacts       map[string]Artifact `json:"-"`
	// Context is the exact retry input for a run that failed before run.json
	// existed. It is persisted privately in job.json and never sent to HTTP.
	Context string `json:"-"`
}

// RunResult is a sanitized summary of runner deliverables. Absolute paths and
// canonical transcript payloads are deliberately excluded.
type RunResult struct {
	OK             bool     `json:"ok"`
	Submitted      bool     `json:"submitted"`
	BestOverlap    *float64 `json:"best_overlap,omitempty"`
	ScaleDev       *float64 `json:"scale_dev,omitempty"`
	Uncertain      *bool    `json:"uncertain,omitempty"`
	AcceptedAsIs   *bool    `json:"accepted_as_is,omitempty"`
	SubmitAttempts *int     `json:"submit_attempts,omitempty"`
	Warnings       []string `json:"warnings"`
	SourceLanguage string   `json:"source_language,omitempty"`
	Engine         string   `json:"engine,omitempty"`
	Backend        string   `json:"backend,omitempty"`
	// ContainsRaster states that the delivered figure is NOT a pure vector
	// redraw because it embeds a local crop of the reference image.
	ContainsRaster bool `json:"contains_raster"`
	// EmbeddedImages summarizes only the crops the accepted result itself
	// listed and the helper could validate. Paths are never serialized; the
	// opaque artifact ID is the sole handle to the downloadable bytes.
	EmbeddedImages []EmbeddedImage `json:"embedded_images,omitempty"`
}

// EmbeddedImage is the path-free public summary of one validated reference
// crop. It intentionally carries no workspace path: only the basename, the
// reported hash/size and the opaque artifact ID are exposed.
type EmbeddedImage struct {
	Name       string `json:"name"`
	Format     string `json:"format,omitempty"`
	Bytes      int64  `json:"bytes,omitempty"`
	WidthPx    int    `json:"width_px,omitempty"`
	HeightPx   int    `json:"height_px,omitempty"`
	SHA256     string `json:"sha256,omitempty"`
	ArtifactID string `json:"artifact_id"`
}

// RunError carries a stable category and a path/credential-scrubbed detail.
type RunError struct {
	Code    string `json:"code"`
	Message string `json:"message"`
	Detail  string `json:"detail,omitempty"`
}

// Asset is one uploaded reference image. The opaque ID is the only handle HTTP
// clients ever receive; no filesystem path is accepted or returned.
type Asset struct {
	ID        string    `json:"id"`
	MIME      string    `json:"mime"`
	Width     int       `json:"width"`
	Height    int       `json:"height"`
	Bytes     int64     `json:"bytes"`
	SHA256    string    `json:"sha256"`
	CreatedAt time.Time `json:"created_at"`
	File      string    `json:"-"`
}

type diskAsset struct {
	Asset
	File string `json:"file"`
}

type Artifact struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Path string `json:"-"`
}

type diskRun struct {
	Run       Run                     `json:"run"`
	Context   string                  `json:"context,omitempty"`
	Artifacts map[string]diskArtifact `json:"artifacts,omitempty"`
}
type diskArtifact struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Path string `json:"path"`
}

type Event struct {
	Version   string          `json:"version"`
	SessionID string          `json:"session_id"`
	Seq       uint64          `json:"seq"`
	Type      string          `json:"type"`
	Payload   json.RawMessage `json:"payload"`
}

type runState struct {
	run       Run
	seq       uint64
	committed int64
	wake      map[chan struct{}]struct{}
}

// Store owns only helper metadata/events, uploaded assets and a private
// workspace per run. os.Root enforces filesystem containment at open time
// (including symlinks).
type Store struct {
	mu        sync.Mutex
	root      *os.Root
	dir       string
	runs      map[string]*runState
	lock      []byte
	closeOnce sync.Once
	closeErr  error
}

func OpenStore(dir string) (*Store, error) {
	absolute, err := filepath.Abs(dir)
	if err != nil {
		return nil, err
	}
	root, err := privateRoot(absolute)
	if err != nil {
		return nil, err
	}
	s := &Store{root: root, dir: absolute, runs: map[string]*runState{}}
	// Exclusive ownership prevents two helper processes from independently
	// assigning sequences or overwriting indexes in the same state directory.
	// A crash leaves the marker visible; remove it only after verifying no
	// helper owns this state directory. Never silently steal an unknown lock.
	nonce, err := randomID()
	if err != nil {
		root.Close()
		return nil, err
	}
	s.lock = []byte(fmt.Sprintf("pid=%d nonce=%s\n", os.Getpid(), nonce))
	lock, err := root.OpenFile(".helper.lock", os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		root.Close()
		return nil, fmt.Errorf("helper state already owned or unavailable: %w", err)
	}
	if _, err = lock.Write(s.lock); err == nil {
		err = lock.Sync()
	}
	lock.Close()
	if err != nil {
		root.Close()
		return nil, err
	}
	ready := false
	defer func() {
		if !ready {
			s.Close()
		}
	}()
	for _, name := range []string{"runs", "assets"} {
		if err = root.MkdirAll(name, 0700); err != nil {
			return nil, err
		}
	}
	f, err := root.Open("runs")
	if err != nil {
		return nil, err
	}
	entries, err := f.ReadDir(-1)
	f.Close()
	if err != nil {
		return nil, err
	}
	for _, entry := range entries {
		if !entry.IsDir() || !validID(entry.Name()) {
			continue
		}
		id := entry.Name()
		b, e := readLimited(root, path.Join("runs", id, "job.json"), 1<<20)
		if e != nil {
			return nil, fmt.Errorf("read helper run %s: %w", id, e)
		}
		var saved diskRun
		if e = json.Unmarshal(b, &saved); e != nil || saved.Run.ID != id || saved.Run.SessionID != id {
			return nil, fmt.Errorf("invalid helper run index %s", id)
		}
		saved.Run.Context = saved.Context
		saved.Run.Artifacts = map[string]Artifact{}
		for aid, a := range saved.Artifacts {
			if !validID(aid) || a.ID != aid || !localName(a.Path) || !allowedArtifact(a.Path) {
				return nil, fmt.Errorf("invalid artifact index")
			}
			saved.Run.Artifacts[aid] = Artifact{ID: aid, Name: a.Name, Path: a.Path}
		}
		state := &runState{run: saved.Run, wake: map[chan struct{}]struct{}{}}
		if _, e = s.readEventsLocked(state, 0, 0); e != nil {
			return nil, e
		}
		// A helper restart leaves no goroutine to finish an in-flight run. Mark
		// the record resumable instead of pretending it is still running.
		if state.run.Execution == "runner" && (state.run.Status == "running" || state.run.Status == "queued") {
			state.run.Status = "resumable"
			state.run.CancelRequested = false
			state.run.UpdatedAt = time.Now().UTC()
			if e = s.saveLocked(state.run); e != nil {
				return nil, e
			}
			if _, e = s.appendLocked(state, "run.interrupted", map[string]any{"status": "resumable"}); e != nil {
				return nil, e
			}
		}
		s.runs[id] = state
	}
	ready = true
	return s, nil
}

func (s *Store) Close() error {
	s.closeOnce.Do(func() {
		// The fixed root-relative marker is removed only if it is still ours.
		if current, err := readLimited(s.root, ".helper.lock", 1024); err == nil && bytes.Equal(current, s.lock) {
			s.closeErr = s.root.Remove(".helper.lock")
		}
		s.closeErr = errors.Join(s.closeErr, s.root.Close())
	})
	return s.closeErr
}

func cloneRun(r Run) Run {
	out := r
	out.Artifacts = nil
	if r.Result != nil {
		result := *r.Result
		result.Warnings = append([]string(nil), r.Result.Warnings...)
		out.Result = &result
	}
	if r.Error != nil {
		errCopy := *r.Error
		out.Error = &errCopy
	}
	return out
}

func (s *Store) ListRuns() []Run {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]Run, 0, len(s.runs))
	for _, state := range s.runs {
		out = append(out, cloneRun(state.run))
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].CreatedAt.Equal(out[j].CreatedAt) {
			return out[i].ID < out[j].ID
		}
		return out[i].CreatedAt.Before(out[j].CreatedAt)
	})
	return out
}

func (s *Store) GetRun(id string) (Run, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	state, ok := s.runs[id]
	if !ok {
		return Run{}, false
	}
	return cloneRun(state.run), true
}

func (s *Store) saveLocked(r Run) error {
	saved := diskRun{Run: r, Context: r.Context, Artifacts: map[string]diskArtifact{}}
	for id, a := range r.Artifacts {
		saved.Artifacts[id] = diskArtifact{ID: a.ID, Name: a.Name, Path: a.Path}
	}
	return writeJSONFile(s.root, path.Join("runs", r.ID, "job.json"), saved)
}

// RunSpec describes helper-level creation. Execution "unconfigured" keeps the
// legacy register-only behaviour; "runner" requires an uploaded asset.
type RunSpec struct {
	Label       string
	Execution   string
	DrawingMode string
	AssetID     string
	Context     string
}

func (s *Store) CreateRun(label string) (Run, error) {
	return s.CreateRunSpec(RunSpec{Label: label, Execution: "unconfigured"})
}

func (s *Store) CreateRunSpec(spec RunSpec) (Run, error) {
	if len(spec.Label) > 256 || strings.ContainsAny(spec.Label, "\r\n\x00") {
		return Run{}, errors.New("invalid run label")
	}
	switch spec.Execution {
	case "", "unconfigured":
		spec.Execution = "unconfigured"
	case "runner":
		if !validID(spec.AssetID) {
			return Run{}, errors.New("runner run requires an uploaded asset")
		}
	default:
		return Run{}, errors.New("invalid run execution")
	}
	if len(spec.Context) > maxRunContextBytes || strings.ContainsRune(spec.Context, '\x00') {
		return Run{}, errors.New("invalid run context")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	id, err := randomID()
	if err != nil {
		return Run{}, err
	}
	dir := path.Join("runs", id)
	if err = s.root.Mkdir(dir, 0700); err != nil {
		return Run{}, err
	}
	if err = s.root.Mkdir(path.Join(dir, "workspace"), 0700); err != nil {
		return Run{}, err
	}
	now := time.Now().UTC()
	r := Run{ID: id, SessionID: id, Label: spec.Label, Status: "queued", Execution: spec.Execution, DrawingMode: spec.DrawingMode, AssetID: spec.AssetID, ContextBytes: len(spec.Context), Context: spec.Context, CreatedAt: now, UpdatedAt: now, Artifacts: map[string]Artifact{}}
	if err = s.saveLocked(r); err != nil {
		return Run{}, err
	}
	state := &runState{run: r, wake: map[chan struct{}]struct{}{}}
	s.runs[id] = state
	if _, err = s.appendLocked(state, "run.created", cloneRun(r)); err != nil {
		return Run{}, err
	}
	return cloneRun(r), nil
}

// StartRun atomically records that the runner goroutine is starting.
func (s *Store) StartRun(id string) (Run, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	state, ok := s.runs[id]
	if !ok {
		return Run{}, os.ErrNotExist
	}
	if state.run.Execution != "runner" {
		return Run{}, errors.New("run is not executable")
	}
	if state.run.Status != "queued" {
		return Run{}, errors.New("run is not queued")
	}
	state.run.Status = "running"
	state.run.UpdatedAt = time.Now().UTC()
	if err := s.saveLocked(state.run); err != nil {
		return Run{}, err
	}
	if _, err := s.appendLocked(state, "run.started", map[string]any{"status": "running", "drawing_mode": state.run.DrawingMode}); err != nil {
		return Run{}, err
	}
	return cloneRun(state.run), nil
}

// SetResumeQueued resets a terminal run for an explicit, same-workspace resume.
func (s *Store) SetResumeQueued(id string) (Run, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	state, ok := s.runs[id]
	if !ok {
		return Run{}, os.ErrNotExist
	}
	if state.run.Execution != "runner" {
		return Run{}, errors.New("run is not executable")
	}
	state.run.Status = "queued"
	state.run.Result = nil
	state.run.Error = nil
	state.run.CancelRequested = false
	// Deliverables belong to the previous accepted attempt. A resumed run must
	// not expose stale artifact IDs before it produces its own result.
	state.run.Artifacts = map[string]Artifact{}
	state.run.UpdatedAt = time.Now().UTC()
	if err := s.saveLocked(state.run); err != nil {
		return Run{}, err
	}
	if _, err := s.appendLocked(state, "run.resumed", map[string]any{"status": "queued"}); err != nil {
		return Run{}, err
	}
	return cloneRun(state.run), nil
}

// RequestCancel records an explicit cancel for a running/queued runner run.
// It never cancels on HTTP disconnect; only this call does.
func (s *Store) RequestCancel(id string) (Run, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	state, ok := s.runs[id]
	if !ok {
		return Run{}, false, os.ErrNotExist
	}
	if state.run.Execution != "runner" {
		return cloneRun(state.run), false, nil
	}
	if state.run.Status != "running" && state.run.Status != "queued" {
		return cloneRun(state.run), false, nil
	}
	state.run.CancelRequested = true
	state.run.UpdatedAt = time.Now().UTC()
	if err := s.saveLocked(state.run); err != nil {
		return Run{}, false, err
	}
	if _, err := s.appendLocked(state, "run.cancel_requested", map[string]any{"status": state.run.Status}); err != nil {
		return Run{}, false, err
	}
	return cloneRun(state.run), true, nil
}

// FinishRun records the real terminal status and sanitized summary.
func (s *Store) FinishRun(id, status string, result *RunResult, runErr *RunError) (Run, error) {
	switch status {
	case "accepted", "failed", "cancelled", "resumable":
	default:
		return Run{}, errors.New("invalid terminal run status")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	state, ok := s.runs[id]
	if !ok {
		return Run{}, os.ErrNotExist
	}
	state.run.Status = status
	state.run.CancelRequested = false
	state.run.UpdatedAt = time.Now().UTC()
	state.run.Result = result
	state.run.Error = runErr
	if err := s.saveLocked(state.run); err != nil {
		return Run{}, err
	}
	if _, err := s.appendLocked(state, "run.completed", map[string]any{"status": status, "result": result}); err != nil {
		return Run{}, err
	}
	return cloneRun(state.run), nil
}

// Workspace returns a constrained handle for trusted backend adapters only;
// no HTTP endpoint accepts or returns a workspace filesystem path.
func (s *Store) Workspace(id string) (*os.Root, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.runs[id]; !ok {
		return nil, os.ErrNotExist
	}
	return s.root.OpenRoot(path.Join("runs", id, "workspace"))
}

// WorkspacePath is an internal absolute path used only to invoke the runner.
// It must never be placed in an HTTP response or event payload.
func (s *Store) WorkspacePath(id string) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.runs[id]; !ok {
		return "", os.ErrNotExist
	}
	return filepath.Join(s.dir, "runs", id, "workspace"), nil
}

// Dir is the private helper state directory. Internal use only.
func (s *Store) Dir() string { return s.dir }

func allowedArtifact(name string) bool {
	switch strings.ToLower(path.Ext(name)) {
	case ".png", ".jpg", ".jpeg", ".webp", ".gif", ".pdf", ".tex", ".lua", ".asy":
		return true
	}
	return false
}

func allowedAssetFile(name string) bool {
	if path.Base(name) != name {
		return false
	}
	switch strings.ToLower(path.Ext(name)) {
	case ".png", ".jpg", ".jpeg", ".webp", ".gif":
		return true
	}
	return false
}

func (s *Store) CreateAsset(file, mime string, width, height int, sha string, data []byte) (Asset, error) {
	if !localName(file) || !allowedAssetFile(file) || len(data) == 0 {
		return Asset{}, errors.New("invalid asset")
	}
	id, err := randomID()
	if err != nil {
		return Asset{}, err
	}
	dir := path.Join("assets", id)
	if err = s.root.Mkdir(dir, 0700); err != nil {
		return Asset{}, err
	}
	asset := Asset{ID: id, MIME: mime, Width: width, Height: height, Bytes: int64(len(data)), SHA256: sha, CreatedAt: time.Now().UTC(), File: file}
	if err = atomicWrite(s.root, path.Join(dir, file), data); err != nil {
		_ = s.root.RemoveAll(dir)
		return Asset{}, err
	}
	index := diskAsset{Asset: asset, File: file}
	if err = writeJSONFile(s.root, path.Join(dir, "asset.json"), index); err != nil {
		_ = s.root.RemoveAll(dir)
		return Asset{}, err
	}
	return asset, nil
}

// Asset resolves an opaque ID to metadata plus an internal absolute path.
func (s *Store) Asset(id string) (Asset, string, error) {
	if !validID(id) {
		return Asset{}, "", os.ErrNotExist
	}
	b, err := readLimited(s.root, path.Join("assets", id, "asset.json"), 1<<16)
	if err != nil {
		return Asset{}, "", err
	}
	var index diskAsset
	if json.Unmarshal(b, &index) != nil {
		return Asset{}, "", errors.New("invalid asset index")
	}
	asset := index.Asset
	if asset.ID != id || !localName(index.File) || !allowedAssetFile(index.File) || asset.Width <= 0 || asset.Height <= 0 || asset.Bytes <= 0 || asset.MIME == "" {
		return Asset{}, "", errors.New("invalid asset index")
	}
	asset.File = index.File
	name := path.Join("assets", id, index.File)
	f, err := s.root.Open(name)
	if err != nil {
		return Asset{}, "", err
	}
	st, err := f.Stat()
	f.Close()
	if err != nil || !st.Mode().IsRegular() {
		return Asset{}, "", errors.New("asset must be regular")
	}
	return asset, filepath.Join(s.dir, "assets", id, filepath.FromSlash(index.File)), nil
}

func (s *Store) OpenAsset(id string) (*os.File, Asset, error) {
	asset, _, err := s.Asset(id)
	if err != nil {
		return nil, Asset{}, err
	}
	f, err := s.root.Open(path.Join("assets", id, asset.File))
	if err != nil {
		return nil, Asset{}, err
	}
	st, err := f.Stat()
	if err != nil || !st.Mode().IsRegular() {
		f.Close()
		return nil, Asset{}, errors.New("asset must be regular")
	}
	return f, asset, nil
}

// RegisterArtifact grants an opaque ID to an explicitly selected regular output
// file. Configs, logs, HTML and transcripts are never served as artifacts.
// Registering the same root-relative path twice returns the existing ID so an
// artifact continues to resolve to the newest bytes after a resume.
func (s *Store) RegisterArtifact(id, name string) (Artifact, error) {
	if !localName(name) || !allowedArtifact(name) {
		return Artifact{}, errors.New("unsupported artifact path")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	state, ok := s.runs[id]
	if !ok {
		return Artifact{}, os.ErrNotExist
	}
	root, err := s.root.OpenRoot(path.Join("runs", id, "workspace"))
	if err != nil {
		return Artifact{}, err
	}
	defer root.Close()
	f, err := root.Open(name)
	if err != nil {
		return Artifact{}, err
	}
	st, err := f.Stat()
	f.Close()
	if err != nil || !st.Mode().IsRegular() {
		return Artifact{}, errors.New("artifact must be regular")
	}
	for _, existing := range state.run.Artifacts {
		if existing.Path == name {
			return existing, nil
		}
	}
	aid, err := randomID()
	if err != nil {
		return Artifact{}, err
	}
	a := Artifact{ID: aid, Name: path.Base(name), Path: name}
	state.run.Artifacts[aid] = a
	if err = s.saveLocked(state.run); err != nil {
		delete(state.run.Artifacts, aid)
		return Artifact{}, err
	}
	return a, nil
}

// Embedded crop assets live at exactly one fixed, workspace-relative
// directory. Nothing else in the workspace may be published this way: no
// reference image, no preview, no transcript and no nested subdirectory.
const (
	embeddedAssetDir      = "media/embedded"
	embeddedAssetMaxBytes = 32 << 20
	embeddedAssetMaxCount = 12
)

var (
	// The drawing stage names crops crop-<12 lowercase hex>.<png|jpg|jpeg>;
	// nothing else may be published as an embedded asset.
	embeddedAssetBase = regexp.MustCompile(`^crop-[0-9a-f]{12}\.(?:png|jpg|jpeg)$`)
	sha256Pattern     = regexp.MustCompile(`^[0-9a-f]{64}$`)
)

// EmbeddedAssetPath reports whether name is exactly one crop path the drawing
// stage is allowed to produce (media/embedded/crop-*.png), using the same
// portable, traversal-free rules as other persisted paths.
func EmbeddedAssetPath(name string) bool {
	if !localName(name) {
		return false
	}
	if strings.ToLower(path.Dir(name)) != embeddedAssetDir {
		return false
	}
	return embeddedAssetBase.MatchString(path.Base(name))
}

// RegisterEmbeddedArtifact publishes one validated reference crop. The path
// must match EmbeddedAssetPath, the file must be a regular non-empty file of
// bounded size, and when the accepted result reported a hash the bytes must
// still match it. Callers never get to choose an arbitrary path.
func (s *Store) RegisterEmbeddedArtifact(id, name, wantSHA string) (Artifact, error) {
	if !EmbeddedAssetPath(name) {
		return Artifact{}, errors.New("unsupported embedded asset path")
	}
	wantSHA = strings.ToLower(strings.TrimSpace(wantSHA))
	if wantSHA != "" && !sha256Pattern.MatchString(wantSHA) {
		return Artifact{}, errors.New("invalid embedded asset hash")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	state, ok := s.runs[id]
	if !ok {
		return Artifact{}, os.ErrNotExist
	}
	root, err := s.root.OpenRoot(path.Join("runs", id, "workspace"))
	if err != nil {
		return Artifact{}, err
	}
	defer root.Close()
	f, err := root.Open(name)
	if err != nil {
		return Artifact{}, err
	}
	st, err := f.Stat()
	if err != nil || !st.Mode().IsRegular() || st.Size() <= 0 || st.Size() > embeddedAssetMaxBytes {
		f.Close()
		return Artifact{}, errors.New("embedded asset must be a regular image")
	}
	if wantSHA != "" {
		digest := sha256.New()
		_, copyErr := io.Copy(digest, io.LimitReader(f, embeddedAssetMaxBytes+1))
		f.Close()
		if copyErr != nil {
			return Artifact{}, copyErr
		}
		if hex.EncodeToString(digest.Sum(nil)) != wantSHA {
			return Artifact{}, errors.New("embedded asset does not match the reported hash")
		}
	} else {
		f.Close()
	}
	for _, existing := range state.run.Artifacts {
		if existing.Path == name {
			return existing, nil
		}
	}
	if len(state.run.Artifacts) >= 64 {
		return Artifact{}, errors.New("artifact limit reached")
	}
	aid, err := randomID()
	if err != nil {
		return Artifact{}, err
	}
	a := Artifact{ID: aid, Name: path.Base(name), Path: name}
	state.run.Artifacts[aid] = a
	if err = s.saveLocked(state.run); err != nil {
		delete(state.run.Artifacts, aid)
		return Artifact{}, err
	}
	return a, nil
}

func (s *Store) Artifacts(id string) []Artifact {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := []Artifact{}
	if state, ok := s.runs[id]; ok {
		for _, a := range state.run.Artifacts {
			a.Path = ""
			out = append(out, a)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}

func (s *Store) OpenArtifact(id, aid string) (*os.File, Artifact, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	state, ok := s.runs[id]
	if !ok {
		return nil, Artifact{}, os.ErrNotExist
	}
	a, ok := state.run.Artifacts[aid]
	if !ok {
		return nil, Artifact{}, os.ErrNotExist
	}
	root, err := s.root.OpenRoot(path.Join("runs", id, "workspace"))
	if err != nil {
		return nil, Artifact{}, err
	}
	defer root.Close()
	f, err := root.Open(a.Path)
	if err != nil {
		return nil, Artifact{}, err
	}
	st, err := f.Stat()
	if err != nil || !st.Mode().IsRegular() {
		f.Close()
		return nil, Artifact{}, errors.New("artifact must be regular")
	}
	a.Path = ""
	return f, a, nil
}

// AppendEvent must be called only after the corresponding business transcript
// has been committed. The helper event is synced before any subscriber wakes.
func (s *Store) AppendEvent(id, kind string, payload any) (Event, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	state, ok := s.runs[id]
	if !ok {
		return Event{}, os.ErrNotExist
	}
	return s.appendLocked(state, kind, payload)
}

func (s *Store) appendLocked(state *runState, kind string, payload any) (Event, error) {
	if kind == "" || len(kind) > 80 || strings.ContainsAny(kind, "\r\n\x00") {
		return Event{}, errors.New("invalid event type")
	}
	b, err := json.Marshal(payload)
	if err != nil {
		return Event{}, err
	}
	e := Event{Version: Version, SessionID: state.run.ID, Seq: state.seq + 1, Type: kind, Payload: b}
	line, err := json.Marshal(e)
	if err != nil {
		return Event{}, err
	}
	line = append(line, '\n')
	if len(line) > maxEventBytes {
		return Event{}, errors.New("event exceeds limit")
	}
	f, err := s.root.OpenFile(path.Join("runs", state.run.ID, "events.jsonl"), os.O_CREATE|os.O_WRONLY, 0600)
	if err != nil {
		return Event{}, err
	}
	defer f.Close()
	// Ignore an incomplete final record on read and discard only that uncommitted
	// helper tail before append; production session.jsonl is never opened here.
	if err = f.Truncate(state.committed); err != nil {
		return Event{}, err
	}
	if _, err = f.Seek(state.committed, io.SeekStart); err != nil {
		return Event{}, err
	}
	if _, err = f.Write(line); err == nil {
		err = f.Sync()
	}
	if err != nil {
		_ = f.Truncate(state.committed)
		return Event{}, err
	}
	state.seq = e.Seq
	state.committed += int64(len(line))
	for ch := range state.wake {
		select {
		case ch <- struct{}{}:
		default:
		}
	}
	return e, nil
}

// readEventsLocked validates all complete records and ignores a half-written
// final line. limit=0 is used only during startup to rebuild the last sequence.
func (s *Store) readEventsLocked(state *runState, after uint64, limit int) ([]Event, error) {
	out := []Event{}
	f, err := s.root.Open(path.Join("runs", state.run.ID, "events.jsonl"))
	if errors.Is(err, os.ErrNotExist) {
		return out, nil
	}
	if err != nil {
		return nil, err
	}
	defer f.Close()
	reader := bufio.NewReaderSize(f, maxEventBytes)
	var seq uint64
	var committed int64
	for {
		line, e := reader.ReadSlice('\n')
		if e == io.EOF {
			break
		}
		if e != nil {
			return nil, errors.New("invalid helper event log")
		}
		var event Event
		if json.Unmarshal(bytes.TrimSpace(line), &event) != nil || event.Seq != seq+1 || event.SessionID != state.run.ID || event.Version != Version {
			return nil, errors.New("invalid helper event record")
		}
		seq = event.Seq
		committed += int64(len(line))
		if seq > after && limit > 0 && len(out) < limit {
			out = append(out, event)
		}
	}
	state.seq = seq
	state.committed = committed
	return out, nil
}

func (s *Store) Events(id string, after uint64, limit int) ([]Event, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	state, ok := s.runs[id]
	if !ok {
		return nil, os.ErrNotExist
	}
	if after > state.seq {
		return nil, errors.New("event cursor exceeds last sequence")
	}
	if limit <= 0 || limit > 1000 {
		limit = 200
	}
	return s.readEventsLocked(state, after, limit)
}

func (s *Store) subscribe(id string) (<-chan struct{}, func(), error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	state, ok := s.runs[id]
	if !ok {
		return nil, nil, os.ErrNotExist
	}
	ch := make(chan struct{}, 1)
	state.wake[ch] = struct{}{}
	return ch, func() { s.mu.Lock(); delete(state.wake, ch); s.mu.Unlock() }, nil
}
