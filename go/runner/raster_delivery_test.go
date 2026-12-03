package runner

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync/atomic"
	"testing"
)

// scriptedModel answers with a fixed tool call per round so the automatic
// runner can be exercised without any real model request. It records every
// request body, because the tool schema and system prompt sent on the wire are
// the boundary the model actually sees.
func scriptedModel(t *testing.T, script func(round int, body string) Object) (string, *[]string) {
	t.Helper()
	bodies := &[]string{}
	round := &atomic.Int64{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, err := io.ReadAll(r.Body)
		if err != nil {
			t.Error(err)
		}
		*bodies = append(*bodies, string(raw))
		current := int(round.Add(1))
		w.Header().Set("Content-Type", "application/json")
		message := Object{"role": "assistant", "content": "I have finished explaining the figure."}
		finish := "stop"
		if call := script(current, string(raw)); call != nil {
			message["tool_calls"] = []any{call}
			finish = "tool_calls"
		}
		_ = json.NewEncoder(w).Encode(Object{"choices": []any{Object{"message": message, "finish_reason": finish}}, "usage": Object{"prompt_tokens": 200, "completion_tokens": 50}})
	}))
	t.Cleanup(server.Close)
	return server.URL + "/v1", bodies
}

func toolCall(t *testing.T, id, name string, args Object) Object {
	t.Helper()
	data, err := json.Marshal(args)
	if err != nil {
		t.Fatal(err)
	}
	return Object{"id": id, "type": "function", "function": Object{"name": name, "arguments": string(data)}}
}

// TestAutomaticRunnerAdvertisesCropImageWithRasterPolicy checks the automatic
// wire contract: the model is offered crop_image with the four percentage
// bounds and a system prompt that keeps vector drawing the default.
func TestAutomaticRunnerAdvertisesCropImageWithRasterPolicy(t *testing.T) {
	resources, reference := realFixture(t)
	endpoint, bodies := scriptedModel(t, func(round int, body string) Object { return nil })
	opts := runnerOptions(t, resources, reference, endpoint)
	opts.DrawingMode = "latex"
	t.Setenv("COMPARE_FIGURE_TEST_KEY", "fake-key-never-export")
	result, err := Run(context.Background(), opts)
	if err != nil {
		t.Fatal(err)
	}
	if Bool(result, "submitted", true) {
		t.Fatal("a model that never submits must not be reported as submitted")
	}
	if len(*bodies) == 0 {
		t.Fatal("the automatic runner sent no model request")
	}
	first := (*bodies)[0]
	for _, want := range []string{`"name":"crop_image"`, `"left"`, `"top"`, `"right"`, `"bottom"`, "media/embedded", "contains_raster", "embedded_images", "not a pure vector redraw", "crop_image"} {
		if !strings.Contains(first, want) {
			t.Errorf("automatic request missing %q", want)
		}
	}
	// The tool must not be offered as a way to hand over the whole figure.
	if strings.Contains(first, "embed the reference bitmap as the drawing") {
		t.Error("automatic request must never allow the reference bitmap as the drawing")
	}
}

// TestAutomaticRunnerCropsEmbedsAndDeliversRasterMetadata drives the whole
// automatic lifecycle with a scripted model: crop_image, embed the returned
// relative path, compile, compare, submit, deliver.
func TestAutomaticRunnerCropsEmbedsAndDeliversRasterMetadata(t *testing.T) {
	resources, reference := realFixture(t)
	embedded := regexp.MustCompile(`media/embedded/crop-[0-9a-f]+\.png`)
	endpoint, bodies := scriptedModel(t, func(round int, body string) Object {
		switch round {
		case 1:
			return toolCall(t, "crop", "crop_image", Object{"left": 25.0, "top": 25.0, "right": 75.0, "bottom": 75.0, "name": "scan detail"})
		case 2:
			match := embedded.FindString(body)
			if match == "" {
				t.Errorf("crop_image returned no embedded path to the model")
				return nil
			}
			body := "\\begin{tikzpicture}\n\\draw[thick] (0,0) rectangle (4,3);\n\\node at (2,1.5) {\\includegraphics[width=30mm]{" + match + "}};\n\\end{tikzpicture}\n"
			return toolCall(t, "write", "write_file", Object{"path": "figure.tex", "content": body})
		case 3:
			return toolCall(t, "compile", "compile", Object{"path": "figure.tex"})
		case 4:
			return toolCall(t, "compare", "compare_figure", Object{"detail": "gray"})
		case 5:
			return toolCall(t, "submit", "submit", Object{"path": "figure.tex"})
		}
		return nil
	})
	opts := runnerOptions(t, resources, reference, endpoint)
	opts.DrawingMode = "latex"
	// The acceptance gates are not what this test measures; keep them open so a
	// single scripted submit is accepted.
	threshold, scale := 0.5, -1.0
	opts.PassThreshold, opts.MaxScaleDev = &threshold, &scale
	t.Setenv("COMPARE_FIGURE_TEST_KEY", "fake-key-never-export")
	result, err := Run(context.Background(), opts)
	if err != nil {
		t.Fatal(err)
	}
	if !Bool(result, "ok", false) || !Bool(result, "submitted", false) {
		t.Fatalf("automatic run did not deliver: %v", result)
	}
	if !Bool(result, "contains_raster", false) {
		t.Error("delivered result must report contains_raster=true")
	}
	images, ok := result["embedded_images"].([]any)
	if !ok || len(images) != 1 {
		t.Fatalf("embedded_images = %v", result["embedded_images"])
	}
	entry := images[0].(map[string]any)
	path := Str(entry, "path", "")
	if !embedded.MatchString(path) || filepath.IsAbs(path) || strings.Contains(path, "..") {
		t.Errorf("delivered asset path is not a restricted relative path: %q", path)
	}
	for _, key := range []string{"sha256", "bytes", "width_px", "height_px", "bbox_pct", "format"} {
		if _, ok := entry[key]; !ok {
			t.Errorf("embedded_images entry missing %q: %v", key, entry)
		}
	}
	if Str(entry, "source", "") != "reference_crop" {
		t.Errorf("embedded_images source = %q", Str(entry, "source", ""))
	}
	warnings := fmt.Sprint(result["warnings"])
	if !strings.Contains(warnings, "not a pure vector redraw") {
		t.Errorf("delivery warnings must disclose the raster: %v", warnings)
	}
	root, err := filepath.Abs(opts.Out)
	if err != nil {
		t.Fatal(err)
	}
	// result.json is the artifact other components read; both fields must be
	// there with the same values, and embedded_images must stay an array.
	raw, err := os.ReadFile(filepath.Join(root, "result.json"))
	if err != nil {
		t.Fatal(err)
	}
	stored, err := readObject(filepath.Join(root, "result.json"))
	if err != nil {
		t.Fatal(err)
	}
	if !Bool(stored, "contains_raster", false) {
		t.Error("result.json lost contains_raster")
	}
	if items, ok := stored["embedded_images"].([]any); !ok || len(items) != 1 {
		t.Errorf("result.json embedded_images = %v", stored["embedded_images"])
	}
	if !bytes.Contains(raw, []byte(`"embedded_images"`)) {
		t.Error("result.json must always carry embedded_images")
	}
	tex, err := os.ReadFile(filepath.Join(root, "submitted.tex"))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(tex, []byte("graphicx")) || !bytes.Contains(tex, []byte(path)) {
		t.Error("submitted.tex must carry graphicx and the relative asset path")
	}
	if bytes.Contains(tex, []byte(root)) {
		t.Error("submitted.tex must not hard-code the run root")
	}
	if _, err = os.Stat(filepath.Join(root, filepath.FromSlash(path))); err != nil {
		t.Errorf("delivered asset is missing: %v", err)
	}
	manifest, err := readObject(filepath.Join(root, "media", "embedded", "manifest.json"))
	if err != nil {
		t.Fatal(err)
	}
	if Str(manifest, "version", "") != "compare-figure-embedded/1" {
		t.Errorf("manifest version = %q", Str(manifest, "version", ""))
	}
	accepted, ok := manifest["accepted"].([]any)
	if !ok || len(accepted) != 1 || fmt.Sprint(accepted[0]) != path {
		t.Errorf("manifest accepted = %v, want [%q]", manifest["accepted"], path)
	}
	if len(*bodies) < 5 {
		t.Errorf("expected the full scripted lifecycle, got %d requests", len(*bodies))
	}
}

// TestAutomaticRunnerRejectsReferenceBitmapEmbedding proves the automatic path
// refuses to let the model embed the reference copy itself, and tells it to
// use crop_image instead.
func TestAutomaticRunnerRejectsReferenceBitmapEmbedding(t *testing.T) {
	resources, reference := realFixture(t)
	endpoint, _ := scriptedModel(t, func(round int, body string) Object {
		switch round {
		case 1:
			content := "\\begin{tikzpicture}\n\\node at (2,1.5) {\\includegraphics[width=40mm]{media/original.png}};\n\\end{tikzpicture}\n"
			return toolCall(t, "write", "write_file", Object{"path": "figure.tex", "content": content})
		case 2:
			return toolCall(t, "compile", "compile", Object{"path": "figure.tex"})
		}
		return nil
	})
	opts := runnerOptions(t, resources, reference, endpoint)
	opts.DrawingMode = "latex"
	t.Setenv("COMPARE_FIGURE_TEST_KEY", "fake-key-never-export")
	result, err := Run(context.Background(), opts)
	if err != nil {
		t.Fatal(err)
	}
	if Bool(result, "submitted", false) {
		t.Fatal("a figure that embeds the reference bitmap must never be accepted")
	}
	root := Str(result, "out_dir", "")
	transcript, err := os.ReadFile(filepath.Join(root, "session.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	text := string(transcript)
	for _, want := range []string{"REJECTED", "reference bitmap itself", "crop_image"} {
		if !strings.Contains(text, want) {
			t.Errorf("transcript must show the rejection (%q)", want)
		}
	}
	if _, err = os.Stat(filepath.Join(root, "submitted.pdf")); err == nil {
		t.Error("a rejected embedding must not produce a delivered PDF")
	}
}
