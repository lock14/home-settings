package dock

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSelectDockableAIPane(t *testing.T) {
	panesByID := map[string]PaneInfo{
		"%1": {Sess: "ws-a", Role: "ai"},
		"%2": {Sess: "ws-a", Role: "editor"},
		"%3": {Sess: "ai-sw-10-20", Role: "ai"},
		"%4": {Sess: "ws-b", Role: "ai"},
	}
	sessPanes := map[string][]SessPaneBrief{
		"ws-a": {{PaneID: "%1", Role: "ai"}, {PaneID: "%2", Role: "editor"}},
		"ws-b": {{PaneID: "%4", Role: "ai"}},
	}

	// Recorded AI pane is valid.
	p, healed := SelectDockableAIPane("ws-a", "%1", panesByID, sessPanes)
	if p != "%1" || healed {
		t.Fatalf("valid recAI = (%q, %v), want (%%1, false)", p, healed)
	}

	// Refuses docking when recorded pane is already docked in another switcher.
	p, healed = SelectDockableAIPane("ws-a", "%3", panesByID, sessPanes)
	if p != "" || healed {
		t.Fatalf("foreign switcher recAI = (%q, %v), want ('', false)", p, healed)
	}

	// Heals when recorded pane points to editor role instead of ai.
	p, healed = SelectDockableAIPane("ws-a", "%2", panesByID, sessPanes)
	if p != "%1" || !healed {
		t.Fatalf("editor recAI heal = (%q, %v), want (%%1, true)", p, healed)
	}

	// Refuses foreign session's pane and heals to target session's AI pane.
	p, healed = SelectDockableAIPane("ws-b", "%1", panesByID, sessPanes)
	if p != "%4" || !healed {
		t.Fatalf("foreign session recAI heal = (%q, %v), want (%%4, true)", p, healed)
	}
}

func TestBuildDockSwapAndClearCmds(t *testing.T) {
	cmds := BuildDockSwapCmds(SwapSpec{
		SwSess: "ai-sw-1-2", SlotPane: "%9", TargetSess: "proj", TargetPane: "%3",
		Label: "proj · agy", WasZoomed: true, ZoomedPane: "%2", HealedAI: true,
	})
	joined := strings.Join(cmds, " ")
	for _, want := range []string{
		"@ide_ai_pane %3",
		"swap-pane -d -s %9 -t %3",
		"@ide_sw_was_zoomed 1",
		"@ide_sw_label proj · agy",
	} {
		if !strings.Contains(joined, want) {
			t.Fatalf("BuildDockSwapCmds missing %q in %q", want, joined)
		}
	}

	clr := strings.Join(BuildClearSwitcherDockOpts("ai-sw-1-2", true), " ")
	if !strings.Contains(clr, "@ide_sw_docked_pane") || !strings.Contains(clr, "@ide_sw_label") {
		t.Fatalf("unexpected BuildClearSwitcherDockOpts: %q", clr)
	}
}

func TestSwitcherLockPathUnifiesTmuxSocket(t *testing.T) {
	tmp := t.TempDir()
	sock := filepath.Join(tmp, "tmux-1000", "default")
	_ = os.MkdirAll(filepath.Dir(sock), 0o755)
	_ = os.WriteFile(sock, nil, 0o600)
	t.Setenv("TMUX", sock+",12345,$0")
	if got1, got2 := switcherLockPath(""), switcherLockPath(sock); got1 != got2 {
		t.Fatalf("lock paths differ: %q vs %q", got1, got2)
	}
}
