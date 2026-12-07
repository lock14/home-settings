package links

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/lock14/home-settings/internal/tmux"
)

func TestParseFileTargetAndTokenWrappers(t *testing.T) {
	tmp := t.TempDir()
	sample := filepath.Join(tmp, "main.go")
	if err := os.WriteFile(sample, []byte("package main\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	p, line := ParseFileTarget("file://localhost"+sample+"#L42-L50", tmp)
	if p != sample || line != "42" {
		t.Fatalf("got (%q, %q), want (%q, %q)", p, line, sample, "42")
	}

	p2, line2 := ParseFileTarget("main.go:19:4", tmp)
	if p2 != "main.go" || line2 != "19" {
		t.Fatalf("got (%q, %q), want (%q, %q)", p2, line2, "main.go", "19")
	}

	if got := StripTokenWrappers("(`src/app.go:12`),"); got != "src/app.go:12" {
		t.Fatalf("StripTokenWrappers got %q", got)
	}
	if got := StripTokenWrappers("//path/to/..."); got != "//path/to/..." {
		t.Fatalf("expected //path/to/... preserved, got %q", got)
	}

	if got := StripBracketedPasteEscapes("hi\x1b[200~injected\x1b[201~!"); got != "hiinjected!" {
		t.Fatalf("StripBracketedPasteEscapes got %q", got)
	}
}

func TestResolveWorkspaceFileScandirCap(t *testing.T) {
	t.Setenv("TMUX", "")
	t.Setenv("TMUX_PANE", "")
	tmp := t.TempDir()

	// Root (1) + 127 child dirs (sub_000..sub_126) = 128 visited dirs; sub_126 is within budget.
	dir128 := filepath.Join(tmp, "exact_128")
	for i := 0; i < 128; i++ {
		if err := os.MkdirAll(filepath.Join(dir128, fmt.Sprintf("sub_%03d", i)), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	leaf126 := filepath.Join(dir128, "sub_126", "exact128.txt")
	if err := os.WriteFile(leaf126, []byte("ok\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	leafBeyond := filepath.Join(dir128, "sub_127", "beyond128.txt")
	if err := os.WriteFile(leafBeyond, []byte("skip\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	// 129 child directories exceeds the per-directory cap and skips scanning even sub_000.
	dir129 := filepath.Join(tmp, "over_129")
	for i := 0; i < 129; i++ {
		if err := os.MkdirAll(filepath.Join(dir129, fmt.Sprintf("sub_%03d", i)), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	leaf129 := filepath.Join(dir129, "sub_000", "over129.txt")
	if err := os.WriteFile(leaf129, []byte("skip\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	tc := tmux.Default()
	if got := ResolveWorkspaceFile(tc, "exact128.txt", dir128, ""); got != leaf126 {
		t.Fatalf("exact_128 resolved %q, want %q", got, leaf126)
	}
	if got := ResolveWorkspaceFile(tc, "beyond128.txt", dir128, ""); got != "" {
		t.Fatalf("beyond128 resolved %q, want empty (128-dir total walk cap)", got)
	}
	if got := ResolveWorkspaceFile(tc, "over129.txt", dir129, ""); got != "" {
		t.Fatalf("over_129 resolved %q, want empty (capped at 128 entries)", got)
	}
}
