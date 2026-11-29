package documents

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestRelatedLocationPresentation(t *testing.T) {
	var result map[string]any
	if err := json.Unmarshal([]byte(`{"text":"one body","related":[{"source":"s","doc":"book.pdf","kind":"pdf","page":12,"method":"text_match"},{"source":"s","doc":"src/chapter.tex","kind":"source","start_line":20,"end_line":50,"method":"text_match"}]}`), &result); err != nil {
		t.Fatal(err)
	}
	got := withRelatedLocations("s · primary", result)
	for _, want := range []string{"s · primary", "s · book.pdf · p.12 [text_match]", "s · src/chapter.tex · L20–50 [text_match]"} {
		if !strings.Contains(got, want) {
			t.Fatalf("missing %q: %s", want, got)
		}
	}
	if strings.Contains(got, "one body") || strings.Contains(got, "bbox") {
		t.Fatal(got)
	}
	if got := withRelatedLocations("unchanged", map[string]any{"text": "body"}); got != "unchanged" {
		t.Fatal(got)
	}
}

func TestRelatedLocationOptionalBBox(t *testing.T) {
	result := map[string]any{"related": []any{map[string]any{"doc": "book.pdf", "page": 3, "bbox_pct": []float64{1, 2, 80, 90}, "method": "text_match"}}}
	got := withRelatedLocations("primary", result)
	if !strings.Contains(got, "bbox_pct=[1.00,2.00,80.00,90.00]") {
		t.Fatal(got)
	}
}
