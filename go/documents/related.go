package documents

import (
	"encoding/json"
	"fmt"
	"strings"
)

// relatedLocationRows reads optional response metadata so the host stays wire-
// compatible with older doc-library revisions that do not expose publications.
// Matching and access control are owned entirely by the core library.
func relatedLocationRows(result any) []string {
	data, err := json.Marshal(result)
	if err != nil {
		return nil
	}
	var metadata struct {
		Related []struct {
			Source    string      `json:"source"`
			Doc       string      `json:"doc"`
			Kind      string      `json:"kind"`
			Page      int         `json:"page"`
			StartLine int         `json:"start_line"`
			EndLine   int         `json:"end_line"`
			BBoxPct   *[4]float64 `json:"bbox_pct"`
			Method    string      `json:"method"`
		} `json:"related"`
	}
	if err := json.Unmarshal(data, &metadata); err != nil {
		return nil
	}
	var rows []string
	for _, location := range metadata.Related {
		if location.Doc == "" {
			continue
		}
		where := "关联: "
		if location.Source != "" {
			where += location.Source + " · "
		}
		where += location.Doc
		if location.Page > 0 {
			where += fmt.Sprintf(" · p.%d", location.Page)
		} else if location.StartLine > 0 {
			where += fmt.Sprintf(" · L%d–%d", location.StartLine, location.EndLine)
		}
		if location.Method != "" {
			where += " [" + location.Method + "]"
		}
		if location.BBoxPct != nil {
			b := *location.BBoxPct
			where += fmt.Sprintf("\nbbox_pct=[%.2f,%.2f,%.2f,%.2f]", b[0], b[1], b[2], b[3])
		}
		rows = append(rows, where)
	}
	return rows
}

func withRelatedLocations(where string, result any) string {
	rows := relatedLocationRows(result)
	if len(rows) == 0 {
		return where
	}
	return where + "\n" + strings.Join(rows, "\n")
}
