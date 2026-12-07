package drawing

import (
	"context"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

func refLocations(refs []imageRef) []string {
	out := make([]string, 0, len(refs))
	for _, ref := range refs {
		out = append(out, ref.path+"@"+strconv.Itoa(ref.line))
	}
	return out
}

func assertRefLocations(t *testing.T, refs []imageRef, want ...string) {
	t.Helper()
	got := refLocations(refs)
	if len(got) != len(want) {
		t.Fatalf("refs = %v; want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("refs = %v; want %v", got, want)
		}
	}
}

func TestParseImageRefsInlineReferenceAndShortcutForms(t *testing.T) {
	md := strings.Join([]string{
		"# 第6章",
		"![inline](images/ch1/a.png)",
		"[url](images/ch1/b.jpg)",
		"![full][f1]",
		"![collapsed][]",
		"![shortcut]",
		"",
		"[f1]: images/ch1/full.png",
		"[collapsed]: images/ch1/collapsed.png \"标题\"",
		"[shortcut]: <images/ch1/shortcut.png>",
		"[doc]: chapter2.md",
		"![ext](https://example.com/images/ext.png)",
		"[doclink](chapter2.md)",
		"[![badge](images/ch1/nested.png)](https://example.com)",
	}, "\n")
	refs := parseImageRefs(md)
	assertRefLocations(t, refs,
		"images/ch1/a.png@1",
		"images/ch1/b.jpg@2",
		"images/ch1/full.png@3",
		"images/ch1/collapsed.png@4",
		"images/ch1/shortcut.png@5",
		"images/ch1/nested.png@13",
	)
}

func TestParseImageRefsHTMLQuotesAndMultiline(t *testing.T) {
	md := strings.Join([]string{
		`<img src="images/h1/double.png" alt="x">`,
		`<img src='images/h1/single.png'>`,
		`<img src=images/h1/unquoted.png>`,
		`<img`,
		`  class="figure"`,
		`  src="images/h1/multiline.png"`,
		`  alt="y">`,
		`<IMG SRC="images/h1/upper.png">`,
	}, "\n")
	refs := parseImageRefs(md)
	assertRefLocations(t, refs,
		"images/h1/double.png@0",
		"images/h1/single.png@1",
		"images/h1/unquoted.png@2",
		"images/h1/multiline.png@3",
		"images/h1/upper.png@7",
	)
}

func TestParseImageRefsSkipsFencesCommentsScriptStylePreAndCode(t *testing.T) {
	md := strings.Join([]string{
		"```md",
		"![fence](images/skip/fence.png)",
		"```",
		"<!-- ![comment](images/skip/comment.png) -->",
		"`![inline-code](images/skip/inline.png)`",
		`<script>document.write('<img src="images/skip/script.png">');</script>`,
		`<style>.a{background:url(images/skip/style.png)}</style>`,
		`<pre><img src="images/skip/pre.png"></pre>`,
		"![real](images/skip/real.png)",
	}, "\n")
	refs := parseImageRefs(md)
	assertRefLocations(t, refs, "images/skip/real.png@8")
}

func TestParseImageRefsDecodesEscapesAndNestedParens(t *testing.T) {
	md := strings.Join([]string{
		"![enc](images/enc/a%20b.png)",
		"![paren](images/enc/a(1).png)",
		`![title](images/enc/t.png "说明")`,
		"![angle](<images/enc/angle.png>)",
		`<img src="images/enc/amp&amp;x.png">`,
	}, "\n")
	refs := parseImageRefs(md)
	assertRefLocations(t, refs,
		"images/enc/a%20b.png@0",
		"images/enc/a(1).png@1",
		"images/enc/t.png@2",
		"images/enc/angle.png@3",
		"images/enc/amp&x.png@4",
	)
	if refs[0].decoded != "images/enc/a b.png" {
		t.Fatalf("decoded = %q", refs[0].decoded)
	}
	if refs[4].decoded != "images/enc/amp&x.png" {
		t.Fatalf("entity decode = %q", refs[4].decoded)
	}
}

func TestImageRefPositionMatching(t *testing.T) {
	refs := parseImageRefs("![a](images/a/x.png)\n![b](images/b/x.png)\n![c](images/c/only.jpg)")
	if got := imageRefPosition(refs, "images/b/x.png"); got != 1 {
		t.Fatalf("exact position = %d", got)
	}
	if got := imageRefPosition(refs, "x.png"); got != -1 {
		t.Fatalf("ambiguous basename position = %d", got)
	}
	if got := imageRefPosition(refs, "only.jpg"); got != 2 {
		t.Fatalf("basename position = %d", got)
	}
	if got := imageRefPosition(refs, "images/c/only.jpg"); got != 2 {
		t.Fatalf("full position = %d", got)
	}
	if got := imageRefPosition(refs, "images/missing.png"); got != -1 {
		t.Fatalf("missing position = %d", got)
	}
}

func TestImageContextFindsReferenceStyleNeighbours(t *testing.T) {
	md := strings.Join([]string{
		"前言",
		"![图6.8][prev]",
		"图6.8 说明",
		"![图6.9][cur]",
		"图6.9 说明",
		"![图6.10][next]",
		"图6.10",
		"",
		"[prev]: images/book/prev.png",
		"[cur]: images/book/cur.png",
		"[next]: images/book/next.png",
	}, "\n")
	h := testHarness(t, map[string]any{"current_img": "images/book/cur.png", "md_content": md})
	text, _, err := h.Execute(context.Background(), "image_context", map[string]any{"up": 4, "down": 4})
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"image 2 of 3", "images/book/prev.png", "images/book/cur.png", "images/book/next.png", "line 4", "图6.9 说明"} {
		if !strings.Contains(text, want) {
			t.Fatalf("missing %q:\n%s", want, text)
		}
	}
	if strings.Contains(text, "找不到") {
		t.Fatal(text)
	}
}

func TestImageContextFindsHTMLNeighboursAndBareName(t *testing.T) {
	md := strings.Join([]string{
		"<img",
		`  src="images/book/prev.png"`,
		`  alt="prev">`,
		"图6.8 说明",
		"<img src='images/book/cur.png'>",
		"图6.9 说明",
		"<img src=images/book/next.png>",
		"图6.10",
	}, "\n")
	h := testHarness(t, map[string]any{"current_img": "images/book/cur.png", "md_content": md})
	for _, args := range []map[string]any{{"image": "cur.png"}, {}} {
		text, _, err := h.Execute(context.Background(), "image_context", args)
		if err != nil {
			t.Fatal(err)
		}
		for _, want := range []string{"image 2 of 3", "images/book/prev.png", "images/book/cur.png", "images/book/next.png", "line 5", "图6.9 说明"} {
			if !strings.Contains(text, want) {
				t.Fatalf("args %v missing %q:\n%s", args, want, text)
			}
		}
		if strings.Contains(text, "找不到") {
			t.Fatal(text)
		}
	}
}

func TestImageContextIgnoresReferencesInCodeAndComments(t *testing.T) {
	md := strings.Join([]string{
		"```",
		"![fake](images/book/fake.png)",
		"```",
		"<!-- ![comment](images/book/comment.png) -->",
		"![real](images/book/real.png)",
		"[ext](https://example.com/images/ext.png)",
	}, "\n")
	h := testHarness(t, map[string]any{"current_img": "images/book/real.png", "md_content": md})
	text, _, err := h.Execute(context.Background(), "image_context", map[string]any{"up": 2, "down": 2})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(text, "image 1 of 1") {
		t.Fatalf("unexpected reference count:\n%s", text)
	}
	// The raw source lines stay in the context window, so only the reference
	// listings must be free of the masked pictures.
	for _, unwanted := range []string{"fake.png (line", "comment.png (line", "ext.png (line"} {
		if strings.Contains(text, unwanted) {
			t.Fatalf("masked reference %q leaked:\n%s", unwanted, text)
		}
	}
}

func TestImageContextMatchesURLEncodedReference(t *testing.T) {
	md := "![a](images/book/a%20b.png)\n![b](images/book/c.png)"
	h := testHarness(t, map[string]any{"current_img": "images/book/a b.png", "md_content": md})
	text, _, err := h.Execute(context.Background(), "image_context", map[string]any{"up": 1, "down": 1})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(text, "image 1 of 2") || strings.Contains(text, "找不到") {
		t.Fatalf("encoded reference not matched:\n%s", text)
	}
}

func TestImageContextFindsNeighbourFiguresOnDisk(t *testing.T) {
	dir := t.TempDir()
	images := filepath.Join(dir, "images")
	if err := os.MkdirAll(images, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"prev.png", "cur.png", "next.png"} {
		f, err := os.Create(filepath.Join(images, name))
		if err != nil {
			t.Fatal(err)
		}
		if err = png.Encode(f, image.NewNRGBA(image.Rect(0, 0, 16, 12))); err != nil {
			t.Fatal(err)
		}
		if err = f.Close(); err != nil {
			t.Fatal(err)
		}
	}
	md := strings.Join([]string{
		"# 6.9",
		"![图6.8][prev]",
		"![图6.9][cur]",
		"![图6.10][next]",
		"",
		"[prev]: images/prev.png",
		"[cur]: images/cur.png",
		"[next]: images/next.png",
	}, "\n")
	h, err := New(filepath.Join(dir, "work"), filepath.Join(images, "cur.png"), "", .17, time.Second, map[string]any{
		"current_img": "images/cur.png", "md_content": md,
		"images_dir": images, "image_source_dir": images, "image_markdown_dir": dir,
	})
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	text, _, err := h.Execute(ctx, "image_context", map[string]any{"up": 4, "down": 4})
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"image 2 of 3", "images/prev.png", "images/cur.png", "images/next.png", "line 3"} {
		if !strings.Contains(text, want) {
			t.Fatalf("missing %q:\n%s", want, text)
		}
	}
	if strings.Contains(text, "找不到") {
		t.Fatal(text)
	}
	for _, neighbour := range []string{"images/prev.png", "images/next.png"} {
		note, attached, err := h.Execute(ctx, "view_image", map[string]any{"path": neighbour})
		if err != nil || attached == "" || !strings.Contains(note, "(crop attached)") {
			t.Fatalf("view_image %s: %q %q %v", neighbour, note, attached, err)
		}
		if _, err = os.Stat(attached); err != nil {
			t.Fatal(err)
		}
	}
}
