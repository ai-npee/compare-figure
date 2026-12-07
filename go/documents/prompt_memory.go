package documents

import (
	"context"
	"fmt"
	"strings"

	"doc-library/pkg/doclibrary"
)

// BalancedFrequentSnippet is passive opening-prompt material. It interleaves
// each configured source's own frequency ranking without changing the shared
// library's global frequent query, counters, cache or search ordering. Sources
// without recorded entries contribute nothing; no reference is invented.
func (d *Docs) BalancedFrequentSnippet(ctx context.Context, limit, lineChars, maxChars int) (string, error) {
	if d.library == nil {
		return "", nil
	}
	if len(d.sourceIDs) <= 1 {
		return d.FrequentSnippet(ctx, limit, lineChars, maxChars)
	}
	if limit <= 0 {
		limit = 8
	}
	limit = min(limit, 8)
	if lineChars <= 0 {
		lineChars = 1024
	}
	lineChars = min(lineChars, 1024)
	if maxChars <= 0 {
		maxChars = 4096
	}
	maxChars = min(maxChars, 4096)
	bySource := make([][]doclibrary.Result, 0, len(d.sourceIDs))
	for _, source := range d.sourceIDs {
		response, err := d.library.Execute(ctx, Request{Mode: "frequent", Source: source, Passive: true, Limit: limit, LineChars: lineChars, MaxChars: maxChars})
		if err != nil {
			return "", err
		}
		bySource = append(bySource, response.Results)
	}
	selected := make([]doclibrary.Result, 0, limit)
	for index := 0; len(selected) < limit; index++ {
		added := false
		for _, source := range bySource {
			if index >= len(source) {
				continue
			}
			selected = append(selected, source[index])
			added = true
			if len(selected) == limit {
				break
			}
		}
		if !added {
			break
		}
	}
	var rows []string
	used := 0
	for _, result := range selected {
		location := result.Source + " · " + result.Doc
		if result.Page > 0 {
			location += fmt.Sprintf(" · p.%d", result.Page)
		} else if result.StartLine > 0 {
			location += fmt.Sprintf(" · L%d–%d", result.StartLine, result.EndLine)
		}
		row := fmt.Sprintf("[%s] %s hits=%d %s", prefix(result.EntryID, 12), location, result.Hits, strings.Join(strings.Fields(result.Text), " "))
		separator := 0
		if len(rows) > 0 {
			separator = 1
		}
		remaining := maxChars - used - separator
		if remaining <= 0 {
			break
		}
		// Reserve space for the other selected sources when the total budget is
		// small, rather than allowing the first long paragraph to consume it all.
		share := max(1, remaining/(len(selected)-len(rows)))
		row = fit(row, min(lineChars, share))
		rows = append(rows, row)
		used += len([]rune(row)) + separator
	}
	return strings.Join(rows, "\n"), nil
}
