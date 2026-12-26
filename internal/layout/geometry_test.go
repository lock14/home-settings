package layout

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/lock14/home-settings/internal/constants"
	"github.com/lock14/home-settings/internal/tmux"
)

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

func TestClampDimAndPaneForRole(t *testing.T) {
	if got := ClampDim("50", 100, 30); got != 50 {
		t.Fatalf("ClampDim(50,100) = %d, want 50", got)
	}
	if got := ClampDim("1", 100, 30); got != 10 {
		t.Fatalf("ClampDim(1,100) = %d, want 10", got)
	}
	if got := ClampDim("99", 100, 30); got != 90 {
		t.Fatalf("ClampDim(99,100) = %d, want 90", got)
	}
	if got := ClampDim("bad", 100, 30); got != 30 {
		t.Fatalf("ClampDim(bad,100,30) = %d, want 30", got)
	}
	if PaneForRole("ai", "%1", "%2", "%3") != "%1" ||
		PaneForRole("editor", "%1", "%2", "%3") != "%2" ||
		PaneForRole("term", "%1", "%2", "%3") != "%3" {
		t.Fatal("PaneForRole mapping mismatch")
	}
}

func makeToggleSnap(activeRole, aiWin, edWin, tmWin, zoomed string) string {
	opts := strings.Join([]string{
		"OPTS", "%2", "%1", "%3", "@1", "3pane", "/tmp/none.sock",
		"agy", "/tmp/ws", "/tmp/ws", "%2", "%2", "", "done", "1", "finished", "",
	}, constants.TmuxSep)
	active := func(role string) string {
		if role == activeRole {
			return "1"
		}
		return "0"
	}
	p1 := strings.Join([]string{
		"PANE", "%1", aiWin, "ide", "ai", "0", "0", active("ai"), zoomed, "", "101", "agy", "0", "/tmp/ws",
	}, constants.TmuxSep)
	p2 := strings.Join([]string{
		"PANE", "%2", edWin, "ide", "editor", "50", "0", active("editor"), zoomed, "", "102", "nvim", "0", "/tmp/ws",
	}, constants.TmuxSep)
	p3 := strings.Join([]string{
		"PANE", "%3", tmWin, "ide", "term", "50", "25", active("term"), zoomed, "", "103", "zsh", "0", "/tmp/ws",
	}, constants.TmuxSep)
	return opts + "\n" + p1 + "\n" + p2 + "\n" + p3 + "\n"
}

func TestToggleMainPaneParkSwapAndStatusClick(t *testing.T) {
	t.Setenv("TMUX", "")
	t.Setenv("TMUX_PANE", "")
	opts := map[string]string{
		"@ide_ai_w":        "32",
		"@ide_term_h":      "25",
		"@ide_editor_pane": "%2",
		"@ide_ai_pane":     "%1",
		"@ide_term_pane":   "%3",
		"@ide_main_win":    "@1",
		"@ide_layout_mode": "3pane",
	}
	snap := makeToggleSnap("editor", "@1", "@1", "@1", "0")
	fr := &fakeRunner{}
	fr.fn = func(args ...string) (string, int) {
		joined := strings.Join(args, " ")
		switch args[0] {
		case "has-session":
			return "", 0
		case "list-sessions":
			return "demo\n", 0
		case "show-options":
			for _, a := range args {
				if v, ok := opts[a]; ok {
					return v, 0
				}
			}
			return "", 0
		case "display-message":
			switch {
			case strings.Contains(joined, "OPTS"+constants.TmuxSep):
				return snap, 0
			case strings.Contains(joined, "#{window_width}"):
				return strings.Join([]string{"160", "48", "0", "1", "ide", "demo", "50", "12"}, constants.TmuxSep), 0
			case strings.Contains(joined, "#{@ide_role}") && strings.Contains(joined, "#{T:status-left}"):
				cols := []string{"editor", "agy", "1", " demo ", "ide", "140", "0", "0", "0"}
				return strings.Join(cols, constants.TmuxSep), 0
			case strings.Contains(joined, "#{pane_id}") && strings.Contains(joined, "#{window_id}"):
				return "%2" + constants.TmuxSep + "@1" + constants.TmuxSep + "demo", 0
			case strings.Contains(joined, "#{window_id}") && strings.Contains(joined, "#{window_name}"):
				return "@1" + constants.TmuxSep + "ide" + constants.TmuxSep + "demo", 0
			case strings.Contains(joined, "#{window_name}"):
				return "ide" + constants.TmuxSep + "demo", 0
			case strings.Contains(joined, "#{pane_id}"):
				return "%2", 0
			case strings.Contains(joined, "#{window_id}"):
				return "@1", 0
			}
		case "list-panes":
			return strings.Join([]string{"%1", "ai", "0", "0", "40", "48", "0", "0"}, constants.TmuxSep) + "\n" +
				strings.Join([]string{"%2", "editor", "41", "0", "119", "35", "1", "0"}, constants.TmuxSep) + "\n" +
				strings.Join([]string{"%3", "term", "41", "36", "119", "12", "0", "0"}, constants.TmuxSep) + "\n", 0
		case "list-windows":
			return "@1\tide\n", 0
		}
		return "", 0
	}
	tc := &tmux.Client{Runner: fr}
	var stderr bytes.Buffer

	// Toggle from editor -> AI
	if rc := ToggleMainPane(tc, "ai", "demo", ToggleOpts{}, &stderr); rc != 0 {
		t.Fatalf("ToggleMainPane(ai) = %d (%s)", rc, stderr.String())
	}
	// Bounce from AI back to editor
	snap = makeToggleSnap("ai", "@1", "@1", "@1", "0")
	if rc := ToggleMainPane(tc, "ai", "demo", ToggleOpts{}, &stderr); rc != 0 {
		t.Fatalf("ToggleMainPane(ai bounce) = %d", rc)
	}
	// Unpark parked term
	snap = makeToggleSnap("editor", "@1", "@1", "@9", "0")
	if rc := ToggleMainPane(tc, "term", "demo", ToggleOpts{}, &stderr); rc != 0 {
		t.Fatalf("ToggleMainPane(unpark term) = %d", rc)
	}
	// Park & unpark & swap directly
	ParkRolePane(tc, "demo", "term", "@1", "%1", "%2", "%3", "")
	SwapIdePane(tc, "right", "demo", &stderr)
	SwapIdePane(tc, "up", "demo", &stderr)
	SwapIdePane(tc, "down", "demo", &stderr)
	RecordMainGeometry(tc, "demo", "@1", "%1", "%2", "%3", nil)
	FocusPanePreservingZoom(tc, "@1", "%2", "%1", "0", true, nil)
	HealSplitForRole(tc, "demo", "term", "@1", "%1", "%2", "%3", t.TempDir(), nil)
	HealSplitForRole(tc, "demo", "editor", "@1", "%1", "%2", "%3", t.TempDir(), nil)
	UnparkRolePane(tc, "demo", "ai", "@1", "%1", "%2", "%3", "2pane")
	UnparkRolePane(tc, "demo", "term", "@1", "%1", "%2", "%3", "3pane")
	UnparkRolePane(tc, "demo", "editor", "@1", "%1", "%2", "%3", "3pane")

	// StatusClick < 3.4 fallback (AI pill around x=10, Editor around x=22, Term around x=34, Zoom around x=45)
	snap = makeToggleSnap("editor", "@1", "@1", "@1", "0")
	for _, x := range []string{"10", "22", "34", "45"} {
		if rc := StatusClick(tc, x, "demo", &stderr); rc != 0 {
			t.Fatalf("StatusClick(%s) = %d", x, rc)
		}
	}
}

func TestWorkspaceLaunchCdAndQuit(t *testing.T) {
	tmp := t.TempDir()
	ws := filepath.Join(tmp, "myrepo")
	sub := filepath.Join(ws, "sub")
	if err := os.MkdirAll(sub, 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("TMUX", "")
	t.Setenv("TMUX_PANE", "")
	t.Setenv("XDG_RUNTIME_DIR", tmp)
	t.Setenv("IDE_CD_SKIP_SHELL", "0")
	t.Setenv("IDE_LAUNCH_DRY_SKIP", "")

	var stderr bytes.Buffer
	// P2-2: split-window failure kills newly created session instead of leaking half-baked session.
	frErr := &fakeRunner{}
	frErr.fn = func(args ...string) (string, int) {
		switch args[0] {
		case "has-session":
			return "", 1
		case "new-session":
			return "%1\t@1", 0
		case "split-window":
			return "", 1
		}
		return "", 0
	}
	t.Setenv("IDE_AI_CLI", "agy")
	tcErr := &tmux.Client{Runner: frErr}
	if rc := LaunchOrAttachWorkspace(tcErr, ws, "3pane", false, true, &stderr); rc == 0 {
		t.Fatal("expected LaunchOrAttachWorkspace failure on split-window rc=1")
	}
	var sawKill bool
	for _, c := range frErr.calls {
		if len(c) > 0 && c[0] == "kill-session" {
			sawKill = true
		}
	}
	if !sawKill {
		t.Fatalf("expected kill-session cleanup on split-window failure, calls=%v", frErr.calls)
	}

	// Successful 3pane detached launch
	splitN := 0
	frOK := &fakeRunner{}
	frOK.fn = func(args ...string) (string, int) {
		joined := strings.Join(args, " ")
		switch args[0] {
		case "has-session":
			if strings.Contains(joined, "=myrepo") {
				return "", 1
			}
			return "", 0
		case "new-session":
			return "%1\t@1", 0
		case "split-window":
			splitN++
			if splitN == 1 {
				return "%2", 0
			}
			return "%3", 0
		}
		return "", 0
	}
	tcOK := &tmux.Client{Runner: frOK}
	if rc := LaunchOrAttachWorkspace(tcOK, ws, "3pane", false, true, &stderr); rc != 0 {
		t.Fatalf("LaunchOrAttachWorkspace(3pane) = %d (%s)", rc, stderr.String())
	}
	if rc := LaunchOrAttachWorkspace(tcOK, ws, "2pane", false, true, &stderr); rc != 0 {
		t.Fatalf("LaunchOrAttachWorkspace(2pane) = %d (%s)", rc, stderr.String())
	}

	// CdIdeWorkspace + bare shell detection via proc.IsBareShellCmd + QuitIde --force
	frCd := &fakeRunner{}
	frCd.fn = func(args ...string) (string, int) {
		joined := strings.Join(args, " ")
		switch args[0] {
		case "has-session":
			return "", 0
		case "show-options":
			switch args[len(args)-1] {
			case "@ide_initial_root":
				return ws, 0
			case "@ide_workdir":
				return ws, 0
			case "@ide_term_pane":
				return "%3", 0
			}
		case "display-message":
			if strings.Contains(joined, "#{pane_current_command}") {
				return "zsh" + constants.TmuxSep + ws, 0
			}
			if strings.Contains(joined, "#{pane_id}") {
				return "%3", 0
			}
			if strings.Contains(joined, "#{@ide_session}") {
				return strings.Join([]string{"myrepo", "1", "", "", "%3", "@1", ""}, constants.TmuxSep), 0
			}
		case "list-panes":
			return "%1\tai\t101\tagy\n%2\teditor\t102\tnvim\n%3\tterm\t103\tzsh\n", 0
		}
		return "", 0
	}
	tcCd := &tmux.Client{Runner: frCd}
	if rc := CdIdeWorkspace(tcCd, "sub", "myrepo", &stderr); rc != 0 {
		t.Fatalf("CdIdeWorkspace(sub) = %d (%s)", rc, stderr.String())
	}
	var sawCD bool
	for _, c := range frCd.calls {
		if len(c) > 0 && c[0] == "send-keys" && strings.Contains(strings.Join(c, " "), "builtin cd --") {
			sawCD = true
		}
	}
	if !sawCD {
		t.Fatalf("expected builtin cd send-keys for bare shell, calls=%v", frCd.calls)
	}
	var stdout bytes.Buffer
	if rc := QuitIde(tcCd, []string{"myrepo"}, true, false, &stdout, &stderr); rc != 0 {
		t.Fatalf("QuitIde(--force) = %d (%s)", rc, stderr.String())
	}
	if rc := SwitchOrRestartSessionAgent(tcCd, "myrepo", "claude", true, &stderr); rc != 0 {
		t.Fatalf("SwitchOrRestartSessionAgent = %d (%s)", rc, stderr.String())
	}
	if rc := SwitchOrRestartSessionAgent(tcCd, "myrepo", "restart", false, &stderr); rc != 0 {
		t.Fatalf("SwitchOrRestartSessionAgent(restart) = %d (%s)", rc, stderr.String())
	}
	if rc := ToggleMainPane(tcCd, "ai", "ai-sw-1-2", ToggleOpts{}, &stderr); rc != 0 {
		t.Fatalf("ToggleMainPane(ai-sw-1-2) = %d (%s)", rc, stderr.String())
	}
	if rc := RefreshIdeSessions(tcCd, "myrepo", "/tmp/ide", &stdout, &stderr); rc != 0 {
		t.Fatalf("RefreshIdeSessions = %d (%s)", rc, stderr.String())
	}

	// Switcher pane toggle: fzf <-> docked AI pane + jump to editor
	actSwPane := "%10"
	frSw := &fakeRunner{}
	frSw.fn = func(args ...string) (string, int) {
		joined := strings.Join(args, " ")
		switch args[0] {
		case "display-message":
			if strings.Contains(joined, "#{@ide_switcher}") {
				vals := []string{
					"1", "%10", "%11", "%1", "demo", "demo",
					"/dev/pts/1", "/tmp/sw.res", actSwPane, "@10", "0", "sessions",
				}
				return strings.Join(vals, constants.TmuxSep), 0
			}
			if strings.Contains(joined, "#{pane_id}") {
				for _, p := range []string{"%1", "%10", "%11"} {
					if strings.Contains(joined, p) {
						return p, 0
					}
				}
			}
		case "has-session":
			return "", 0
		}
		return "", 0
	}
	tcSw := &tmux.Client{Runner: frSw}
	if rc := handleSwitcherPaneToggle(tcSw, "ai-sw-1-2", "ai", nil, &stderr); rc != 0 {
		t.Fatalf("handleSwitcherPaneToggle(ai -> docked) = %d", rc)
	}
	actSwPane = "%1"
	if rc := handleSwitcherPaneToggle(tcSw, "ai-sw-1-2", "toggle", nil, &stderr); rc != 0 {
		t.Fatalf("handleSwitcherPaneToggle(docked -> fzf) = %d", rc)
	}
	if rc := handleSwitcherPaneToggle(tcSw, "ai-sw-1-2", "editor", nil, &stderr); rc != 0 {
		t.Fatalf("handleSwitcherPaneToggle(editor) = %d", rc)
	}
}
