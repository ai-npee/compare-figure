package drawing

// Local raster regions.
//
// A drawing is normally rebuilt as editable vector source. Some reference
// details (a photograph, a scan texture, a rasterized chart panel) cannot be
// reproduced that way. For those the model may crop ONLY that local region of
// the current reference image into an opaque, workspace-relative asset and
// embed it inside the editable drawing. The whole reference image is never a
// permitted asset, preview images are never permitted, and every embedded
// asset is reported in the delivery result so the figure is never presented as
// a pure vector redraw.

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"image"
	"image/draw"
	"image/jpeg"
	"image/png"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"

	cf "github.com/ai-npee/compare-figure/go"
	"github.com/ai-npee/compare-figure/go/render"
)

const (
	embeddedDirectory  = "media/embedded"
	embeddedManifest   = "media/embedded/manifest.json"
	embeddedSchema     = "compare-figure-embedded/1"
	embeddedMaxImages  = 12
	embeddedMaxPixels  = 8000000
	embeddedMinSidePx  = 8
	embeddedMaxAreaPct = 90.0
)

var embeddedRasterExt = map[string]string{".png": "png", ".jpg": "jpeg", ".jpeg": "jpeg"}

func (h *Harness) manifestPath() string {
	return filepath.Join(h.root, filepath.FromSlash(embeddedManifest))
}

// embeddedEntries returns registered crop assets, falling back to the on-disk
// manifest so a restored or resumed workspace keeps its whitelist.
func (h *Harness) embeddedEntries() []map[string]any {
	entries := []map[string]any{}
	seen := map[string]bool{}
	appendEntry := func(item map[string]any) {
		rel := stringValue(item["path"], "")
		if rel == "" || seen[rel] {
			return
		}
		seen[rel] = true
		entries = append(entries, item)
	}
	if items, ok := h.State["embedded_images"].([]any); ok {
		for _, item := range items {
			if m, ok := item.(map[string]any); ok {
				appendEntry(m)
			}
		}
	}
	if items, ok := h.State["embedded_images"].([]map[string]any); ok {
		for _, m := range items {
			appendEntry(m)
		}
	}
	data, err := os.ReadFile(h.manifestPath())
	if err == nil {
		var manifest struct {
			Images []map[string]any `json:"images"`
		}
		if json.Unmarshal(data, &manifest) == nil {
			for _, m := range manifest.Images {
				appendEntry(m)
			}
		}
	}
	sort.SliceStable(entries, func(i, j int) bool {
		return stringValue(entries[i]["path"], "") < stringValue(entries[j]["path"], "")
	})
	return entries
}

func (h *Harness) embeddedIndex() map[string]map[string]any {
	index := map[string]map[string]any{}
	for _, entry := range h.embeddedEntries() {
		index[path.Base(stringValue(entry["path"], ""))] = entry
	}
	return index
}

func (h *Harness) registerEmbedded(entry map[string]any) {
	entries := h.embeddedEntries()
	replaced := false
	for i, existing := range entries {
		if stringValue(existing["path"], "") == stringValue(entry["path"], "") {
			entries[i] = entry
			replaced = true
			break
		}
	}
	if !replaced {
		entries = append(entries, entry)
	}
	items := make([]any, 0, len(entries))
	for _, e := range entries {
		items = append(items, e)
	}
	h.State["embedded_images"] = items
}

// embeddedManifestData is the stable, relative-path-only manifest shared with
// external consumers. It never records host absolute paths.
func (h *Harness) embeddedManifestData(accepted []string) map[string]any {
	// The manifest never records a host path: the reference is described by its
	// workspace-relative location when it lives inside the run, by its file name
	// otherwise.
	reference := map[string]any{"name": filepath.Base(h.reference)}
	if rel, err := filepath.Rel(h.root, h.reference); err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		reference["path"] = filepath.ToSlash(rel)
	} else {
		reference["external"] = true
	}
	if digest, err := hashFileBytes(h.reference); err == nil {
		reference["sha256"] = digest
	}
	images := []any{}
	for _, entry := range h.embeddedEntries() {
		clean := map[string]any{}
		for _, key := range []string{"path", "sha256", "bytes", "width_px", "height_px", "bbox_pct", "format", "name", "source"} {
			if v, ok := entry[key]; ok {
				clean[key] = v
			}
		}
		images = append(images, clean)
	}
	manifest := map[string]any{"version": embeddedSchema, "reference": reference, "images": images}
	if accepted != nil {
		manifest["accepted"] = accepted
	}
	return manifest
}

func (h *Harness) writeEmbeddedManifest(accepted []string) error {
	dir := filepath.Join(h.root, filepath.FromSlash(embeddedDirectory))
	if err := os.MkdirAll(dir, 0755); err != nil {
		return err
	}
	data, err := json.MarshalIndent(h.embeddedManifestData(accepted), "", "  ")
	if err != nil {
		return err
	}
	return cf.AtomicWrite(h.manifestPath(), append(data, '\n'), 0644)
}

func hashFileBytes(name string) (string, error) {
	data, err := os.ReadFile(name)
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:]), nil
}

func (h *Harness) referenceMM() (float64, float64) {
	if refmm := floatList(h.Options["reference_mm"]); len(refmm) >= 2 && refmm[0] > 0 && refmm[1] > 0 {
		return refmm[0], refmm[1]
	}
	if measurement, ok := h.Options["measurement"].(map[string]any); ok {
		w, hh := number(measurement["width_mm"], number(measurement["WidthMM"], 0)), number(measurement["height_mm"], number(measurement["HeightMM"], 0))
		if w > 0 && hh > 0 {
			return w, hh
		}
	}
	measured, err := MeasureImage(h.reference, "", nil)
	if err == nil && measured.WidthMM > 0 && measured.HeightMM > 0 {
		return measured.WidthMM, measured.HeightMM
	}
	return 0, 0
}

func sameFile(a, b string) bool {
	ra, errA := filepath.EvalSymlinks(a)
	rb, errB := filepath.EvalSymlinks(b)
	if errA == nil && errB == nil {
		return ra == rb
	}
	return filepath.Clean(a) == filepath.Clean(b)
}

// cropImage implements the crop_image tool: an explicit, persistent crop of the
// current reference image.
func (h *Harness) cropImage(a map[string]any) (string, error) {
	if p := strings.TrimSpace(stringValue(a["path"], "")); p != "" {
		resolved, err := h.imagePath(p)
		if err != nil {
			return "", err
		}
		if !sameFile(resolved, h.reference) {
			return "REJECTED: crop_image may only crop the current reference image, and " + p + " is not it. Omit path to crop the reference.", nil
		}
	}
	if len(h.embeddedEntries()) >= embeddedMaxImages {
		return fmt.Sprintf("REJECTED: at most %d local raster regions may be embedded; combine or remove existing crops.", embeddedMaxImages), nil
	}
	l, t, r, b := number(a["left"], 0), number(a["top"], 0), number(a["right"], 100), number(a["bottom"], 100)
	if l < 0 || t < 0 || r > 100 || b > 100 || r <= l || b <= t {
		return fmt.Sprintf("REJECTED: invalid percentage bounds %.2f,%.2f,%.2f,%.2f; expected 0 <= left < right <= 100 and 0 <= top < bottom <= 100.", l, t, r, b), nil
	}
	area := (r - l) * (b - t) / 100
	if area >= embeddedMaxAreaPct {
		return fmt.Sprintf("REJECTED: %.1f%% of the reference is not a local detail. A crop must stay below %.0f%% of the figure area; the reference image itself can never be embedded as the drawing.", area, embeddedMaxAreaPct), nil
	}
	src, err := cf.DecodeImage(h.reference)
	if err != nil {
		return "", err
	}
	bounds := src.Bounds()
	flat := image.NewNRGBA(image.Rect(0, 0, bounds.Dx(), bounds.Dy()))
	draw.Draw(flat, flat.Bounds(), image.NewUniform(image.White), image.Point{}, draw.Src)
	draw.Draw(flat, flat.Bounds(), src, bounds.Min, draw.Over)
	crop := cropPercent(flat, l, t, r, b)
	width, height := crop.Bounds().Dx(), crop.Bounds().Dy()
	if width < embeddedMinSidePx || height < embeddedMinSidePx {
		return fmt.Sprintf("REJECTED: crop is only %dx%d px; choose a larger region.", width, height), nil
	}
	if width*height > embeddedMaxPixels {
		return fmt.Sprintf("REJECTED: crop is %dx%d px, above the %d pixel budget; choose a smaller region.", width, height, embeddedMaxPixels), nil
	}
	format := strings.ToLower(strings.TrimSpace(stringValue(a["format"], "png")))
	format = strings.TrimPrefix(format, ".")
	if format == "" {
		format = "png"
	}
	ext := ".png"
	switch format {
	case "png":
		format, ext = "png", ".png"
	case "jpg", "jpeg":
		format, ext = "jpeg", ".jpg"
	default:
		return "REJECTED: format must be png or jpg.", nil
	}
	referenceSHA, err := hashFileBytes(h.reference)
	if err != nil {
		return "", err
	}
	var buffer bytes.Buffer
	if format == "png" {
		err = png.Encode(&buffer, crop)
	} else {
		err = jpeg.Encode(&buffer, crop, &jpeg.Options{Quality: 92})
	}
	if err != nil {
		return "", err
	}
	data := buffer.Bytes()
	sum := sha256.Sum256([]byte(fmt.Sprintf("%s|%s|%.3f,%.3f,%.3f,%.3f", referenceSHA, format, l, t, r, b)))
	opaque := "crop-" + hex.EncodeToString(sum[:])[:12] + ext
	rel := embeddedDirectory + "/" + opaque
	dir := filepath.Join(h.root, filepath.FromSlash(embeddedDirectory))
	if err = os.MkdirAll(dir, 0755); err != nil {
		return "", err
	}
	if err = cf.AtomicWrite(filepath.Join(dir, opaque), data, 0644); err != nil {
		return "", err
	}
	digest := sha256.Sum256(data)
	entry := map[string]any{
		"path":             rel,
		"sha256":           hex.EncodeToString(digest[:]),
		"bytes":            len(data),
		"width_px":         width,
		"height_px":        height,
		"bbox_pct":         []any{l, t, r, b},
		"format":           format,
		"source":           "reference_crop",
		"reference_sha256": referenceSHA,
	}
	if label := sanitizeAssetName(stringValue(a["name"], "")); label != "" {
		entry["name"] = label
	}
	h.registerEmbedded(entry)
	if err = h.writeEmbeddedManifest(nil); err != nil {
		return "", err
	}
	refW, refH := h.referenceMM()
	size := fmt.Sprintf("%dx%d px", width, height)
	if refW > 0 && refH > 0 {
		size += fmt.Sprintf(", about %.1fmm x %.1fmm at the original printed scale", refW*(r-l)/100, refH*(b-t)/100)
	}
	receipt := fmt.Sprintf("CROP OK: %s (%s).\nThis is a RASTER REGION of the reference, not a vector redraw. Embed it only for this local detail, keep the rest of the figure editable, and never stretch it over the whole figure.\n", rel, size)
	for _, snippet := range h.embedSnippets(rel, refW, refH, l, t, r, b) {
		receipt += snippet + "\n"
	}
	receipt += "The delivered figure will report contains_raster=true and list this asset in embedded_images; never describe such a figure as a pure vector redraw.\n"
	return receipt, nil
}

func sanitizeAssetName(name string) string {
	name = strings.TrimSpace(name)
	if name == "" {
		return ""
	}
	kept := make([]rune, 0, len(name))
	for _, r := range name {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', r == '-', r == '_', r == '.':
			kept = append(kept, r)
		case r == ' ':
			kept = append(kept, '-')
		}
		if len(kept) >= 48 {
			break
		}
	}
	return string(kept)
}

// embedSnippets returns copyable inclusion code for the active drawing mode.
func (h *Harness) embedSnippets(rel string, refW, refH, l, t, r, b float64) []string {
	option := "width=\\linewidth"
	if refW > 0 && refH > 0 {
		option = fmt.Sprintf("width=%.1fmm", refW*(r-l)/100)
	}
	latex := fmt.Sprintf("LaTeX: \\includegraphics[%s]{%s}", option, rel)
	luadraw := fmt.Sprintf("LuaDraw: g:Dimage(\"%s\", Z(x,y), {graphics_options=\"%s\"})", rel, option)
	asymptote := fmt.Sprintf("Asymptote: label(graphic(\"%s\",\"%s\"), (x,y));", rel, option)
	mode := stringValue(h.Options["drawing_mode"], "")
	switch mode {
	case "luadraw":
		return []string{luadraw, "Write the returned relative path exactly; it moves together with submitted.tex."}
	case "asymptote":
		return []string{asymptote, "Write the returned relative path exactly; it moves together with submitted.tex."}
	case "mixed":
		return []string{latex, luadraw, asymptote, "Use the snippet of the library you chose; write the returned relative path exactly."}
	}
	return []string{latex, "Write the returned relative path exactly; it moves together with submitted.tex."}
}

// rasterPolicy validates every image reference in the editable source and
// returns the crop assets it embeds.
func (h *Harness) rasterPolicy(code string) ([]map[string]any, error) {
	refs := render.ImageReferences(code)
	if len(refs) == 0 {
		return nil, nil
	}
	index := h.embeddedIndex()
	referenceBase := path.Base(filepath.ToSlash(h.reference))
	referenceStem := strings.TrimSuffix(referenceBase, path.Ext(referenceBase))
	used := []map[string]any{}
	seen := map[string]bool{}
	for _, ref := range refs {
		norm := strings.ReplaceAll(strings.TrimSpace(ref), "\\", "/")
		norm = strings.TrimPrefix(norm, "./")
		if norm == "" {
			continue
		}
		if strings.Contains(norm, "://") || path.IsAbs(norm) || filepath.IsAbs(norm) {
			return nil, fmt.Errorf("embedded images must use a workspace-relative path, got %q", ref)
		}
		if norm == ".." || strings.HasPrefix(norm, "../") || strings.Contains(norm, "/../") {
			return nil, fmt.Errorf("embedded images must stay inside the workspace, got %q", ref)
		}
		base := path.Base(norm)
		stem := strings.TrimSuffix(base, path.Ext(base))
		if base == referenceBase || stem == referenceStem || strings.HasPrefix(norm, "media/original") {
			return nil, fmt.Errorf("the reference bitmap itself cannot be embedded as the drawing (%q)", ref)
		}
		if _, ok := embeddedRasterExt[strings.ToLower(path.Ext(base))]; !ok {
			if path.Ext(base) == "" {
				return nil, fmt.Errorf("use the exact relative path returned by crop_image, got %q", ref)
			}
			// A non-raster include such as a vector PDF stays outside this policy.
			continue
		}
		entry, ok := index[base]
		if !ok {
			return nil, fmt.Errorf("only crop_image assets may be embedded; %q is not a registered crop of the reference (previews, copies and the original image are never permitted)", ref)
		}
		if dir := path.Dir(norm); dir != embeddedDirectory {
			return nil, fmt.Errorf("reference the crop as %s, not %q", stringValue(entry["path"], ""), ref)
		}
		data, err := os.ReadFile(filepath.Join(h.root, filepath.FromSlash(norm)))
		if err != nil {
			return nil, fmt.Errorf("embedded asset %q is missing: %v", ref, err)
		}
		digest := sha256.Sum256(data)
		if hex.EncodeToString(digest[:]) != stringValue(entry["sha256"], "") {
			return nil, fmt.Errorf("embedded asset %q no longer matches the crop recorded by crop_image", ref)
		}
		if !seen[base] {
			seen[base] = true
			used = append(used, entry)
		}
	}
	return used, nil
}

// deliveryEmbedded renders the restricted, relative-only view of embedded
// assets that is written to result.json and the workspace manifest.
func deliveryEmbedded(used []map[string]any) []any {
	items := []any{}
	for _, entry := range used {
		item := map[string]any{}
		for _, key := range []string{"path", "sha256", "bytes", "width_px", "height_px", "bbox_pct", "format", "name"} {
			if v, ok := entry[key]; ok {
				item[key] = v
			}
		}
		item["source"] = "reference_crop"
		items = append(items, item)
	}
	return items
}

func (h *Harness) containsRaster(code string) bool {
	used, err := h.rasterPolicy(code)
	return err == nil && len(used) > 0
}

// graphicsOptions adds graphicx so an embedded crop compiles in every mode.
func graphicsOptions(options map[string]any) map[string]any {
	clone := make(map[string]any, len(options)+1)
	for key, value := range options {
		clone[key] = value
	}
	preamble := stringValue(options["preamble"], "")
	if !strings.Contains(preamble, "graphicx") {
		clone["preamble"] = "\\usepackage{graphicx}\n" + preamble
	}
	return clone
}

func fileExists(name string) bool {
	info, err := os.Stat(name)
	return err == nil && !info.IsDir()
}
