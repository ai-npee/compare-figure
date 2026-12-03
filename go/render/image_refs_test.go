package render

import (
	"context"
	"image"
	"image/color"
	"image/png"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestImageReferences(t *testing.T) {
	code := `
\includegraphics[width=20mm]{media/embedded/crop-aaaa.png}
\includegraphics*{media/embedded/crop-bbbb.jpg}
g:Dimage("media/embedded/crop-cccc.png", Z(0,0), {graphics_options="width=1cm"})
g:Dmapimage('media/embedded/crop-dddd.png', {Z(0,0),Z(1,0),Z(0,1)})
label(graphic("media/embedded/crop-eeee.png","width=1cm"), (0,0));
\includegraphics{media/embedded/crop-aaaa.png?raw=1}
`
	got := ImageReferences(code)
	want := []string{
		"media/embedded/crop-aaaa.png",
		"media/embedded/crop-bbbb.jpg",
		"media/embedded/crop-cccc.png",
		"media/embedded/crop-dddd.png",
		"media/embedded/crop-eeee.png",
	}
	if len(got) != len(want) {
		t.Fatalf("got %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("got %v, want %v", got, want)
		}
	}
	if refs := ImageReferences(`\draw (0,0)--(1,1);`); len(refs) != 0 {
		t.Fatalf("vector-only source must have no image references: %v", refs)
	}
}

func TestSelfContainedTeXAddsGraphicxForEmbeddedImages(t *testing.T) {
	body := `\begin{tikzpicture}\node{\includegraphics[width=20mm]{media/embedded/crop-aaaa.png}};\end{tikzpicture}`
	tex := SelfContainedTeX(body, nil, true, "latex")
	if !strings.Contains(tex, `\usepackage{graphicx}`) {
		t.Fatalf("native TeX delivery must load graphicx:\n%s", tex)
	}
	if !strings.Contains(tex, "media/embedded/crop-aaaa.png") {
		t.Fatalf("native TeX delivery must keep the relative asset reference:\n%s", tex)
	}
	// A caller preamble may already request graphicx; the wrapped delivery
	// document must still contain exactly one graphicx line.
	merged := SelfContainedTeX(body, graphicsOptions(body, map[string]any{"preamble": "\\usepackage{graphicx}\n\\usepackage{amsmath}\n"}), true, "latex")
	if strings.Count(merged, `\usepackage{graphicx}`) != 1 {
		t.Fatalf("wrapped delivery must not duplicate graphicx:\n%s", merged)
	}
	if !strings.Contains(merged, `\usepackage{amsmath}`) {
		t.Fatalf("wrapped delivery must keep the caller preamble:\n%s", merged)
	}
	lua := "local ld=luadraw\nlocal g=ld.graph:new{}\ng:Dimage(\"media/embedded/crop-aaaa.png\", Z(0,0))\ng:Show()\n"
	luadrawTeX := SelfContainedTeX(lua, graphicsOptions(lua, map[string]any{}), false, "luadraw")
	if !strings.Contains(luadrawTeX, `\usepackage{graphicx}`) || !strings.Contains(luadrawTeX, "media/embedded/crop-aaaa.png") {
		t.Fatalf("LuaDraw delivery must load graphicx and keep the reference:\n%s", luadrawTeX)
	}
	plain := graphicsOptions(lua, map[string]any{"preamble": "\\usepackage{graphicx}\n\\usepackage{amsmath}\n"})
	if strings.Count(plain["preamble"].(string), "graphicx") != 1 {
		t.Fatalf("graphicx must not be added twice: %v", plain["preamble"])
	}
}

// TestEmbeddedImageCompilesAndReachesThePDF guards against LaTeX's silent
// draft fallback: a missing asset must never look like a successful figure.
func TestEmbeddedImageCompilesAndReachesThePDF(t *testing.T) {
	if _, err := exec.LookPath("lualatex"); err != nil {
		t.Skip("lualatex unavailable")
	}
	dir := t.TempDir()
	assetDir := filepath.Join(dir, "media", "embedded")
	if err := os.MkdirAll(assetDir, 0755); err != nil {
		t.Fatal(err)
	}
	f, err := os.Create(filepath.Join(assetDir, "crop-aaaa.png"))
	if err != nil {
		t.Fatal(err)
	}
	im := image.NewNRGBA(image.Rect(0, 0, 24, 18))
	for y := 0; y < 18; y++ {
		for x := 0; x < 24; x++ {
			im.Set(x, y, color.RGBA{R: 200, G: 40, B: 40, A: 255})
		}
	}
	if err = png.Encode(f, im); err != nil {
		t.Fatal(err)
	}
	if err = f.Close(); err != nil {
		t.Fatal(err)
	}
	source := filepath.Join(dir, "figure.tex")
	body := "\\begin{tikzpicture}\n\\draw[thick] (0,0) rectangle (4,3);\n\\node at (2,1.5) {\\includegraphics[width=20mm]{media/embedded/crop-aaaa.png}};\n\\end{tikzpicture}\n"
	if err = os.WriteFile(source, []byte(body), 0644); err != nil {
		t.Fatal(err)
	}
	result, err := Compile(context.Background(), source, dir, map[string]any{"drawing_mode": "latex", "output_name": "embedded"})
	if err != nil || result["ok"] != true {
		t.Fatalf("compile: %v %#v", err, result)
	}
	if _, err = exec.LookPath("pdfimages"); err != nil {
		t.Log("pdfimages unavailable: raster inclusion verified by the compile only")
		return
	}
	out, err := exec.Command("pdfimages", "-list", result["pdf"].(string)).CombinedOutput()
	if err != nil {
		t.Fatalf("pdfimages: %v: %s", err, out)
	}
	if strings.Count(strings.TrimSpace(string(out)), "\n") < 2 {
		t.Fatalf("embedded crop is missing from the PDF:\n%s", out)
	}
}
