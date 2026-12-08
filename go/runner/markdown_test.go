package runner

import (
	"bytes"
	"context"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ai-npee/compare-figure/go/distribution"
	"github.com/ai-npee/compare-figure/go/luadraw"
)

func TestMarkdownImagePathsIncludesAllLocalReferences(t *testing.T) {
	md, images, root := writeMarkdownFixture(t, "![](images/book/target.png)\n[see](../shared%20image.png)\n![](other/sibling.png)\n![](missing.png)\n![](https://example.com/image.png)\n")
	local := filepath.Join(images, "target.png")
	outside := filepath.Join(root, "shared image.png")
	other := filepath.Join(filepath.Dir(md), "other", "sibling.png")
	if err := os.MkdirAll(filepath.Dir(other), 0755); err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{local, outside, other} {
		if err := os.WriteFile(p, []byte("fixture"), 0644); err != nil {
			t.Fatal(err)
		}
	}
	got, err := MarkdownImagePaths(md, images)
	if err != nil {
		t.Fatal(err)
	}
	for key, want := range map[string]string{"images/book/target.png": local, "../shared image.png": outside, "other/sibling.png": other} {
		if got[key] != want {
			t.Fatalf("%s=%v, want %s", key, got[key], want)
		}
	}
	if len(got) != 3 {
		t.Fatalf("unexpected local references: %v", got)
	}
}

func writeMarkdownFixture(t *testing.T, content string) (string, string, string) {
	t.Helper()
	root := t.TempDir()
	mdDir := filepath.Join(root, "book")
	images := filepath.Join(mdDir, "images", "book")
	if err := os.MkdirAll(images, 0o755); err != nil {
		t.Fatal(err)
	}
	md := filepath.Join(mdDir, "source.md")
	if err := os.WriteFile(md, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	return md, images, root
}

func TestResolveMarkdownPercentEscapedAngleReferenceAndContext(t *testing.T) {
	md, images, _ := writeMarkdownFixture(t, "before\n![](<images/book/图%20一.jpg> \"title\")\nafter\n")
	image := filepath.Join(images, "图 一.jpg")
	if err := os.WriteFile(image, []byte("image"), 0o644); err != nil {
		t.Fatal(err)
	}
	gotOriginal, gotRef, gotImages, gotContext, err := ResolveMarkdown(md, "images/book/图 一.jpg", "", "", "extra")
	if err != nil {
		t.Fatal(err)
	}
	if gotOriginal != image || gotRef != "images/book/图%20一.jpg" || gotImages != filepath.Join(filepath.Dir(md), "images") {
		t.Fatalf("unexpected resolution: original=%q ref=%q images=%q", gotOriginal, gotRef, gotImages)
	}
	if !strings.Contains(gotContext, "extra") || !strings.Contains(gotContext, "before") || !strings.Contains(gotContext, "after") {
		t.Fatalf("missing context: %q", gotContext)
	}
}

func TestResolveMarkdownDuplicateBasenameRequiresCompleteReference(t *testing.T) {
	root := t.TempDir()
	mdDir := filepath.Join(root, "book")
	for _, dir := range []string{filepath.Join(mdDir, "images", "a"), filepath.Join(mdDir, "images", "b")} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "图.jpg"), []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	md := filepath.Join(mdDir, "source.md")
	if err := os.WriteFile(md, []byte("![](images/a/图.jpg)\n![](images/b/图.jpg)\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, _, _, _, err := ResolveMarkdown(md, "图.jpg", "", "", ""); err == nil || !strings.Contains(err.Error(), "duplicate basename") {
		t.Fatalf("expected duplicate basename error, got %v", err)
	}
	original := filepath.Join(mdDir, "images", "b", "图.jpg")
	gotOriginal, gotRef, _, _, err := ResolveMarkdown(md, "", original, "", "")
	if err != nil || gotOriginal != original || gotRef != "images/b/图.jpg" {
		t.Fatalf("original matching failed: %q %q %v", gotOriginal, gotRef, err)
	}
}

func TestResolveMarkdownExternalSelectionAndAutoAmbiguity(t *testing.T) {
	md, images, _ := writeMarkdownFixture(t, "![](https://example.test/a.jpg)\n![](images/book/a.jpg)\n")
	if err := os.WriteFile(filepath.Join(images, "a.jpg"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, _, _, _, err := ResolveMarkdown(md, "https://example.test/a.jpg", "", "", ""); err == nil || !strings.Contains(err.Error(), "external URL") {
		t.Fatalf("expected external URL error, got %v", err)
	}
	if _, _, _, _, err := ResolveMarkdown(md, "", "", "", ""); err != nil {
		t.Fatalf("external image should be ignored for automatic local selection: %v", err)
	}
}

func TestResolveMarkdownDirectPassthroughWithoutSource(t *testing.T) {
	gotOriginal, gotRef, gotImages, gotContext, err := ResolveMarkdown("", "ref", "original", "images", "context")
	if err != nil || gotOriginal != "original" || gotRef != "ref" || gotImages != "images" || gotContext != "context" {
		t.Fatalf("unexpected passthrough: %q %q %q %q %v", gotOriginal, gotRef, gotImages, gotContext, err)
	}
}

func writeMarkdownTestPNG(t *testing.T, path string) {
	t.Helper()
	img := image.NewNRGBA(image.Rect(0, 0, 8, 6))
	for i := range img.Pix {
		img.Pix[i] = 255
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, buf.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestMarkdownReferenceAndHTMLImageExtraction(t *testing.T) {
	content := `# Figures
![inline](images/book/inline.png "title")
![full][fig-one]
![collapsed][]
![shortcut]
[plain](images/book/plain.jpg)
[chapter](chapter.md)
[![thumbnail][thumb]](images/book/full.png)
<img src="images/book/html.png" alt="x">
<img
  data-x="1"
  src="images/book/html-multi.png">
<IMG SRC='images/book/upper.png'>
<img src=images/book/bare.png>
<img src="images/book/entity&amp;name.png">
[fig-one]: images/book/ref-one.png "Title"
[shortcut]: images/book/shortcut.png
[thumb]: images/book/thumb.png
[collapsed]: images/book/collapsed.png
[chapter]: chapter.md
`
	refs, lines := parseMarkdownImages(content)
	if len(lines) != 21 {
		t.Fatalf("expected 21 source lines, got %d", len(lines))
	}
	want := []markdownImageRef{
		{raw: "images/book/inline.png", line: 1},
		{raw: "images/book/ref-one.png", line: 2},
		{raw: "images/book/collapsed.png", line: 3},
		{raw: "images/book/shortcut.png", line: 4},
		{raw: "images/book/plain.jpg", line: 5},
		{raw: "images/book/full.png", line: 7},
		{raw: "images/book/thumb.png", line: 7},
		{raw: "images/book/html.png", line: 8},
		{raw: "images/book/html-multi.png", line: 9},
		{raw: "images/book/upper.png", line: 12},
		{raw: "images/book/bare.png", line: 13},
		{raw: "images/book/entity&name.png", line: 14},
	}
	if len(refs) != len(want) {
		t.Fatalf("got %d references, want %d: %#v", len(refs), len(want), refs)
	}
	for i, ref := range refs {
		if ref.raw != want[i].raw || ref.line != want[i].line {
			t.Fatalf("reference %d = %q at line %d, want %q at line %d", i, ref.raw, ref.line, want[i].raw, want[i].line)
		}
	}
}

func TestMarkdownImageExtractionSkipsCodeCommentsAndScripts(t *testing.T) {
	content := "![ok](images/book/ok.png)\n" +
		"```\n![fenced](images/book/fenced.png)\n[fenced-ref]: images/book/fenced-ref.png\n```\n" +
		"inline `![span](images/book/span.png)` text\n" +
		"<!-- ![comment](images/book/comment.png) -->\n" +
		"<script>\nvar s = '<img src=\"images/book/script.png\">';\n</script>\n" +
		"<style>img { background: url(images/book/style.png) }</style>\n" +
		"![okref][ok]\n" +
		"[ok]: images/book/ok-ref.png\n" +
		"<pre><img src=\"images/book/pre.png\"></pre>\n" +
		"[pseudo](manual.md)\n" +
		"escaped \\[not](images/book/escaped.png)\n" +
		"[![nested](images/book/nested.png)](https://example.test/page)\n" +
		"![fencedref][fenced-ref]\n"
	refs, _ := parseMarkdownImages(content)
	want := []markdownImageRef{
		{raw: "images/book/ok.png", line: 0},
		{raw: "images/book/ok-ref.png", line: 11},
		{raw: "images/book/nested.png", line: 16},
	}
	if len(refs) != len(want) {
		t.Fatalf("got %d references, want %d: %#v", len(refs), len(want), refs)
	}
	for i, ref := range refs {
		if ref.raw != want[i].raw || ref.line != want[i].line {
			t.Fatalf("reference %d = %q at line %d, want %q at line %d", i, ref.raw, ref.line, want[i].raw, want[i].line)
		}
	}
}

func TestResolveMarkdownReferenceStyleSelectionAndContext(t *testing.T) {
	content := "intro paragraph\n\n![图 六][fig-six]\n\nmiddle paragraph\n\n![另一图][fig-other]\n\ntail paragraph\n\n" +
		"[fig-six]: images/book/图%20六.png \"图六\"\n[fig-other]: <images/book/other.png>\n"
	md, images, _ := writeMarkdownFixture(t, content)
	first := filepath.Join(images, "图 六.png")
	second := filepath.Join(images, "other.png")
	for _, path := range []string{first, second} {
		if err := os.WriteFile(path, []byte("image"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	gotOriginal, gotRef, gotImages, gotContext, err := ResolveMarkdown(md, "images/book/图 六.png", "", "", "")
	if err != nil {
		t.Fatal(err)
	}
	if gotOriginal != first || gotRef != "images/book/图%20六.png" || gotImages != filepath.Join(filepath.Dir(md), "images") {
		t.Fatalf("unexpected resolution: original=%q ref=%q images=%q", gotOriginal, gotRef, gotImages)
	}
	for _, want := range []string{"intro paragraph", "middle paragraph", "![图 六][fig-six]"} {
		if !strings.Contains(gotContext, want) {
			t.Fatalf("context %q is missing %q", gotContext, want)
		}
	}
	// A URL-encoded or bare basename reference must select the same picture.
	for _, ref := range []string{"图%20六.png", "图 六.png"} {
		if original, _, _, _, err := ResolveMarkdown(md, ref, "", "", ""); err != nil || original != first {
			t.Fatalf("image-ref %q resolved to %q with error %v, want %s", ref, original, err, first)
		}
	}
	if _, _, _, _, err := ResolveMarkdown(md, "", "", "", ""); err == nil || !strings.Contains(err.Error(), "contains 2 local images") {
		t.Fatalf("expected automatic selection to require image-ref, got %v", err)
	}
}

func TestResolveMarkdownHTMLImageSelectionAndContext(t *testing.T) {
	content := "<p>before</p>\n<img\n  alt=\"示意图\"\n  src=\"images/book/html%20figure.png\">\n<p>after</p>\n<img src=\"images/book/a&amp;b.png\">\n"
	md, images, _ := writeMarkdownFixture(t, content)
	first := filepath.Join(images, "html figure.png")
	second := filepath.Join(images, "a&b.png")
	for _, path := range []string{first, second} {
		if err := os.WriteFile(path, []byte("image"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	gotOriginal, gotRef, _, gotContext, err := ResolveMarkdown(md, "images/book/html figure.png", "", "", "")
	if err != nil {
		t.Fatal(err)
	}
	if gotOriginal != first || gotRef != "images/book/html%20figure.png" {
		t.Fatalf("unexpected HTML resolution: original=%q ref=%q", gotOriginal, gotRef)
	}
	if !strings.Contains(gotContext, "before") || !strings.Contains(gotContext, "after") || !strings.Contains(gotContext, "示意图") {
		t.Fatalf("HTML context is missing surrounding lines: %q", gotContext)
	}
	if original, _, _, _, err := ResolveMarkdown(md, "images/book/a&b.png", "", "", ""); err != nil || original != second {
		t.Fatalf("entity src resolved to %q with error %v, want %s", original, err, second)
	}
}

func TestResolveMarkdownRepeatedImageIsNotAmbiguous(t *testing.T) {
	md, images, _ := writeMarkdownFixture(t, "![one](images/book/same.png)\n![two](images/book/same.png)\n")
	image := filepath.Join(images, "same.png")
	if err := os.WriteFile(image, []byte("image"), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, ref := range []string{"images/book/same.png", ""} {
		original, _, _, _, err := ResolveMarkdown(md, ref, "", "", "")
		if err != nil || original != image {
			t.Fatalf("image-ref %q resolved to %q with error %v", ref, original, err)
		}
	}
	paths, err := MarkdownImagePaths(md, images)
	if err != nil {
		t.Fatal(err)
	}
	if len(paths) != 1 || paths["images/book/same.png"] != image {
		t.Fatalf("unexpected image reference map: %v", paths)
	}
}

func TestMarkdownImagePathsIncludesReferenceAndHTMLReferences(t *testing.T) {
	md, images, _ := writeMarkdownFixture(t, "![ref][a]\n<img src=\"images/book/b.png\">\n[a]: images/book/a.png\n")
	first := filepath.Join(images, "a.png")
	second := filepath.Join(images, "b.png")
	for _, path := range []string{first, second} {
		if err := os.WriteFile(path, []byte("image"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	paths, err := MarkdownImagePaths(md, images)
	if err != nil {
		t.Fatal(err)
	}
	if paths["images/book/a.png"] != first || paths["images/book/b.png"] != second {
		t.Fatalf("unexpected image reference map: %v", paths)
	}
}

func TestRunCheckAcceptsReferenceStyleAndHTMLMarkdownImages(t *testing.T) {
	resources, err := distribution.FindRoot("")
	if err != nil {
		t.Skip(err)
	}
	status, err := luadraw.Probe(context.Background(), filepath.Join(resources, "vendor", "luadraw-3.7", "luadraw"))
	if err != nil || !Bool(status, "ready", false) {
		t.Skip("no real LuaDraw compiler", err, status)
	}
	content := "# Book\n\n![图 五][fig-five]\n\n<img src=\"images/book/html-figure.png\" alt=\"HTML 图\">\n\n" +
		"[fig-five]: images/book/%E5%9B%BE%20%E4%BA%94.png \"图五\"\n"
	md, images, _ := writeMarkdownFixture(t, content)
	writeMarkdownTestPNG(t, filepath.Join(images, "图 五.png"))
	writeMarkdownTestPNG(t, filepath.Join(images, "html-figure.png"))
	for _, ref := range []string{"images/book/图 五.png", "images/book/html-figure.png"} {
		out := filepath.Join(t.TempDir(), "run")
		result, err := Run(context.Background(), Options{SourceMD: md, ImageRef: ref, Config: "none", ResourceRoot: resources, Out: out, Check: true})
		if err != nil {
			t.Fatalf("image-ref %q: %v", ref, err)
		}
		if result["ok"] != true || result["check"] != true || result["api_contacted"] != false {
			t.Fatalf("image-ref %q returned %v", ref, result)
		}
		if _, err := os.Stat(out); !os.IsNotExist(err) {
			t.Fatalf("image-ref %q: check must not create the output directory (stat error %v)", ref, err)
		}
	}
}

func TestRunCheckRejectsFencedCommentedAndScriptMarkdownImages(t *testing.T) {
	resources, err := distribution.FindRoot("")
	if err != nil {
		t.Skip(err)
	}
	content := "```\n![fenced](images/book/hidden.png)\n```\n" +
		"<!-- ![comment](images/book/hidden.png) -->\n" +
		"`![span](images/book/hidden.png)`\n" +
		"<script>var s = '<img src=\"images/book/hidden.png\">';</script>\n" +
		"<img alt=\"not an image source\" src=\"images/book/hidden.png\" hidden>\n"
	md, images, _ := writeMarkdownFixture(t, content)
	hidden := filepath.Join(images, "hidden.png")
	writeMarkdownTestPNG(t, hidden)
	// The last real <img> tag is still a valid reference, so first prove the
	// ignored forms alone do not resolve, using a document without it.
	ignored := strings.SplitN(content, "<img alt=", 2)[0]
	mdOnly, _, _ := writeMarkdownFixture(t, ignored)
	if _, _, _, _, err := ResolveMarkdown(mdOnly, "images/book/hidden.png", "", "", ""); err == nil || !strings.Contains(err.Error(), "was not found as a local Markdown image") {
		t.Fatalf("fenced/commented/script image must not resolve, got %v", err)
	}
	out := filepath.Join(t.TempDir(), "run")
	if _, err := Run(context.Background(), Options{SourceMD: mdOnly, ImageRef: "images/book/hidden.png", Config: "none", ResourceRoot: resources, Out: out, Check: true}); err == nil || !strings.Contains(err.Error(), "was not found as a local Markdown image") {
		t.Fatalf("precheck must reject an image hidden by code or comments, got %v", err)
	}
	if _, err := os.Stat(out); !os.IsNotExist(err) {
		t.Fatalf("failed precheck must not create the output directory (stat error %v)", err)
	}
	// The genuine <img> in the full document still resolves.
	if _, _, _, _, err := ResolveMarkdown(md, "images/book/hidden.png", "", "", ""); err != nil {
		t.Fatalf("visible HTML image must resolve: %v", err)
	}
}
