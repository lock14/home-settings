package dock

import (
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/lock14/home-settings/internal/constants"
	"github.com/lock14/home-settings/internal/tmux"
)

func TestSwitcherResultRoundTrip(t *testing.T) {
	p := filepath.Join(t.TempDir(), "res.json")
	if _, ok := ReadSwitcherResult(p); ok {
		t.Fatal("expected missing switcher result to return ok=false")
	}
	want := SwitcherResult{Action: "switch", Target: "alpha-ws", Pressed: "ctrl-e"}
	if err := WriteSwitcherResult(p, want); err != nil {
		t.Fatalf("WriteSwitcherResult: %v", err)
	}
	got, ok := ReadSwitcherResult(p)
	if !ok || *got != want {
		t.Fatalf("ReadSwitcherResult = %+v (ok=%v), want %+v", got, ok, want)
	}
}

type fakeRunner struct {
	calls [][]string
	fn    func(args ...string) (string, int)
}

func (f *fakeRunner) Run(args ...string) (string, int) {
	f.calls = append(f.calls, append([]string(nil), args...))
	if f.fn != nil {
		return f.fn(args...)
	}
	return "", 0
}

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

func TestWithSwitcherLockDeferReturnsDeferredSignal(t *testing.T) {
	sock := filepath.Join(t.TempDir(), "tmux-sock")
	sig := WithSwitcherLockDefer("ai-sw-1-2", sock, func(hasSignal func() bool) {
		if hasSignal() {
			t.Fatal("expected hasSignal false initially")
		}
		_ = syscall.Kill(os.Getpid(), syscall.SIGTERM)
		deadline := time.Now().Add(time.Second)
		for !hasSignal() && time.Now().Before(deadline) {
			time.Sleep(5 * time.Millisecond)
		}
		if !hasSignal() {
			t.Fatal("expected hasSignal true after SIGTERM during lock")
		}
	})
	if sig != syscall.SIGTERM {
		t.Fatalf("WithSwitcherLockDefer = %v, want SIGTERM", sig)
	}
}

func TestSessionIntoSwitcherAndUndock(t *testing.T) {
	sock := filepath.Join(t.TempDir(), "tmux-sock")
	t.Setenv("TMUX", sock+",4242,0")
	t.Setenv("TMUX_PANE", "%10")

	fr := &fakeRunner{}
	fr.fn = func(args ...string) (string, int) {
		joined := strings.Join(args, " ")
		switch args[0] {
		case "display-message":
			if strings.Contains(joined, "SW"+constants.TmuxSep) {
				swLine := strings.Join([]string{
					"SW", "1", "%10", "%11", "", "", "", "", "sessions", "@10", "0", "", "",
				}, constants.TmuxSep)
				sessLine := strings.Join([]string{
					"SESS", "proj", "1", "", "@1", "%1", "agy", "",
				}, constants.TmuxSep)
				pane1 := strings.Join([]string{
					"PANE", "%1", "proj", "@1", "1", "0", "ai", "", "", "0", "0",
				}, constants.TmuxSep)
				pane2 := strings.Join([]string{
					"PANE", "%2", "proj", "@1", "0", "0", "editor", "", "", "0", "0",
				}, constants.TmuxSep)
				paneSlot := strings.Join([]string{
					"PANE", "%11", "ai-sw-1-2", "@10", "0", "0", "", "", "1", "0", "0",
				}, constants.TmuxSep)
				return swLine + "\n" + sessLine + "\n" + pane1 + "\n" + pane2 + "\n" + paneSlot + "\n", 0
			}
			if strings.Contains(joined, "#{@ide_switcher}") {
				return strings.Join([]string{
					"1", "%10", "%11", "%1", "proj", "0", "", "", "", "@10", "0",
				}, constants.TmuxSep), 0
			}
			if strings.Contains(joined, "#{@ide_sw_docked_sess}") {
				return "4242" + constants.TmuxSep + "ai-sw-1-2" + constants.TmuxSep + "proj" + constants.TmuxSep + "", 0
			}
			if strings.Contains(joined, "#{pid}") {
				return "4242" + constants.TmuxSep + "ai-sw-1-2", 0
			}
		case "list-panes":
			return strings.Join([]string{"%1", "ai-sw-1-2", "@10", "0", "0"}, constants.TmuxSep) + "\n" +
				strings.Join([]string{"%11", "proj", "@1", "0", "0"}, constants.TmuxSep) + "\n" +
				strings.Join([]string{"%2", "proj", "@1", "0", "0"}, constants.TmuxSep) + "\n", 0
		case "has-session":
			return "", 0
		case "list-sessions":
			return "proj\t\t\t\t\t\n", 0
		}
		return "", 0
	}
	tc := &tmux.Client{Runner: fr}

	if !PaneInSwitcherSession(tc, "ai-sw-1-2") {
		t.Fatal("expected PaneInSwitcherSession true")
	}
	if got := CallerSwitcherSession(tc, ""); got != "ai-sw-1-2" {
		t.Fatalf("CallerSwitcherSession = %q, want ai-sw-1-2", got)
	}
	if !SessionIntoSwitcher(tc, "ai-sw-1-2", "proj", nil) {
		t.Fatal("expected SessionIntoSwitcher true")
	}
	var sawSwap bool
	for _, c := range fr.calls {
		if strings.Contains(strings.Join(c, " "), "swap-pane -d -s %11 -t %1") {
			sawSwap = true
		}
	}
	if !sawSwap {
		t.Fatalf("expected swap-pane in %v", fr.calls)
	}
	if got := UndockSwitcherSession(tc, "ai-sw-1-2"); got != "proj" {
		t.Fatalf("UndockSwitcherSession = %q, want proj", got)
	}
}

func TestCloseCleanupAndSwitchOrAttach(t *testing.T) {
	sock := filepath.Join(t.TempDir(), "tmux-sock")
	t.Setenv("TMUX", sock+",4242,0")
	t.Setenv("TMUX_PANE", "%1")
	resFile := filepath.Join(t.TempDir(), "sw.res")

	fr := &fakeRunner{}
	fr.fn = func(args ...string) (string, int) {
		joined := strings.Join(args, " ")
		switch args[0] {
		case "has-session":
			return "", 0
		case "list-sessions":
			if strings.Contains(joined, constants.TmuxSep) {
				return strings.Join([]string{"ai-sw-1-2", "1", "/dev/pts/1", "0"}, constants.TmuxSep) + "\n" +
					strings.Join([]string{"proj", "", "", ""}, constants.TmuxSep) + "\n", 0
			}
			return "ai-sw-1-2\t1\t\t1\t4242\t/dev/pts/1\nproj\t\t\t0\t\t\n", 0
		case "display-message":
			if strings.Contains(joined, "#{@ide_sw_result}") {
				return resFile + constants.TmuxSep + "/dev/pts/1", 0
			}
			if strings.Contains(joined, "#{@ide_switcher}") && strings.Contains(joined, "#{@ide_sw_docked_pane}") {
				return strings.Join([]string{
					"1", "%10", "%11", "", "", "", "", "", "", "@10", "0",
				}, constants.TmuxSep), 0
			}
			if strings.Contains(joined, "#{@ide_switcher}") {
				return strings.Join([]string{
					"1", "", "", "proj", "0", "/dev/pts/1", resFile, "%10", "%11", "",
				}, constants.TmuxSep), 0
			}
		case "list-panes":
			return "%10\tai-sw-1-2\t@10\n", 0
		}
		return "", 0
	}
	tc := &tmux.Client{Runner: fr}

	if sw := FindSwitcherForClient(tc, "/dev/pts/1"); sw != "ai-sw-1-2" {
		t.Fatalf("FindSwitcherForClient = %q, want ai-sw-1-2", sw)
	}
	CloseSwitcherSession(tc, "ai-sw-1-2", CloseSwitcherOpts{
		Action: "switch", Target: "proj", Pressed: "enter", ResFileHint: resFile,
	})
	if got, ok := ReadSwitcherResult(resFile); !ok || got.Action != "switch" || got.Target != "proj" {
		t.Fatalf("ReadSwitcherResult = (%+v, %v)", got, ok)
	}
	if got := SwitchOrAttachSession(tc, "proj", "origin", "/dev/pts/1"); got != 0 {
		t.Fatalf("SwitchOrAttachSession = %d, want 0", got)
	}
	CleanupSwitcherSession(tc, "ai-sw-1-2")

	// Inline re-dock swap from proj -> beta + SwitcherOwnerAlive + UndockSessionIfDocked
	fr2 := &fakeRunner{}
	fr2.fn = func(args ...string) (string, int) {
		joined := strings.Join(args, " ")
		switch args[0] {
		case "display-message":
			if strings.Contains(joined, "SW"+constants.TmuxSep) {
				swLine := strings.Join([]string{
					"SW", "1", "%10", "%11", "%1", "proj", "1", "%2", "sessions", "@10", "0", "", "",
				}, constants.TmuxSep)
				sess1 := strings.Join(
					[]string{"SESS", "proj", "1", "", "@1", "%1", "agy", "ai-sw-1-2"},
					constants.TmuxSep,
				)
				sess2 := strings.Join(
					[]string{"SESS", "beta", "1", "", "@2", "%5", "claude", ""},
					constants.TmuxSep,
				)
				p1 := strings.Join(
					[]string{"PANE", "%1", "ai-sw-1-2", "@10", "1", "0", "ai", "ai-sw-1-2", "", "1", "4"},
					constants.TmuxSep,
				)
				p2 := strings.Join(
					[]string{"PANE", "%11", "proj", "@1", "0", "0", "", "", "1", "0", "0"},
					constants.TmuxSep,
				)
				p3 := strings.Join(
					[]string{"PANE", "%5", "beta", "@2", "1", "0", "ai", "", "", "0", "0"},
					constants.TmuxSep,
				)
				return swLine + "\n" + sess1 + "\n" + sess2 + "\n" + p1 + "\n" + p2 + "\n" + p3 + "\n", 0
			}
			if strings.Contains(joined, "#{@ide_docked_in}") {
				return "ai-sw-1-2", 0
			}
			if strings.Contains(joined, "#{@ide_switcher}") {
				return strings.Join([]string{
					"1", "%10", "%11", "%1", "proj", "0", "", "", "", "@10", "0",
				}, constants.TmuxSep), 0
			}
			if strings.Contains(joined, "#{@ide_sw_owner_pid}") {
				return "1\t0", 0
			}
		case "show-options":
			if strings.Contains(joined, "@ide_sw_owner_pid") {
				return "1", 0
			}
		case "list-panes":
			return "%10\tai-sw-1-2\t@10\n", 0
		case "has-session":
			return "", 0
		}
		return "", 0
	}
	tc2 := &tmux.Client{Runner: fr2}
	if !SessionIntoSwitcher(tc2, "ai-sw-1-2", "beta", nil) {
		t.Fatal("expected inline SessionIntoSwitcher(beta) true")
	}
	UndockSessionIfDocked(tc2, "proj", "")
	if !SwitcherOwnerAlive(tc2, "ai-sw-1-2") {
		t.Fatal("expected SwitcherOwnerAlive true for PID 1")
	}

	// Branch C of undockSwitcherLocked: docked pane vanished while slot placeholder still lives.
	fr3 := &fakeRunner{}
	fr3.fn = func(args ...string) (string, int) {
		joined := strings.Join(args, " ")
		switch args[0] {
		case "display-message":
			if strings.Contains(joined, "#{@ide_switcher}") {
				return strings.Join([]string{
					"1", "%10", "%11", "%99", "proj", "0", "", "", "", "@10", "0",
				}, constants.TmuxSep), 0
			}
		case "list-panes":
			return "%10\tai-sw-1-2\t@10\t0\t0\n%11\tproj\t@1\t0\t0\n", 0
		}
		return "", 0
	}
	tc3 := &tmux.Client{Runner: fr3}
	if got := UndockSwitcherSession(tc3, "ai-sw-1-2"); got != "proj" {
		t.Fatalf("Branch C UndockSwitcherSession = %q, want proj", got)
	}

	// Branch B of undockSwitcherLocked: docked pane returned home while slot still sits in foreign window.
	fr4 := &fakeRunner{}
	fr4.fn = func(args ...string) (string, int) {
		joined := strings.Join(args, " ")
		switch args[0] {
		case "display-message":
			if strings.Contains(joined, "#{@ide_switcher}") {
				return strings.Join([]string{
					"1", "%10", "%11", "%1", "proj", "0", "", "", "", "@10", "0",
				}, constants.TmuxSep), 0
			}
		case "list-panes":
			return "%10\tai-sw-1-2\t@10\t0\t0\n%1\tproj\t@1\t0\t0\n%11\tproj\t@1\t0\t0\n", 0
		}
		return "", 0
	}
	tc4 := &tmux.Client{Runner: fr4}
	if got := UndockSwitcherSession(tc4, "ai-sw-1-2"); got != "proj" {
		t.Fatalf("Branch B UndockSwitcherSession = %q, want proj", got)
	}

	// SwitchOrAttachSession outside tmux (non-zero fallback when not in TMUX) + CallerSwitcherSession via IDE_CLIENT.
	t.Setenv("TMUX", "")
	t.Setenv("TMUX_PANE", "")
	t.Setenv("IDE_CLIENT", "/dev/pts/2")
	fr5 := &fakeRunner{}
	fr5.fn = func(args ...string) (string, int) {
		joined := strings.Join(args, " ")
		if args[0] == "display-message" && strings.Contains(joined, "/dev/pts/2") {
			return "ai-sw-9-9", 0
		}
		if args[0] == "has-session" {
			return "", 0
		}
		return "", 0
	}
	tc5 := &tmux.Client{Runner: fr5}
	if got := CallerSwitcherSession(tc5, ""); got != "ai-sw-9-9" {
		t.Fatalf("CallerSwitcherSession(IDE_CLIENT) = %q, want ai-sw-9-9", got)
	}
	if got := CallerSwitcherSession(tc5, "ai-sw-9-9"); got != "ai-sw-9-9" {
		t.Fatalf("CallerSwitcherSession(direct) = %q, want ai-sw-9-9", got)
	}
	_ = spawnReplacementSlotPane(tc5, "ai-sw-9-9", "%10")
	restoreCopyScrollPos(tc5, "%10", "5")
	_ = saveZoomedEditorView("")
	restoreZoomedEditorView(tc5, "proj", "", "")
}

func TestWithSwitcherLockDeferReturnsSignal(t *testing.T) {
	t.Setenv("XDG_RUNTIME_DIR", t.TempDir())
	got := WithSwitcherLockDefer("ai-sw-test", "", func(hasSignal func() bool) {
		_ = hasSignal()
	})
	if got != nil {
		t.Fatalf("expected nil signal when no signal delivered, got %v", got)
	}
}
