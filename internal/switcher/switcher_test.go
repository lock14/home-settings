package switcher

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/lock14/home-settings/internal/constants"
	"github.com/lock14/home-settings/internal/dock"
	"github.com/lock14/home-settings/internal/fleet"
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

func TestFzfSupportsResizeBind(t *testing.T) {
	cases := []struct {
		ver  string
		want bool
	}{
		{"0.56.3 (debian)", true},
		{"v0.46.0", true},
		{"1.0.0", true},
		{"0.45.9", false},
		{"0.38.0", false},
		{"", false},
	}
	for _, tc := range cases {
		v := tc.ver
		if got := FzfSupportsResizeBind("", &v); got != tc.want {
			t.Errorf("FzfSupportsResizeBind(%q) = %v, want %v", tc.ver, got, tc.want)
		}
	}
}

func TestParseFzfSessionOutput(t *testing.T) {
	pressed, sel, ok := ParseFzfSessionOutput(0, "ctrl-a\nproj-a\tdisplay\n")
	if !ok || pressed != "ctrl-a" || sel != "proj-a\tdisplay" {
		t.Fatalf("ctrl-a parse = (%q, %q, %v)", pressed, sel, ok)
	}
	pressed, sel, ok = ParseFzfSessionOutput(1, "alt-n\n")
	if !ok || pressed != "alt-n" || sel != "" {
		t.Fatalf("alt-n zero-match parse = (%q, %q, %v)", pressed, sel, ok)
	}
	_, _, ok = ParseFzfSessionOutput(130, "")
	if ok {
		t.Fatal("expected cancel on rc=130")
	}
}

func TestBuildSessionsFzfArgs(t *testing.T) {
	args := BuildSessionsFzfArgs(SessionsFzfOpts{
		FzfBin:              "/usr/bin/fzf",
		IdeSelf:             "/tmp/ide",
		CurSess:             "demo",
		HexMap:              constants.DefaultThemeHex,
		SupportsModernBinds: true,
		SwSess:              "ai-sw-123-456",
		PaneH:               30,
		PaneW:               70,
		SeedSess:            "demo",
		SeedFile:            "/tmp/seed.ans",
		SwTmpDir:            "/tmp/sw",
	})
	joined := strings.Join(args, " ")
	if !strings.Contains(joined, "--bind=alt-l:execute-silent(") {
		t.Fatalf("missing focus-ai bind in 2-pane args: %s", joined)
	}
	if !strings.Contains(joined, "--bind=zero:execute-silent(") {
		t.Fatalf("missing zero bind in modern 2-pane args: %s", joined)
	}
	if !strings.Contains(joined, "IDE_PREVIEW_SEEDED=") {
		t.Fatalf("missing seed command in preview arg: %s", joined)
	}
}

func TestBuildPopupEnv(t *testing.T) {
	t.Setenv("IDE_NERD_FONTS", "0")
	t.Setenv("IDE_AI_CLI", "claude")
	envNoAI := strings.Join(BuildPopupEnv("/dev/pts/1", false), " ")
	if !strings.Contains(envNoAI, "IDE_IN_POPUP=1") || !strings.Contains(envNoAI, "IDE_NERD_FONTS=0") {
		t.Fatalf("missing base popup env vars: %s", envNoAI)
	}
	if strings.Contains(envNoAI, "IDE_AI_CLI=") {
		t.Fatalf("unexpected IDE_AI_CLI when forwardAICLI=false: %s", envNoAI)
	}
	envWithAI := strings.Join(BuildPopupEnv("/dev/pts/1", true), " ")
	if !strings.Contains(envWithAI, "IDE_AI_CLI=claude") {
		t.Fatalf("missing IDE_AI_CLI when forwardAICLI=true: %s", envWithAI)
	}
}

func TestQueryOuterSnapshotAndHandleSwitcherOp(t *testing.T) {
	tmp := t.TempDir()
	resFile := filepath.Join(tmp, "sw.res")
	_ = os.WriteFile(filepath.Join(tmp, "rows.loaded"), []byte("1"), 0o600)
	_ = os.WriteFile(filepath.Join(tmp, "zero.pending"), []byte("1"), 0o600)
	_ = os.WriteFile(filepath.Join(tmp, "seed.ans"), []byte("old"), 0o600)

	t.Setenv("TMUX", "/tmp/tmux-1000/default,4242,0")
	t.Setenv("TMUX_PANE", "%10")

	fr := &fakeRunner{}
	fr.fn = func(args ...string) (string, int) {
		joined := strings.Join(args, " ")
		switch args[0] {
		case "list-clients":
			clLine := strings.Join([]string{
				"CL", "/dev/pts/1", "proj", "$1", "200", "160", "48", "focused", "/tmp/tmux-1000/default",
			}, constants.TmuxSep)
			if strings.Contains(joined, "SESS"+constants.TmuxSep) {
				sFields := make([]string, len(fleet.SessionFmtFields))
				sFields[0] = "proj"
				sFields[4] = "1"
				sFields[6] = "@1"
				sFields[7] = "%1"
				sFields[8] = "%2"
				sFields[9] = "agy"
				sTail := strings.Join(
					[]string{"$1", "4242", "/tmp/tmux-1000/default", "1", "", "", "", "", "", "v1"},
					constants.TmuxSep,
				)
				sLine := "SESS" + constants.TmuxSep +
					strings.Join(sFields, constants.TmuxSep) + constants.TmuxSep + sTail
				pFields := make([]string, len(fleet.PaneFmtFields))
				pFields[0] = "proj"
				pFields[1] = "@1"
				pFields[2] = "ide"
				pFields[3] = "%1"
				pFields[4] = "101"
				pFields[5] = "1"
				pFields[6] = "1"
				pFields[8] = "ai"
				pFields[10] = "agy"
				pLine := "PANE" + constants.TmuxSep + strings.Join(pFields, constants.TmuxSep) +
					constants.TmuxSep + "proj" + constants.TmuxSep + ""
				return clLine + "\n" + sLine + "\n" + pLine + "\n", 0
			}
			return clLine + "\n", 0
		case "list-sessions":
			if strings.Contains(joined, "SESS"+constants.TmuxSep) {
				sFields := make([]string, len(fleet.SessionFmtFields))
				sFields[0] = "proj"
				sFields[1] = "1"
				sTail := strings.Join(
					[]string{"$1", "4242", "/tmp/tmux-1000/default", "1", "", "", "", "", "", "v1"},
					constants.TmuxSep,
				)
				sLine := "SESS" + constants.TmuxSep +
					strings.Join(sFields, constants.TmuxSep) + constants.TmuxSep + sTail
				return sLine + "\n", 0
			}
			return "", 0
		case "display-message":
			switch {
			case strings.Contains(joined, "#{@ide_sw_docked_sess}") &&
				strings.Contains(joined, "#{@ide_sw_result_file}"):
				return strings.Join([]string{"", "", "/dev/pts/1", resFile}, constants.TmuxSep), 0
			case strings.Contains(joined, "#{@ide_sw_docked_pane}") &&
				strings.Contains(joined, "#{@ide_sw_mode}"):
				return strings.Join([]string{"%1", "proj", "proj", "%11", "sessions", "0"}, constants.TmuxSep), 0
			case strings.Contains(joined, "#{@ide_switcher}"):
				vals := []string{"1", "%10", "%11", "", "", "", "", "", "", "@10", "0"}
				return strings.Join(vals, constants.TmuxSep), 0
			case strings.Contains(joined, "#{pane_id}"):
				return "%1", 0
			}
		case "has-session":
			return "", 0
		case "show-options":
			if args[len(args)-1] == "@ide_sw_owner_pid" {
				return "999999999", 0
			}
			return "", 0
		}
		return "", 0
	}
	tc := &tmux.Client{Runner: fr}

	snap := QueryOuterSwitcherSnapshot(tc, "proj")
	if !snap.ServerUp || snap.ClientName != "/dev/pts/1" || snap.CurSess != "proj" {
		t.Fatalf("QueryOuterSwitcherSnapshot unexpected: %+v", snap)
	}
	if rc := HandleSwitcherOp(tc, "zero", "ai-sw-1-2"); rc != 0 {
		t.Fatalf("HandleSwitcherOp(zero) = %d", rc)
	}
	if _, err := os.Stat(filepath.Join(tmp, "seed.ans")); !os.IsNotExist(err) {
		t.Fatal("expected HandleSwitcherOp(zero) to remove seed.ans")
	}
	if rc := HandleSwitcherOp(tc, "focus-ai", "ai-sw-1-2"); rc != 0 {
		t.Fatalf("HandleSwitcherOp(focus-ai) = %d", rc)
	}
	if rc := HandleSwitcherOp(tc, "focus", "ai-sw-1-2"); rc != 0 {
		t.Fatalf("HandleSwitcherOp(focus) = %d", rc)
	}
	if rc := HandleSwitcherOp(tc, "cleanup", "ai-sw-1-2"); rc != 0 {
		t.Fatalf("HandleSwitcherOp(cleanup) = %d", rc)
	}
	if _, ok := MaybeReenterInTmuxPopup(tc, "proj", "proj", "/usr/bin/fzf", true, []string{"ide", "switch"}, nil); ok {
		// Popup rc handled when TMUX set and display-popup ran with rc=0
	}
}

func TestLaunchPickedWorkspace(t *testing.T) {
	tmp := t.TempDir()
	rules := filepath.Join(tmp, "links.sh")
	_ = os.WriteFile(rules, []byte("ide_session_name() { echo 'custom-ws'; }\n"), 0o600)
	t.Setenv("IDE_LINK_RULES", rules)
	t.Setenv("TMUX", "")
	t.Setenv("TMUX_PANE", "")

	fr := &fakeRunner{}
	fr.fn = func(args ...string) (string, int) {
		switch args[0] {
		case "has-session":
			return "", 0
		case "show-options":
			if args[len(args)-1] == "@ide_ai_cli" {
				return "agy", 0
			}
		}
		return "", 0
	}
	tc := &tmux.Client{Runner: fr}
	if rc := LaunchPickedWorkspace(tc, tmp, "/tmp/ide", "origin", "3pane", "agy", false, true, "enter"); rc != 0 {
		t.Fatalf("LaunchPickedWorkspace(existing) = %d", rc)
	}
}

func TestRunInteractiveSwitcherNormalResult(t *testing.T) {
	tmp := t.TempDir()
	fakeFzf := filepath.Join(tmp, "fzf")
	_ = os.WriteFile(fakeFzf, []byte("#!/bin/sh\necho '0.56.3'\n"), 0o755)
	t.Setenv("XDG_RUNTIME_DIR", tmp)
	t.Setenv("TMUX", "/tmp/tmux-1000/default,4242,0")
	t.Setenv("TMUX_PANE", "%1")

	var resPath string
	fr := &fakeRunner{}
	fr.fn = func(args ...string) (string, int) {
		joined := strings.Join(args, " ")
		switch args[0] {
		case "new-session":
			for i := 0; i+1 < len(args); i++ {
				if args[i] == "@ide_sw_result_file" {
					resPath = args[i+1]
				}
			}
			return "%10::@10\n%11::::70::38\n", 0
		case "display-popup":
			if resPath != "" {
				_ = dock.WriteSwitcherResult(resPath, dock.SwitcherResult{
					Action: "switch", Target: "proj", Pressed: "enter",
				})
			}
			return "", 0
		case "display-message":
			if strings.Contains(joined, "#{window_id}") && !strings.Contains(joined, "#{@ide_switcher}") {
				return "@10", 0
			}
			vals := []string{"1", "%10", "%11", "", "", "", "", "", "", "@10", "0"}
			return strings.Join(vals, constants.TmuxSep), 0
		case "has-session":
			return "", 0
		}
		return "", 0
	}
	tc := &tmux.Client{Runner: fr}
	snap := &OuterSwitcherSnapshot{
		ServerUp: true, ServerPID: "4242", SockPath: "/tmp/tmux-1000/default",
		ClientW: 120, ClientH: 40, OriginSess: "proj", CurSess: "proj", ClientName: "/dev/pts/1",
		RawIdeSessions: []fleet.RawSession{{
			Sess: "proj", IdeSess: "1", IdeWin: "@1", AIPane: "%1", EdPane: "%2", AICLI: "agy",
		}},
		PaneRows: []fleet.PaneRow{{
			Sess: "proj", WinID: "@1", WinName: "ide", PaneID: "%1", PanePID: "1", Role: "ai", Cmd: "agy",
		}},
		FocusedSessions: map[string]bool{"proj": true},
	}
	rc, ok := RunInteractiveSwitcherSession(tc, RunSwitcherOpts{
		OriginSess: "proj", CurSess: "proj", IdeSelf: "/tmp/ide", FzfBin: fakeFzf,
		Snap: snap, ClientName: "/dev/pts/1", LayoutMode: "3pane", AICLI: "agy",
	})
	if !ok || rc != 0 {
		t.Fatalf("RunInteractiveSwitcherSession = (%d, %v), want (0, true)", rc, ok)
	}
}

func TestRunInteractiveSwitcherSignalCleanupSubprocess(t *testing.T) {
	if os.Getenv("IDE_TEST_SW_SIG") == "1" {
		logFile := os.Getenv("IDE_TEST_SW_LOG")
		fr := &fakeRunner{}
		fr.fn = func(args ...string) (string, int) {
			joined := strings.Join(args, " ")
			if logFile != "" && len(args) > 0 && args[0] == "kill-session" {
				_ = os.WriteFile(logFile, []byte("killed:"+joined+"\n"), 0o600)
			}
			switch args[0] {
			case "new-session":
				return "%10::@10\n%11::::70::38\n", 0
			case "display-popup":
				_ = syscall.Kill(os.Getpid(), syscall.SIGTERM)
				time.Sleep(250 * time.Millisecond)
				return "", 1
			case "display-message":
				if strings.Contains(joined, "#{window_id}") && !strings.Contains(joined, "#{@ide_switcher}") {
					return "@10", 0
				}
				vals := []string{"1", "%10", "%11", "", "", "", "", "", "", "@10", "0"}
				return strings.Join(vals, constants.TmuxSep), 0
			case "has-session":
				return "", 0
			}
			return "", 0
		}
		tc := &tmux.Client{Runner: fr}
		fakeFzf := os.Getenv("IDE_TEST_FAKE_FZF")
		snap := &OuterSwitcherSnapshot{
			ServerUp: true, ServerPID: "4242", SockPath: "/tmp/tmux-1000/default",
			ClientW: 120, ClientH: 40, OriginSess: "proj", CurSess: "proj", ClientName: "/dev/pts/1",
			RawIdeSessions: []fleet.RawSession{{
				Sess: "proj", IdeSess: "1", IdeWin: "@1", AIPane: "%1", EdPane: "%2", AICLI: "agy",
			}},
			PaneRows: []fleet.PaneRow{{
				Sess: "proj", WinID: "@1", WinName: "ide", PaneID: "%1", PanePID: "1", Role: "ai", Cmd: "agy",
			}},
			FocusedSessions: map[string]bool{"proj": true},
		}
		RunInteractiveSwitcherSession(tc, RunSwitcherOpts{
			OriginSess: "proj", CurSess: "proj", IdeSelf: "/tmp/ide", FzfBin: fakeFzf,
			Snap: snap, ClientName: "/dev/pts/1", LayoutMode: "3pane", AICLI: "agy",
		})
		return
	}

	tmp := t.TempDir()
	logFile := filepath.Join(tmp, "cleanup.log")
	fakeFzf := filepath.Join(tmp, "fzf")
	fakeFzfScript := "#!/bin/sh\n" +
		"if [ \"$1\" = \"--version\" ]; then echo '0.56.3'; exit 0; fi\n" +
		"kill -TERM $PPID\nsleep 2\n"
	_ = os.WriteFile(fakeFzf, []byte(fakeFzfScript), 0o755)
	cmd := exec.Command(os.Args[0], "-test.run=^TestRunInteractiveSwitcherSignalCleanupSubprocess$")
	cmd.Env = append(os.Environ(),
		"IDE_TEST_SW_SIG=1",
		"IDE_TEST_SW_LOG="+logFile,
		"IDE_TEST_FAKE_FZF="+fakeFzf,
		"TMUX=/tmp/tmux-1000/default,4242,0",
		"TMUX_PANE=%1",
	)
	err := cmd.Run()
	if err == nil {
		t.Fatal("expected subprocess to terminate from SIGTERM after cleanupSwState")
	}
	if ee, ok := err.(*exec.ExitError); ok {
		ws, ok2 := ee.Sys().(syscall.WaitStatus)
		if !ok2 || !ws.Signaled() || ws.Signal() != syscall.SIGTERM {
			t.Fatalf("expected SIGTERM exit, got %v", ee)
		}
	}
	raw, rerr := os.ReadFile(logFile)
	if rerr != nil || !strings.Contains(string(raw), "killed:") {
		t.Fatalf("expected cleanupSwState kill-session before SIGTERM exit, log=(%q, %v)", string(raw), rerr)
	}
}
