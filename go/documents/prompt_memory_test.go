package documents_test

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ai-npee/compare-figure/go/documents"
)

func TestBalancedOpeningFrequencyIncludesBothSourcesAndRemainsPassive(t *testing.T) {
	ctx := context.Background()
	lua, asy, cache := t.TempDir(), t.TempDir(), t.TempDir()
	if err := os.WriteFile(filepath.Join(lua, "lua.tex"), []byte("LuaDraw recorded geometry example.\n"), 0600); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 8; i++ {
		if err := os.WriteFile(filepath.Join(asy, fmt.Sprintf("asy%d.tex", i)), []byte(fmt.Sprintf("Asymptote geometry example %d.\n", i)), 0600); err != nil {
			t.Fatal(err)
		}
	}
	sources := []documents.Source{{ID: "luadraw", Root: lua}, {ID: "asymptote", Root: asy}}
	d, err := documents.NewConfig(documents.Config{Sources: sources, CacheDir: cache})
	if err != nil {
		t.Fatal(err)
	}
	read := func(source, doc string) {
		t.Helper()
		if _, _, err := d.Execute(ctx, map[string]any{"mode": "read", "source": source, "doc": doc, "start_line": 1, "end_line": 1}, ""); err != nil {
			t.Fatal(err)
		}
	}
	read("luadraw", "lua.tex")
	for i := 0; i < 8; i++ {
		for n := 0; n < 2; n++ {
			read("asymptote", fmt.Sprintf("asy%d.tex", i))
		}
	}
	before, err := d.FrequentSnippet(ctx, 8, 1024, 4096)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(before, "luadraw ·") {
		t.Fatalf("fixture did not reproduce global ranking domination: %s", before)
	}
	balanced, err := d.BalancedFrequentSnippet(ctx, 8, 1024, 4096)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(balanced, "luadraw ·") || !strings.Contains(balanced, "asymptote ·") {
		t.Fatalf("missing recorded source: %s", balanced)
	}
	if len(strings.Split(balanced, "\n")) != 8 || len([]rune(balanced)) > 4096 {
		t.Fatalf("budget: %s", balanced)
	}
	after, err := d.FrequentSnippet(ctx, 8, 1024, 4096)
	if err != nil {
		t.Fatal(err)
	}
	if before != after {
		t.Fatal("passive prompt changed global frequency ranking/counters")
	}
	small, err := d.BalancedFrequentSnippet(ctx, 2, 1024, 200)
	if err != nil {
		t.Fatal(err)
	}
	if len([]rune(small)) > 200 || !strings.Contains(small, "luadraw ·") || !strings.Contains(small, "asymptote ·") {
		t.Fatalf("small budget lost source diversity: %s", small)
	}
	reopened, err := documents.NewConfig(documents.Config{Sources: sources, CacheDir: cache})
	if err != nil {
		t.Fatal(err)
	}
	again, err := reopened.BalancedFrequentSnippet(ctx, 8, 1024, 4096)
	if err != nil || again != balanced {
		t.Fatalf("reopen changed prompt: %v %s", err, again)
	}
}

func TestBalancedOpeningDoesNotInventUnrecordedSourceOrImportOtherNamespace(t *testing.T) {
	ctx := context.Background()
	lua, asy, cache := t.TempDir(), t.TempDir(), t.TempDir()
	for _, root := range []string{lua, asy} {
		if err := os.WriteFile(filepath.Join(root, "ref.tex"), []byte("Geometry paragraph with a reference.\n"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	luaSource := documents.Source{ID: "luadraw", Root: lua}
	asySource := documents.Source{ID: "asymptote", Root: asy}
	single, err := documents.NewConfig(documents.Config{Sources: []documents.Source{luaSource}, CacheDir: cache})
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := single.Execute(ctx, map[string]any{"mode": "read", "doc": "ref.tex", "start_line": 1, "end_line": 1}, ""); err != nil {
		t.Fatal(err)
	}
	mixed, err := documents.NewConfig(documents.Config{Sources: []documents.Source{luaSource, asySource}, CacheDir: cache})
	if err != nil {
		t.Fatal(err)
	}
	empty, err := mixed.BalancedFrequentSnippet(ctx, 8, 1024, 4096)
	if err != nil || empty != "" {
		t.Fatalf("foreign namespace history leaked: %q %v", empty, err)
	}
	if _, _, err := mixed.Execute(ctx, map[string]any{"mode": "read", "source": "asymptote", "doc": "ref.tex", "start_line": 1, "end_line": 1}, ""); err != nil {
		t.Fatal(err)
	}
	got, err := mixed.BalancedFrequentSnippet(ctx, 8, 1024, 4096)
	if err != nil || !strings.Contains(got, "asymptote ·") || strings.Contains(got, "luadraw ·") {
		t.Fatalf("invented history: %q %v", got, err)
	}
}
