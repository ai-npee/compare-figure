package runner

import (
	"github.com/ai-npee/compare-figure/go/documents"
	"context"
	"strings"
)

// documentationMemory is optional reference material, added only to a fresh
// task's opening context; it never changes the input fingerprint or resume log.
func documentationMemory(ctx context.Context, config, options Object) (string, error) {
	memory := Obj(Obj(config, "docs"), "frequent")
	if !Bool(memory, "prompt_enabled", true) {
		return "", nil
	}
	maxChars := min(4096, max(0, int(Num(memory, "prompt_max_chars", 4096))))
	lines := min(8, max(0, int(Num(memory, "prompt_lines", 8))))
	lineChars := min(1024, max(16, int(Num(memory, "line_chars", 1024))))
	if maxChars == 0 || lines == 0 {
		return "", nil
	}
	output, err := documents.OutputFromOptions(options)
	if err != nil {
		return "", err
	}
	docs, err := documents.NewWithOutput(Str(options, "resource_root", ""), Str(options, "doc_cache_dir", ""), Str(options, "drawing_mode", "luadraw"), output)
	if err != nil {
		return "", err
	}
	var text string
	if Str(options, "drawing_mode", "luadraw") == "mixed" {
		text, err = docs.BalancedFrequentSnippet(ctx, lines, lineChars, maxChars)
	} else {
		text, err = docs.FrequentSnippet(ctx, lines, lineChars, maxChars)
	}
	if err != nil {
		return "", err
	}
	return boundedDocumentationMemory(text, lines, lineChars, maxChars), nil
}

func boundedDocumentationMemory(text string, lines, lineChars, maxChars int) string {
	if strings.TrimSpace(text) == "" || lines <= 0 || lineChars <= 0 || maxChars <= 0 {
		return ""
	}
	var result []string
	remaining := maxChars
	for _, line := range strings.Split(text, "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		if len(result) >= lines || remaining <= 0 {
			break
		}
		chars := []rune(line)
		limit := min(lineChars, remaining)
		if len(chars) > limit {
			chars = chars[:limit]
		}
		result = append(result, string(chars))
		remaining -= len(chars) + 1
	}
	return strings.Join(result, "\n")
}

// configureDocumentationOutput forwards startup settings without manufacturing
// optional false values, so the source configuration still supplies defaults.
func configureDocumentationOutput(config, options Object) error {
	if output, exists := Obj(config, "docs")["output"]; exists {
		options["doc_output"] = output
	}
	_, err := documents.OutputFromOptions(options)
	return err
}
