package documents

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// readFixture builds a real .tex source with a 7,028-character line (well past
// the 1,200-character snippet default and the core's 6,000-character read
// default) that ends in "@code{alignment}", plus a multi-line window whose text
// exceeds both defaults.
func readFixture(t *testing.T) (d *Docs, lines []string) {
	t.Helper()
	root := t.TempDir()
	longLine := strings.Repeat("x", 7000) + " @code{alignment} LINE2-TAIL"
	lines = []string{"head", longLine}
	for i := 0; i < 10; i++ {
		lines = append(lines, fmt.Sprintf("%02d-", i)+strings.Repeat(string(rune('a'+i)), 700))
	}
	lines = append(lines, "last-line-TAIL")
	body := strings.Join(lines, "\n") + "\n"
	if err := os.WriteFile(filepath.Join(root, "guide.tex"), []byte(body), 0600); err != nil {
		t.Fatal(err)
	}
	d, err := NewConfig(Config{
		Sources:  []Source{{ID: "fixture", Root: root, Extensions: []string{".tex"}}},
		CacheDir: t.TempDir(),
	})
	if err != nil {
		t.Fatal(err)
	}
	return d, lines
}

func readRangeArgs(start, end int) map[string]any {
	return map[string]any{"mode": "read", "doc": "guide.tex", "start_line": start, "end_line": end}
}

func TestExplicitLineReadReturnsWholeRequestedLines(t *testing.T) {
	d, lines := readFixture(t)
	ctx := context.Background()

	// A single source line far beyond both the snippet and default read budgets
	// must come back intact, including the tail after "@code{alignment}".
	response, err := d.execute(ctx, readRangeArgs(2, 2), "")
	if err != nil {
		t.Fatal(err)
	}
	if len(response.Results) != 1 {
		t.Fatalf("results=%d", len(response.Results))
	}
	result := response.Results[0]
	if result.Text != lines[1] {
		t.Fatalf("single line truncated: got %d runes, want %d; tail=%q", len([]rune(result.Text)), len([]rune(lines[1])), tailRunes(result.Text, 40))
	}
	if result.StartLine != 2 || result.EndLine != 2 || result.Truncated || response.Truncated {
		t.Fatalf("location/truncation: %#v truncated=%v", result, response.Truncated)
	}
	text, _, err := d.Execute(ctx, readRangeArgs(2, 2), "")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(text, "2: "+lines[1]) {
		t.Fatalf("formatted output lost line tail: %q", tailRunes(text, 120))
	}
	if strings.Contains(text, "内容已截断") || strings.Contains(text, "result snippet truncated") {
		t.Fatalf("ordinary explicit read was reported truncated: %q", tailRunes(text, 120))
	}

	// A gateway may fill every optional field with its zero default; that is not
	// an explicit budget and must still receive complete requested lines.
	filled := readRangeArgs(2, 2)
	filled["snippet_chars"], filled["max_chars"], filled["line_chars"] = 0, 0, 0
	response, err = d.execute(ctx, filled, "")
	if err != nil {
		t.Fatal(err)
	}
	if response.Results[0].Text != lines[1] || response.Truncated {
		t.Fatalf("default-filled zero budgets truncated: runes=%d truncated=%v", len([]rune(response.Results[0].Text)), response.Truncated)
	}

	// A requested multi-line window whose text exceeds the default snippet and
	// max_chars budgets must keep every numbered line.
	response, err = d.execute(ctx, readRangeArgs(1, len(lines)), "")
	if err != nil {
		t.Fatal(err)
	}
	if len(response.Results) != 1 {
		t.Fatalf("results=%d", len(response.Results))
	}
	result = response.Results[0]
	want := strings.Join(lines, "\n")
	if result.Text != want {
		t.Fatalf("multi-line window truncated: got %d runes, want %d; tail=%q", len([]rune(result.Text)), len([]rune(want)), tailRunes(result.Text, 40))
	}
	if result.StartLine != 1 || result.EndLine != len(lines) || result.Truncated || response.Truncated {
		t.Fatalf("location/truncation: start=%d end=%d truncated=%v", result.StartLine, result.EndLine, result.Truncated)
	}
	text, _, err = d.Execute(ctx, readRangeArgs(1, len(lines)), "")
	if err != nil {
		t.Fatal(err)
	}
	for i, line := range lines {
		numbered := fmt.Sprintf("%d: %s", i+1, line)
		if !strings.Contains(text, numbered) {
			t.Fatalf("missing numbered line %d", i+1)
		}
	}
	if strings.Contains(text, "内容已截断") {
		t.Fatal("complete multi-line read reported as truncated")
	}
}

func TestExplicitLineReadHonorsExplicitCharacterBudgets(t *testing.T) {
	d, lines := readFixture(t)
	ctx := context.Background()

	negative := readRangeArgs(2, 2)
	negative["max_chars"] = -1
	if _, err := d.execute(ctx, negative, ""); err == nil {
		t.Fatal("negative max_chars was silently replaced instead of rejected")
	}

	small := readRangeArgs(2, 2)
	small["max_chars"] = 1000
	response, err := d.execute(ctx, small, "")
	if err != nil {
		t.Fatal(err)
	}
	result := response.Results[0]
	if len([]rune(result.Text)) != 1000 || !result.Truncated || !response.Truncated {
		t.Fatalf("explicit max_chars not honored: runes=%d truncated=%v/%v", len([]rune(result.Text)), result.Truncated, response.Truncated)
	}
	if strings.Contains(result.Text, "LINE2-TAIL") {
		t.Fatal("explicit max_chars returned the whole long line")
	}
	text, _, err := d.Execute(ctx, small, "")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(text, "内容已截断；可用 read 继续精读。") || strings.Contains(text, "宿主默认读取上限") {
		t.Fatalf("explicit budget footer changed: %q", tailRunes(text, 160))
	}

	large := readRangeArgs(2, 2)
	large["max_chars"] = 20000
	response, err = d.execute(ctx, large, "")
	if err != nil {
		t.Fatal(err)
	}
	if response.Results[0].Text != lines[1] || response.Truncated {
		t.Fatalf("explicit larger max_chars was capped: runes=%d truncated=%v", len([]rune(response.Results[0].Text)), response.Truncated)
	}

	// Summary-only knobs must not accidentally restore the core's 6000-char
	// read cap: they do not constrain source read text in the pinned core.
	snippetOnly := readRangeArgs(2, 2)
	snippetOnly["snippet_chars"] = 256
	snippetOnly["line_chars"] = 1024
	response, err = d.execute(ctx, snippetOnly, "")
	if err != nil || response.Results[0].Text != lines[1] || response.Truncated {
		t.Fatalf("summary knobs affected explicit source read: %v", err)
	}
}

func TestExplicitLineReadCapIsEnforcedAndReported(t *testing.T) {
	root := t.TempDir()
	capLine := strings.Repeat("y", 70000) + " CAP-TAIL"
	if err := os.WriteFile(filepath.Join(root, "cap.tex"), []byte(capLine+"\n"), 0600); err != nil {
		t.Fatal(err)
	}
	d, err := NewConfig(Config{Sources: []Source{{ID: "fixture", Root: root, Extensions: []string{".tex"}}}, CacheDir: t.TempDir()})
	if err != nil {
		t.Fatal(err)
	}
	args := map[string]any{"mode": "read", "doc": "cap.tex", "start_line": 1, "end_line": 1}
	response, err := d.execute(context.Background(), args, "")
	if err != nil {
		t.Fatal(err)
	}
	result := response.Results[0]
	if len([]rune(result.Text)) != readRangeMaxChars {
		t.Fatalf("host cap not enforced by core: runes=%d want=%d", len([]rune(result.Text)), readRangeMaxChars)
	}
	if !result.Truncated || !response.Truncated || result.EndLine != 1 {
		t.Fatalf("over-cap read not marked truncated: %#v", result)
	}
	text, _, err := d.Execute(context.Background(), args, "")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"宿主默认读取上限", fmt.Sprint(readRangeMaxChars), "缩小 start_line/end_line"} {
		if !strings.Contains(text, want) {
			t.Fatalf("missing %q in %q", want, tailRunes(text, 160))
		}
	}
	if strings.Contains(text, "CAP-TAIL") {
		t.Fatal("over-cap output silently included the tail")
	}
}

func TestSearchSnippetBudgetsRemainIndependentOfReadRanges(t *testing.T) {
	_, lines := readFixture(t)
	body := lines[1] + "\nSEARCH-TAIL\n"
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "guide.tex"), []byte(body), 0600); err != nil {
		t.Fatal(err)
	}
	d, err := NewConfig(Config{Sources: []Source{{ID: "fixture", Root: root, Extensions: []string{".tex"}}}, CacheDir: t.TempDir()})
	if err != nil {
		t.Fatal(err)
	}
	response, err := d.execute(context.Background(), map[string]any{"mode": "search", "query": "LINE2-TAIL"}, "")
	if err != nil {
		t.Fatal(err)
	}
	if len(response.Results) == 0 {
		t.Fatal("search returned no result")
	}
	result := response.Results[0]
	if len([]rune(result.Text)) > 1200 {
		t.Fatalf("default search snippet budget changed: %d runes", len([]rune(result.Text)))
	}
	if !result.Truncated {
		t.Fatal("long search result not marked truncated")
	}
	text, _, err := d.Execute(context.Background(), map[string]any{"mode": "search", "query": "LINE2-TAIL"}, "")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(text, "内容已截断；可用 read 继续精读。") {
		t.Fatalf("search footer changed: %q", tailRunes(text, 120))
	}

	response, err = d.execute(context.Background(), map[string]any{"mode": "search", "query": "LINE2-TAIL", "snippet_chars": 300}, "")
	if err != nil {
		t.Fatal(err)
	}
	if got := len([]rune(response.Results[0].Text)); got > 300 {
		t.Fatalf("explicit search snippet budget ignored: %d runes", got)
	}
}

func TestExplicitLineReadScope(t *testing.T) {
	cases := []struct {
		name string
		args map[string]any
		want bool
	}{
		{"range", readRangeArgs(2, 2), true},
		{"start only", map[string]any{"mode": "read", "doc": "guide.tex", "start_line": 2}, true},
		{"end only", map[string]any{"mode": "read", "doc": "guide.tex", "end_line": 5}, true},
		{"float range", map[string]any{"mode": "read", "doc": "guide.tex", "start_line": float64(2), "end_line": float64(2)}, true},
		{"zero defaults", map[string]any{"mode": "read", "doc": "guide.tex", "start_line": 0, "end_line": 0}, false},
		{"search", map[string]any{"mode": "search", "query": "x", "start_line": 2}, false},
		{"explicit max", map[string]any{"mode": "read", "doc": "guide.tex", "start_line": 2, "max_chars": 100}, false},
		{"explicit snippet", map[string]any{"mode": "read", "doc": "guide.tex", "start_line": 2, "snippet_chars": 100}, true},
		{"explicit line", map[string]any{"mode": "read", "doc": "guide.tex", "start_line": 2, "line_chars": 100}, true},
		{"default-filled zeros", map[string]any{"mode": "read", "doc": "guide.tex", "start_line": 2, "end_line": 2, "max_chars": 0, "snippet_chars": 0, "line_chars": 0}, true},
		{"pdf doc", map[string]any{"mode": "read", "doc": "manual.pdf", "start_line": 2}, false},
		{"pdf page selector", map[string]any{"mode": "read", "doc": "manual.pdf#page=3", "start_line": 2}, false},
		{"pdf query", map[string]any{"mode": "read", "query": "manual.PDF", "start_line": 2}, false},
	}
	for _, tc := range cases {
		if got := explicitLineRead(tc.args); got != tc.want {
			t.Errorf("%s: got %v want %v", tc.name, got, tc.want)
		}
	}
}

func tailRunes(s string, n int) string {
	rs := []rune(s)
	if len(rs) <= n {
		return s
	}
	return string(rs[len(rs)-n:])
}
