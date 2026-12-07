package session

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"
	"testing"
)

// Regression for the round-budget reminder slot interacting with compaction.
//
// Run() remembers the round-budget reminder by slice INDEX (reminder). When
// compact() rebuilds s.Messages as saved[:2] + note + saved[tail:], that index
// is never revalidated: the rebuilt slice is at most ~11-14 entries long, so a
// reminder index captured in a longer pre-compaction session either panics
// (index out of range) or silently overwrites the compaction note / a kept
// tail message with the budget text.
//
// The scenario below is fully scripted: no model API is contacted.
//
// Timeline (tool_rounds_warn_ratio=0.1, max_tool_rounds=2):
//
//	round 1 (small tool result)  -> toolRounds=1, no compaction yet
//	loop top 2                   -> reminder := len(s.Messages) (=18), budget msg recorded
//	round 2 (200 KiB tool result)-> messages grow to 21
//	loop top 3                   -> compact() fires, rebuilds s.Messages to 11 entries
//	                                reminder block then writes s.Messages[18] -> panic
func TestRoundBudgetReminderSurvivesCompaction(t *testing.T) {
	tr, err := NewTranscript(filepath.Join(t.TempDir(), "session.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	messages := []Message{{"role": "system", "content": "sys"}, {"role": "user", "content": "task"}}
	for i := 0; i < 14; i++ {
		messages = append(messages, Message{"role": "user", "content": "history " + string(rune('a'+i))})
	}
	model := &scriptedCompleter{replies: []Message{
		{"role": "assistant", "content": "working", "tool_calls": []any{tc("c1", "work", map[string]any{})}},
		{"role": "assistant", "content": "working", "tool_calls": []any{tc("c2", "work", map[string]any{})}},
		{"role": "assistant", "content": "summary of the work so far"}, // compaction summary
		{"role": "assistant", "content": "done"},                       // post-compaction request (only reached if the bug is fixed)
	}}
	s := NewSession(&budgetToolset{}, model, tr, "sys", map[string]any{
		"context_limit":          40000,
		"max_tool_rounds":        2,
		"tool_rounds_warn_ratio": 0.1,
		"tool_rounds_grace":      20,
	}, messages)
	var panicked any
	var runErr error
	var result string
	func() {
		defer func() { panicked = recover() }()
		result, runErr = s.Run(context.Background(), "", nil)
	}()
	if panicked != nil {
		t.Fatalf("session.Run panicked when the round-budget reminder slot met a compacted message list (reminder index was captured before compaction): %v", panicked)
	}
	if runErr != nil || result != "text" {
		t.Fatalf("run failed: result=%q error=%v", result, runErr)
	}
	if s.Compactions == 0 {
		t.Fatalf("scenario did not reproduce: compaction never ran, so the reminder/compaction interaction was not exercised")
	}
}

// A stale reminder index can also remain in bounds after compaction. Checking
// only the slice bounds would silently replace a retained tool result.
func TestRoundBudgetReminderDoesNotOverwriteRetainedToolResult(t *testing.T) {
	calls := make([]any, 10)
	for i := range calls {
		calls[i] = tc(fmt.Sprintf("batch%d", i), "work", map[string]any{})
	}
	model := &scriptedCompleter{replies: []Message{
		{"role": "assistant", "content": "working", "tool_calls": []any{tc("first", "work", map[string]any{})}},
		{"role": "assistant", "content": "working", "tool_calls": calls},
		{"role": "assistant", "content": "summary"},
		{"role": "assistant", "content": "done"},
	}}
	s := NewSession(&budgetToolset{}, model, nil, "sys", map[string]any{
		"context_limit": 40000, "max_tool_rounds": 2, "tool_rounds_warn_ratio": 0.1,
	}, []Message{{"role": "system", "content": "sys"}, {"role": "user", "content": "task"},
		{"role": "user", "content": "history a"}, {"role": "user", "content": "history b"}})
	if _, err := s.Run(context.Background(), "", nil); err != nil {
		t.Fatal(err)
	}
	if s.Compactions == 0 || len(model.seen) != 4 {
		t.Fatalf("fixture did not reach compacted continuation: compactions=%d requests=%d", s.Compactions, len(model.seen))
	}
	seen := map[string]bool{}
	for _, message := range model.seen[len(model.seen)-1] {
		if message["role"] == "tool" {
			seen[fmt.Sprint(message["tool_call_id"])] = true
		}
	}
	for i := range calls {
		if !seen[fmt.Sprintf("batch%d", i)] {
			t.Fatalf("retained tool result batch%d was overwritten by a stale budget reminder", i)
		}
	}
}

// budgetToolset returns a small result on the first call and a large one on the
// second, so the context estimate only crosses the compaction threshold after
// the reminder index has been captured.
type budgetToolset struct {
	state map[string]any
	calls int
}

func (t *budgetToolset) Definitions() []map[string]any {
	return []map[string]any{{"type": "function", "function": map[string]any{"name": "work"}}}
}

func (t *budgetToolset) Execute(_ context.Context, _ string, _ map[string]any) (string, string, error) {
	t.calls++
	if t.calls < 2 {
		return "ok", "", nil
	}
	return strings.Repeat("x", 200<<10), "", nil
}

func (t *budgetToolset) Snapshot() map[string]any { return t.state }
