package drawing

import (
	"context"
	"encoding/json"
	"image"
	"image/color"
	"image/png"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	cf "github.com/ai-npee/compare-figure/go"
	"github.com/ai-npee/compare-figure/go/render"
)

func writeTestPNG(t *testing.T, path string, w, h int, fill color.Color) {
	t.Helper()
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	im := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			im.Set(x, y, fill)
		}
	}
	if err = png.Encode(f, im); err != nil {
		t.Fatal(err)
	}
	if err = f.Close(); err != nil {
		t.Fatal(err)
	}
}

func TestCropImageCreatesOpaqueAssetAndStableManifest(t *testing.T) {
	h := testHarness(t, nil)
	ctx := context.Background()
	text, _, err := h.Execute(ctx, "crop_image", map[string]any{"left": 25.0, "top": 25.0, "right": 75.0, "bottom": 75.0})
	if err != nil || !strings.Contains(text, "CROP OK") {
		t.Fatalf("crop: %s %v", text, err)
	}
	for _, want := range []string{"RASTER REGION", "media/embedded/crop-", "contains_raster=true", "not a vector redraw"} {
		if !strings.Contains(text, want) {
			t.Fatalf("crop receipt missing %q: %s", want, text)
		}
	}
	entries := h.embeddedEntries()
	if len(entries) != 1 {
		t.Fatalf("expected one embedded asset: %#v", entries)
	}
	rel := stringValue(entries[0]["path"], "")
	if strings.HasPrefix(rel, "/") || !strings.HasPrefix(rel, embeddedDirectory+"/") {
		t.Fatalf("asset path must be workspace-relative under %s: %q", embeddedDirectory, rel)
	}
	img, err := cf.DecodeImage(filepath.Join(h.root, filepath.FromSlash(rel)))
	if err != nil {
		t.Fatal(err)
	}
	if b := img.Bounds(); b.Dx() != 16 || b.Dy() != 12 {
		t.Fatalf("crop must keep the reference pixels: %dx%d", b.Dx(), b.Dy())
	}
	data, err := os.ReadFile(h.manifestPath())
	if err != nil {
		t.Fatal(err)
	}
	var manifest struct {
		Version   string           `json:"version"`
		Reference map[string]any   `json:"reference"`
		Images    []map[string]any `json:"images"`
	}
	if err = json.Unmarshal(data, &manifest); err != nil {
		t.Fatal(err)
	}
	if manifest.Version != embeddedSchema || len(manifest.Images) != 1 {
		t.Fatalf("unexpected manifest: %s", data)
	}
	if manifest.Images[0]["path"] != rel || manifest.Images[0]["sha256"] != entries[0]["sha256"] {
		t.Fatalf("manifest must mirror the registered asset: %s", data)
	}
	if strings.Contains(string(data), h.root) {
		t.Fatalf("manifest must never record host absolute paths: %s", data)
	}
	again, _, err := h.Execute(ctx, "crop_image", map[string]any{"left": 25.0, "top": 25.0, "right": 75.0, "bottom": 75.0})
	if err != nil || !strings.Contains(again, rel) {
		t.Fatalf("repeat crop must be idempotent: %s %v", again, err)
	}
	if len(h.embeddedEntries()) != 1 {
		t.Fatalf("repeat crop must not duplicate the asset: %#v", h.embeddedEntries())
	}
	if _, _, err = h.Execute(ctx, "crop_image", map[string]any{"left": 5.0, "top": 5.0, "right": 45.0, "bottom": 45.0, "name": "panel a"}); err != nil {
		t.Fatal(err)
	}
	if entries = h.embeddedEntries(); len(entries) != 2 {
		t.Fatalf("a different region is a new asset: %#v", entries)
	}
}

func TestCropImageRejectsWholeFigureAndForeignSource(t *testing.T) {
	h := testHarness(t, nil)
	ctx := context.Background()
	other := filepath.Join(filepath.Dir(h.reference), "other.png")
	writeTestPNG(t, other, 20, 20, color.White)
	for _, tc := range []struct {
		args map[string]any
		want string
	}{
		{map[string]any{"left": 0.0, "top": 0.0, "right": 100.0, "bottom": 100.0}, "not a local detail"},
		{map[string]any{"left": 0.0, "top": 0.0, "right": 96.0, "bottom": 96.0}, "not a local detail"},
		{map[string]any{"left": 60.0, "top": 10.0, "right": 40.0, "bottom": 50.0}, "invalid percentage bounds"},
		{map[string]any{"left": 10.0, "top": 10.0, "right": 20.0, "bottom": 20.0}, "larger region"},
		{map[string]any{"left": 25.0, "top": 25.0, "right": 75.0, "bottom": 75.0, "path": "other.png"}, "only crop the current reference image"},
	} {
		text, _, err := h.Execute(ctx, "crop_image", tc.args)
		if err != nil || !strings.Contains(text, "REJECTED") || !strings.Contains(text, tc.want) {
			t.Fatalf("%v => %s %v; want rejection containing %q", tc.args, text, err, tc.want)
		}
	}
	if len(h.embeddedEntries()) != 0 {
		t.Fatalf("rejected crops must not register assets: %#v", h.embeddedEntries())
	}
	if fileExists(h.manifestPath()) {
		t.Fatal("rejected crops must not write a manifest")
	}
	if text, _, err := h.Execute(ctx, "crop_image", map[string]any{"left": 0.0, "top": 0.0, "right": 50.0, "bottom": 50.0, "path": "ref.png"}); err != nil || !strings.Contains(text, "CROP OK") {
		t.Fatalf("the reference itself is a valid crop source: %s %v", text, err)
	}
}

func TestEmbeddedRasterWhitelistAndTamperDetection(t *testing.T) {
	h := testHarness(t, nil)
	ctx := context.Background()
	if text, _, err := h.Execute(ctx, "crop_image", map[string]any{"left": 20.0, "top": 20.0, "right": 80.0, "bottom": 80.0}); err != nil || !strings.Contains(text, "CROP OK") {
		t.Fatalf("crop: %s %v", text, err)
	}
	entries := h.embeddedEntries()
	if len(entries) != 1 {
		t.Fatalf("expected one asset: %#v", entries)
	}
	rel := stringValue(entries[0]["path"], "")
	base := filepath.Base(rel)
	stem := strings.TrimSuffix(base, filepath.Ext(base))
	for _, code := range []string{
		`\includegraphics[width=10mm]{` + rel + `}`,
		`\includegraphics*{` + rel + `}`,
		`\includegraphics{./` + rel + `}`,
		`g:Dimage("` + rel + `", Z(0,0), {graphics_options="width=1cm"})`,
		`g:Dmapimage("` + rel + `", {Z(0,0),Z(1,0),Z(0,1)})`,
		`label(graphic("` + rel + `","width=1cm"), (0,0));`,
	} {
		used, err := h.rasterPolicy(code)
		if err != nil || len(used) != 1 || stringValue(used[0]["path"], "") != rel {
			t.Fatalf("%s => %#v %v", code, used, err)
		}
	}
	for _, tc := range []struct{ code, want string }{
		{`\includegraphics{media/original.png}`, "reference bitmap itself"},
		{`\includegraphics{media/original}`, "reference bitmap itself"},
		{`\includegraphics{ref.png}`, "reference bitmap itself"},
		{`\includegraphics{view_image.jpg}`, "only crop_image assets"},
		{`\includegraphics{view_pdf_1.jpg}`, "only crop_image assets"},
		{`\includegraphics{/tmp/outside.png}`, "workspace-relative"},
		{`\includegraphics{https://example.com/a.png}`, "workspace-relative"},
		{`\includegraphics{../outside.png}`, "inside the workspace"},
		{`\includegraphics{assets/` + base + `}`, "reference the crop as"},
		{`\includegraphics{media/embedded/crop-000000000000.png}`, "only crop_image assets"},
		{`\includegraphics{media/embedded/` + stem + `}`, "exact relative path"},
	} {
		if _, err := h.rasterPolicy(tc.code); err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Fatalf("%s => %v; want %q", tc.code, err, tc.want)
		}
	}
	// A restored workspace keeps the whitelist from the manifest, not the state.
	restored := &Harness{root: h.root, reference: h.reference, Options: h.Options, State: newState()}
	if used, err := restored.rasterPolicy(`\includegraphics{` + rel + `}`); err != nil || len(used) != 1 {
		t.Fatalf("manifest must survive state loss: %#v %v", used, err)
	}
	// Tampering with the asset bytes invalidates the recorded crop.
	if err := os.WriteFile(filepath.Join(h.root, filepath.FromSlash(rel)), []byte("not the crop"), 0644); err != nil {
		t.Fatal(err)
	}
	if _, err := h.rasterPolicy(`\includegraphics{` + rel + `}`); err == nil || !strings.Contains(err.Error(), "no longer matches") {
		t.Fatalf("tampered asset must be rejected: %v", err)
	}
}

func TestPreviewImagesCannotBeEmbedded(t *testing.T) {
	h := testHarness(t, nil)
	if _, _, err := h.Execute(context.Background(), "view_image", map[string]any{"path": "ref.png"}); err != nil {
		t.Fatal(err)
	}
	if !fileExists(filepath.Join(h.root, "view_image.jpg")) {
		t.Fatal("view_image must still produce its preview")
	}
	if _, err := h.rasterPolicy(`\includegraphics{view_image.jpg}`); err == nil {
		t.Fatal("a view_image preview must never become an embeddable asset")
	}
}

func TestCompileRejectsUnpermittedEmbeddedImage(t *testing.T) {
	h := testHarness(t, map[string]any{"drawing_mode": "latex"})
	ctx := context.Background()
	body := "\\begin{tikzpicture}\\node{\\includegraphics{media/original.png}};\\end{tikzpicture}\n"
	if text, _, err := h.Execute(ctx, "write_file", map[string]any{"path": "figure.tex", "content": body}); err != nil || !strings.Contains(text, "WROTE") {
		t.Fatalf("write: %s %v", text, err)
	}
	text, _, err := h.Execute(ctx, "compile", map[string]any{"path": "figure.tex"})
	if err != nil || !strings.HasPrefix(text, "REJECTED:") || !strings.Contains(text, "reference bitmap itself") {
		t.Fatalf("compile must refuse the reference bitmap: %s %v", text, err)
	}
	if truth(h.State["compile_ok"]) {
		t.Fatal("a rejected source must not be recorded as compiled")
	}
	if text, _, err = h.Execute(ctx, "compile", map[string]any{"path": "figure.tex"}); err != nil || !strings.Contains(text, "crop_image") {
		t.Fatalf("rejection must point at crop_image: %s %v", text, err)
	}
}


// pdfRasterCount counts embedded images in a PDF so a silently dropped crop
// (LaTeX draft fallback) cannot pass as a successful delivery.
func pdfRasterCount(t *testing.T, pdf string) int {
	t.Helper()
	if _, err := exec.LookPath("pdfimages"); err != nil {
		return -1
	}
	out, err := exec.Command("pdfimages", "-list", pdf).CombinedOutput()
	if err != nil {
		t.Fatalf("pdfimages %s: %v: %s", pdf, err, out)
	}
	lines := strings.Split(strings.TrimSpace(string(out)), "\n")
	count := 0
	for i, line := range lines {
		if i < 2 || strings.TrimSpace(line) == "" {
			continue
		}
		count++
	}
	return count
}

// TestRealEmbeddedCropDeliveryAndRelocation proves the end-to-end path with a
// real TeX run: crop, embed, compile, compare, submit, deliver relative assets,
// and rebuild submitted.tex from an isolated directory.
func TestRealEmbeddedCropDeliveryAndRelocation(t *testing.T) {
	for _, bin := range []string{"pdftoppm", "pdfinfo"} {
		if _, err := exec.LookPath(bin); err != nil {
			t.Skip("Poppler tools unavailable")
		}
	}
	engine := ""
	for _, name := range []string{"lualatex", "xelatex", "pdflatex"} {
		if _, err := exec.LookPath(name); err == nil {
			engine = name
			break
		}
	}
	if engine == "" {
		t.Skip("no TeX engine available")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()
	dir := t.TempDir()
	work := filepath.Join(dir, "work")
	if err := os.MkdirAll(work, 0755); err != nil {
		t.Fatal(err)
	}
	ref := filepath.Join(dir, "reference.png")
	writeTestPNG(t, ref, 240, 180, color.White)
	h, err := New(work, ref, "", -1, 120*time.Second, map[string]any{"drawing_mode": "latex", "max_scale_dev": -1.0, "raster_dpi": 110})
	if err != nil {
		t.Fatal(err)
	}
	text, _, err := h.Execute(ctx, "crop_image", map[string]any{"left": 25.0, "top": 25.0, "right": 75.0, "bottom": 75.0, "name": "scan panel"})
	if err != nil || !strings.Contains(text, "CROP OK") {
		t.Fatalf("crop: %s %v", text, err)
	}
	entries := h.embeddedEntries()
	if len(entries) != 1 {
		t.Fatalf("expected one asset: %#v", entries)
	}
	rel := stringValue(entries[0]["path"], "")
	body := "\\begin{tikzpicture}\n\\draw[thick] (0,0) rectangle (4,3);\n\\node[inner sep=0] at (2,1.5) {\\includegraphics[width=20mm]{" + rel + "}};\n\\end{tikzpicture}\n"
	if text, _, err = h.Execute(ctx, "write_file", map[string]any{"path": "figure.tex", "content": body}); err != nil {
		t.Fatalf("write: %s %v", text, err)
	}
	text, _, err = h.Execute(ctx, "compile", map[string]any{"path": "figure.tex"})
	if err != nil || !strings.Contains(text, "COMPILE OK") {
		t.Fatalf("compile: %s %v", text, err)
	}
	if !strings.Contains(text, "Embedded raster: 1") {
		t.Fatalf("compile receipt must disclose the embedded raster: %s", text)
	}
	if n := pdfRasterCount(t, filepath.Join(work, "standalone.pdf")); n == 0 {
		t.Fatal("the embedded crop is missing from standalone.pdf")
	}
	if err = renderAtDPI(ctx, filepath.Join(work, "standalone.pdf"), 110, ref); err != nil {
		t.Fatal(err)
	}
	if text, _, err = h.Execute(ctx, "compare_figure", map[string]any{"detail": "gray"}); err != nil || text == "" {
		t.Fatalf("compare: %s %v", text, err)
	}
	text, _, err = h.Execute(ctx, "submit", map[string]any{"path": "figure.tex"})
	if err != nil || !strings.HasPrefix(text, "SUBMITTED") {
		t.Fatalf("submit: %s %v", text, err)
	}
	result, err := h.Deliver(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if result["contains_raster"] != true {
		t.Fatalf("delivery must disclose contains_raster: %#v", result)
	}
	images, ok := result["embedded_images"].([]any)
	if !ok || len(images) != 1 {
		t.Fatalf("delivery must list embedded_images: %#v", result["embedded_images"])
	}
	item := images[0].(map[string]any)
	if item["path"] != rel || stringValue(item["sha256"], "") == "" || item["bbox_pct"] == nil {
		t.Fatalf("embedded_images entry must carry path/hash/bbox: %#v", item)
	}
	encoded, _ := json.Marshal(item)
	if strings.Contains(string(encoded), dir) {
		t.Fatalf("embedded_images must not leak absolute paths: %#v", item)
	}
	warnings, _ := result["warnings"].([]string)
	if len(warnings) == 0 || !strings.Contains(strings.Join(warnings, "\n"), "not a pure vector redraw") {
		t.Fatalf("delivery must warn about the raster: %#v", result["warnings"])
	}
	texPath := result["submitted_tex"].(string)
	tex, err := os.ReadFile(texPath)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"\\usepackage{graphicx}", rel, "\\begin{tikzpicture}"} {
		if !strings.Contains(string(tex), want) {
			t.Fatalf("submitted.tex missing %q:\n%s", want, tex)
		}
	}
	if strings.Contains(string(tex), dir) {
		t.Fatalf("submitted.tex must stay relocatable:\n%s", tex)
	}
	// Rebuild submitted.tex plus its assets from an isolated directory.
	moved := filepath.Join(dir, "moved")
	if err = os.MkdirAll(moved, 0755); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(texPath)
	if err != nil {
		t.Fatal(err)
	}
	movedTeX := filepath.Join(moved, "submitted.tex")
	if err = os.WriteFile(movedTeX, data, 0644); err != nil {
		t.Fatal(err)
	}
	assetData, err := os.ReadFile(filepath.Join(work, filepath.FromSlash(rel)))
	if err != nil {
		t.Fatal(err)
	}
	assetDir := filepath.Join(moved, filepath.FromSlash(embeddedDirectory))
	if err = os.MkdirAll(assetDir, 0755); err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(filepath.Join(assetDir, filepath.Base(rel)), assetData, 0644); err != nil {
		t.Fatal(err)
	}
	rebuilt, err := render.Compile(ctx, movedTeX, moved, map[string]any{"drawing_mode": "latex", "output_name": "relocated"})
	if err != nil || !truth(rebuilt["ok"]) {
		t.Fatalf("relocated rebuild failed: %#v %v", rebuilt, err)
	}
	if _, err = os.Stat(stringValue(rebuilt["pdf"], "")); err != nil {
		t.Fatalf("relocated PDF: %v", err)
	}
}

// TestRealLuaDrawEmbeddedCropDelivery proves the default LuaDraw mode can embed
// a local crop through Dimage, and that the delivered TeX keeps a relative,
// relocatable reference to the asset.
func TestRealLuaDrawEmbeddedCropDelivery(t *testing.T) {
	for _, bin := range []string{"pdftoppm", "pdfinfo"} {
		if _, err := exec.LookPath(bin); err != nil {
			t.Skip("Poppler tools unavailable")
		}
	}
	projectRoot, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	ldroot := filepath.Join(projectRoot, "vendor", "luadraw-3.7", "luadraw")
	if _, err = os.Stat(ldroot); err != nil {
		t.Skip("LuaDraw vendor resources unavailable")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()
	dir := t.TempDir()
	work := filepath.Join(dir, "work")
	if err = os.MkdirAll(work, 0755); err != nil {
		t.Fatal(err)
	}
	ref := filepath.Join(dir, "reference.png")
	writeTestPNG(t, ref, 240, 180, color.White)
	options := map[string]any{"resource_root": ldroot, "luadraw_root": ldroot, "max_scale_dev": -1.0, "raster_dpi": 110}
	h, err := New(work, ref, "", -1, 120*time.Second, options)
	if err != nil {
		t.Fatal(err)
	}
	if text, _, err := h.Execute(ctx, "crop_image", map[string]any{"left": 25.0, "top": 25.0, "right": 75.0, "bottom": 75.0}); err != nil || !strings.Contains(text, "CROP OK") {
		t.Fatalf("crop: %s %v", text, err)
	}
	entries := h.embeddedEntries()
	if len(entries) != 1 {
		t.Fatalf("expected one asset: %#v", entries)
	}
	rel := stringValue(entries[0]["path"], "")
	source := "local ld=luadraw\n" +
		"local g=ld.graph:new{window={-2,2,-2,2},bbox=false}\n" +
		"g:Dimage(\"" + rel + "\", Z(0,0), {graphics_options=\"width=20mm\"})\n" +
		"g:Dline(-1.5,-1.5,1.5,1.5,\"red,thick\")\n" +
		"g:Show()\n"
	if text, _, err := h.Execute(ctx, "write_file", map[string]any{"path": "figure.lua", "content": source}); err != nil {
		t.Fatalf("write: %s %v", text, err)
	}
	text, _, err := h.Execute(ctx, "compile", map[string]any{"path": "figure.lua"})
	if err != nil || !strings.Contains(text, "COMPILE OK") || !strings.Contains(text, "Embedded raster: 1") {
		t.Fatalf("compile: %s %v", text, err)
	}
	if n := pdfRasterCount(t, filepath.Join(work, "standalone.pdf")); n == 0 {
		t.Fatal("the embedded crop is missing from standalone.pdf")
	}
	if err = renderAtDPI(ctx, filepath.Join(work, "standalone.pdf"), 110, ref); err != nil {
		t.Fatal(err)
	}
	if text, _, err = h.Execute(ctx, "compare_figure", map[string]any{"detail": "gray"}); err != nil || text == "" {
		t.Fatalf("compare: %s %v", text, err)
	}
	if text, _, err = h.Execute(ctx, "submit", map[string]any{"path": "figure.lua"}); err != nil || !strings.HasPrefix(text, "SUBMITTED") {
		t.Fatalf("submit: %s %v", text, err)
	}
	result, err := h.Deliver(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if result["contains_raster"] != true {
		t.Fatalf("delivery must disclose contains_raster: %#v", result)
	}
	if images, ok := result["embedded_images"].([]any); !ok || len(images) != 1 {
		t.Fatalf("delivery must list one embedded image: %#v", result["embedded_images"])
	}
	tex, err := os.ReadFile(result["submitted_tex"].(string))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"\\usepackage{graphicx}", "\\begin{luadraw}{name=submitted}", rel, "Dimage("} {
		if !strings.Contains(string(tex), want) {
			t.Fatalf("submitted.tex missing %q:\n%s", want, tex)
		}
	}
	if strings.Contains(string(tex), dir) {
		t.Fatalf("submitted.tex must not contain host paths:\n%s", tex)
	}
	moved := filepath.Join(dir, "moved")
	assetDir := filepath.Join(moved, filepath.FromSlash(embeddedDirectory))
	if err = os.MkdirAll(assetDir, 0755); err != nil {
		t.Fatal(err)
	}
	assetData, err := os.ReadFile(filepath.Join(work, filepath.FromSlash(rel)))
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(filepath.Join(assetDir, filepath.Base(rel)), assetData, 0644); err != nil {
		t.Fatal(err)
	}
	movedTeX := filepath.Join(moved, "submitted.tex")
	if err = os.WriteFile(movedTeX, tex, 0644); err != nil {
		t.Fatal(err)
	}
	rebuilt, err := render.Compile(ctx, movedTeX, moved, map[string]any{"drawing_mode": "luadraw", "output_name": "relocated", "luadraw_root": ldroot, "resource_root": ldroot})
	if err != nil || !truth(rebuilt["ok"]) {
		t.Fatalf("relocated LuaDraw rebuild failed: %#v %v", rebuilt, err)
	}
	if _, err = os.Stat(stringValue(rebuilt["pdf"], "")); err != nil {
		t.Fatalf("relocated PDF: %v", err)
	}
}
