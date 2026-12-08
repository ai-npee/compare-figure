package web

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ai-npee/compare-figure/go/runner"
)

// cropName is a real drawing-stage crop name: crop-<12 lowercase hex>.<ext>.
const cropName = "crop-0123456789ab.png"

func sha256Hex(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

// writeEmbeddedCrop writes one crop into the private run workspace exactly
// where the drawing stage leaves it.
func writeEmbeddedCrop(t *testing.T, workspace, rel string, data []byte) {
	t.Helper()
	target := filepath.Join(workspace, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(target), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(target, data, 0600); err != nil {
		t.Fatal(err)
	}
}

func embeddedItem(rel string, data []byte, extra map[string]any) map[string]any {
	item := map[string]any{"path": rel, "sha256": sha256Hex(data), "bytes": float64(len(data)), "width_px": float64(24), "height_px": float64(18), "format": "png", "source": "reference_crop"}
	for key, value := range extra {
		item[key] = value
	}
	return item
}

func TestEmbeddedAssetPathIsFixedAndTraversalFree(t *testing.T) {
	allowed := []string{"media/embedded/crop-0123456789ab.png", "media/embedded/crop-ffffffffffff.jpg", "media/embedded/crop-000000000000.jpeg"}
	for _, name := range allowed {
		if !EmbeddedAssetPath(name) {
			t.Fatalf("%q should be a valid embedded asset path", name)
		}
	}
	rejected := []string{
		"",
		"crop-0123456789ab.png",
		"media/crop-0123456789ab.png",
		"media/embedded/sub/crop-0123456789ab.png",
		"media/embedded/../crop-0123456789ab.png",
		"media/embedded/../../escape.png",
		"../media/embedded/crop-0123456789ab.png",
		"/etc/crop-0123456789ab.png",
		`C:\media\embedded\crop-0123456789ab.png`,
		"media/original.png",
		"media/embedded/crop-0123456789ab.svg",
		"media/embedded/crop-0123456789ab.png.txt",
		"media/embedded/crop-NOTHEX00000.png",
		"media/embedded/crop-0123456789abcdef.png",
		"预览/submitted.png",
		"submitted.pdf",
	}
	for _, name := range rejected {
		if EmbeddedAssetPath(name) {
			t.Fatalf("%q must be rejected as an embedded asset path", name)
		}
	}
}

func TestRegisterEmbeddedArtifactVerifiesFileAndHash(t *testing.T) {
	dir := t.TempDir()
	s, err := New(Options{StateDir: filepath.Join(dir, "state"), ConfigPath: filepath.Join(dir, "config", "runner.yaml"), Origin: "http://127.0.0.1:8090", ResourceRoot: filepath.Join(dir, "resources"), Runner: func(context.Context, runner.Options) (runner.Object, error) { return nil, nil }})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	run, err := s.store.CreateRun("raster")
	if err != nil {
		t.Fatal(err)
	}
	workspace, err := s.store.WorkspacePath(run.ID)
	if err != nil {
		t.Fatal(err)
	}
	data := []byte("crop-bytes")
	writeEmbeddedCrop(t, workspace, "media/embedded/"+cropName, data)

	if _, err := s.store.RegisterEmbeddedArtifact(run.ID, "media/embedded/"+cropName, ""); err != nil {
		t.Fatalf("hashless registration: %v", err)
	}
	if _, err := s.store.RegisterEmbeddedArtifact(run.ID, "media/embedded/crop-ffffffffffff.png", sha256Hex(data)); err == nil {
		t.Fatal("missing file must be rejected")
	}
	if _, err := s.store.RegisterEmbeddedArtifact(run.ID, "media/embedded/"+cropName, sha256Hex([]byte("other"))); err == nil {
		t.Fatal("hash mismatch must be rejected")
	}
	if _, err := s.store.RegisterEmbeddedArtifact(run.ID, "media/original.png", ""); err == nil {
		t.Fatal("the reference image must be rejected")
	}
	if _, err := s.store.RegisterEmbeddedArtifact(run.ID, "../../assets/x.png", ""); err == nil {
		t.Fatal("path traversal must be rejected")
	}
	if _, err := s.store.RegisterEmbeddedArtifact(run.ID, "media/embedded/"+cropName, strings.Repeat("0", 40)); err == nil {
		t.Fatal("malformed hash must be rejected")
	}
}

// A legacy accepted result carries no raster fields at all: the summary must
// stay exactly as before and expose no embedded_images key.
func TestLegacyAcceptedResultWithoutRaster(t *testing.T) {
	summary := summarizeResult(runner.Object{"ok": true, "submitted": true, "warnings": []string{}}, func(text string) string { return text })
	if summary.ContainsRaster || len(summary.EmbeddedImages) != 0 {
		t.Fatalf("legacy result must not report raster: %+v", summary)
	}
	encoded, _ := json.Marshal(summary)
	if strings.Contains(string(encoded), "embedded_images") {
		t.Fatalf("legacy summary must omit embedded_images: %s", encoded)
	}
}

func TestAcceptedRunPublishesOnlyListedValidatedCrops(t *testing.T) {
	cropBytes := []byte("crop-bytes")
	fake := &fakeRunner{}
	fake.run = func(ctx context.Context, opts runner.Options) (runner.Object, error) {
		writeDeliverables(t, opts.Out)
		workspace := opts.Out
		writeEmbeddedCrop(t, workspace, "media/embedded/"+cropName, cropBytes)
		// Present on disk but never listed by the accepted result: must NOT be published.
		writeEmbeddedCrop(t, workspace, "media/embedded/crop-bbbbbbbbbbbb.png", []byte("unlisted"))
		// The reference image is always on disk here; it must never be published.
		writeEmbeddedCrop(t, workspace, "media/original.png", []byte("reference"))
		return runner.Object{
			"ok": true, "submitted": true, "warnings": []string{}, "contains_raster": true,
			"embedded_images": []any{
				embeddedItem("media/embedded/"+cropName, cropBytes, nil),
				embeddedItem("media/embedded/crop-cccccccccccc.png", []byte("missing"), nil),
				embeddedItem("../assets/escape.png", []byte("escape"), nil),
				embeddedItem("media/original.png", []byte("reference"), nil),
			},
		}, nil
	}
	s, _ := newLifecycleService(t, fake)
	assetID, _ := uploadAsset(t, s)
	runData := createExecutionRun(t, s, assetID, "context", "luadraw")
	id := runData["id"].(string)
	run := waitStatus(t, s, id, "accepted")
	if run.Result == nil || !run.Result.ContainsRaster {
		t.Fatalf("accepted raster result: %+v", run.Result)
	}
	if len(run.Result.EmbeddedImages) != 1 {
		t.Fatalf("only the listed valid crop may be published: %+v", run.Result.EmbeddedImages)
	}
	image := run.Result.EmbeddedImages[0]
	if image.Name != cropName || image.ArtifactID == "" || image.SHA256 != sha256Hex(cropBytes) || image.Bytes != int64(len(cropBytes)) {
		t.Fatalf("embedded image summary: %+v", image)
	}
	if len(run.Result.Warnings) != 1 || !strings.Contains(run.Result.Warnings[0], "could not be validated") {
		t.Fatalf("rejected crops need one path-free warning: %v", run.Result.Warnings)
	}
	workspace, _ := s.store.WorkspacePath(id)
	detail := data(t, request(t, s, "GET", "/api/v1/runs/"+id, ""))
	encoded, _ := json.Marshal(detail)
	for _, secret := range []string{workspace, s.store.Dir(), "media/embedded", "media/original", "../assets/escape.png", "crop-bbbbbbbbbbbb.png"} {
		if strings.Contains(string(encoded), secret) {
			t.Fatalf("run detail leaked %q: %s", secret, encoded)
		}
	}
	// Only the crop artifact plus the ordinary deliverables are exposed.
	names := map[string]string{}
	for _, raw := range detail["artifacts"].([]any) {
		artifact := raw.(map[string]any)
		names[artifact["name"].(string)] = artifact["id"].(string)
	}
	if _, ok := names["crop-bbbbbbbbbbbb.png"]; ok {
		t.Fatal("unlisted crop on disk was published")
	}
	if _, ok := names["original.png"]; ok {
		t.Fatal("reference image was published")
	}
	if names[cropName] != image.ArtifactID {
		t.Fatalf("artifact id mismatch: %v", names)
	}
	download := request(t, s, "GET", "/api/v1/sessions/"+id+"/artifacts/"+image.ArtifactID, "")
	if download.Code != 200 || string(download.Body.Bytes()) != string(cropBytes) {
		t.Fatalf("crop download: %d %q", download.Code, download.Body.String())
	}
	// The basename-only summary survives a reload from the private run index.
	reloaded, ok := s.store.GetRun(id)
	if !ok || reloaded.Result == nil || len(reloaded.Result.EmbeddedImages) != 1 || reloaded.Result.EmbeddedImages[0].Name != cropName {
		t.Fatalf("persisted summary: %+v", reloaded.Result)
	}
}

// A result that claims raster without a valid listed crop is still disclosed
// as raster, but publishes nothing and never leaks the rejected path.
func TestUnvalidatedRasterClaimPublishesNothing(t *testing.T) {
	fake := &fakeRunner{}
	fake.run = func(ctx context.Context, opts runner.Options) (runner.Object, error) {
		writeDeliverables(t, opts.Out)
		return runner.Object{"ok": true, "submitted": true, "warnings": []string{}, "contains_raster": true,
			"embedded_images": []any{embeddedItem("media/embedded/../../etc/passwd.png", []byte("x"), nil)}}, nil
	}
	s, _ := newLifecycleService(t, fake)
	assetID, _ := uploadAsset(t, s)
	id := createExecutionRun(t, s, assetID, "context", "luadraw")["id"].(string)
	run := waitStatus(t, s, id, "accepted")
	if run.Result == nil || !run.Result.ContainsRaster || len(run.Result.EmbeddedImages) != 0 {
		t.Fatalf("raster claim without validated crop: %+v", run.Result)
	}
	detail := data(t, request(t, s, "GET", "/api/v1/runs/"+id, ""))
	names := []string{}
	for _, raw := range detail["artifacts"].([]any) {
		names = append(names, raw.(map[string]any)["name"].(string))
	}
	for _, name := range names {
		if strings.Contains(name, "passwd") || strings.Contains(name, "et") {
			t.Fatalf("rejected path was published: %v", names)
		}
	}
	encoded, _ := json.Marshal(detail)
	if strings.Contains(string(encoded), "passwd") {
		t.Fatalf("detail leaked the rejected path: %s", encoded)
	}
}

// A non-accepted run must not publish crops even when the files exist.
func TestResumableRunDoesNotPublishCrops(t *testing.T) {
	data := []byte("crop-bytes")
	fake := &fakeRunner{}
	fake.run = func(ctx context.Context, opts runner.Options) (runner.Object, error) {
		writeEmbeddedCrop(t, opts.Out, "media/embedded/"+cropName, data)
		return runner.Object{"ok": true, "submitted": false, "warnings": []string{}, "contains_raster": true,
			"embedded_images": []any{embeddedItem("media/embedded/"+cropName, data, nil)}}, nil
	}
	s, _ := newLifecycleService(t, fake)
	assetID, _ := uploadAsset(t, s)
	id := createExecutionRun(t, s, assetID, "context", "luadraw")["id"].(string)
	run := waitStatus(t, s, id, "resumable")
	if run.Result == nil || run.Result.ContainsRaster || len(run.Result.EmbeddedImages) != 0 {
		t.Fatalf("resumable run must not publish crops: %+v", run.Result)
	}
	if got := s.store.Artifacts(id); len(got) != 0 {
		t.Fatalf("resumable run registered artifacts: %+v", got)
	}
}
