package tmux

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/lock14/home-settings/internal/constants"
)

type fakeRunner struct {
	calls  [][]string
	inputs [][]byte
	fn     func(args ...string) (string, int)
}

func (f *fakeRunner) Run(args ...string) (string, int) {
	f.calls = append(f.calls, append([]string(nil), args...))
	if f.fn != nil {
		return f.fn(args...)
	}
	return "", 0
}

func (f *fakeRunner) RunWithInput(in []byte, args ...string) (string, int) {
	f.inputs = append(f.inputs, append([]byte(nil), in...))
	return f.Run(args...)
}

func TestIsIdeSessionMetaAndFocusedClient(t *testing.T) {
	if !IsIdeSessionMeta("home-settings", "1", "", "") {
		t.Fatal("expected managed session to match")
	}
	if IsIdeSessionMeta("ai-sw-10-20", "1", "", "") {
		t.Fatal("switcher popup must not match as IDE session")
	}
	if IsIdeSessionMeta("plain", "", "", "") {
		t.Fatal("plain tmux session must not match")
	}

	cl := &Client{Runner: &fakeRunner{fn: func(args ...string) (string, int) {
		if len(args) > 0 && args[0] == "list-clients" {
			return "attached,focused\n", 0
		}
		if len(args) > 0 && args[0] == "display-message" {
			return strings.Join([]string{"4242", "demo", "1", "", "@1"}, constants.TmuxSep), 0
		}
		return "", 1
	}}}
	if !cl.SessionHasFocusedClient("demo") {
		t.Fatal("expected focused client")
	}
	t.Setenv("TMUX", "/tmp/tmux-1000/default,4242,0")
	t.Setenv("TMUX_PANE", "%1")
	if got := cl.CurrentIdeSession(); got != "demo" {
		t.Fatalf("CurrentIdeSession = %q, want demo", got)
	}
}

func TestTmuxOpsResolutionAndVars(t *testing.T) {
	tmp := t.TempDir()
	wsDir := filepath.Join(tmp, "repo")
	subDir := filepath.Join(wsDir, "pkg")
	if err := os.MkdirAll(subDir, 0o755); err != nil {
		t.Fatal(err)
	}
	opts := map[string]string{
		"@ide_session": "1",
		"@ide_workdir": wsDir,
		"@ide_ai_cli":  "claude",
	}
	r := &fakeRunner{}
	r.fn = func(args ...string) (string, int) {
		joined := strings.Join(args, " ")
		switch args[0] {
		case "has-session":
			if strings.Contains(joined, "=demo") {
				return "", 0
			}
			return "", 1
		case "list-sessions":
			return "demo\n", 0
		case "show-options":
			for _, a := range args {
				if v, ok := opts[a]; ok {
					return v, 0
				}
			}
			return "", 0
		case "set-option":
			for i := 0; i+1 < len(args); i++ {
				if strings.HasPrefix(args[i], "@ide_") {
					opts[args[i]] = args[i+1]
				}
			}
			return "", 0
		case "display-message":
			switch {
			case strings.Contains(joined, "#{@ide_session}"):
				return strings.Join([]string{"demo", "1", "", "", "", "@1", ""}, constants.TmuxSep), 0
			case strings.Contains(joined, "#{@ide_sw_docked_sess}"):
				return strings.Join([]string{"demo", "", "/dev/pts/1", "/tmp/sw.res"}, constants.TmuxSep), 0
			case strings.Contains(joined, "#{window_id}") && strings.Contains(joined, "#{session_name}"):
				return "@1" + constants.TmuxSep + "ide" + constants.TmuxSep + "demo", 0
			case strings.Contains(joined, "#{window_name}"):
				return "ide" + constants.TmuxSep + "demo", 0
			case strings.Contains(joined, "#{pane_id}"):
				return "%2", 0
			case strings.Contains(joined, "#{window_id}"):
				return "@1", 0
			}
		case "list-clients":
			if strings.Contains(joined, "#{client_session}") {
				return "100\t/dev/pts/1\tdemo\t1\n", 0
			}
			return "100\t/dev/pts/1\n", 0
		case "list-panes":
			return "%1\tai\n%2\teditor\n", 0
		case "list-windows":
			return "@1\tide\n@9\t_ide_park_ai\n", 0
		}
		return "", 0
	}
	cl := &Client{Runner: r}
	if !cl.CheckIsIdeSession("demo") {
		t.Fatal("expected demo to be IDE session")
	}
	ds, sc, srf := cl.ResolveSwitcherContext("ai-sw-1-2")
	if ds != "demo" || sc != "/dev/pts/1" || srf != "/tmp/sw.res" {
		t.Fatalf("ResolveSwitcherContext = (%q, %q, %q)", ds, sc, srf)
	}
	if got := cl.ResolveTargetSession("demo"); got != "demo" {
		t.Fatalf("ResolveTargetSession = %q", got)
	}
	if got := cl.GetIdeVar("demo", "@ide_ai_cli", "IDE_AI_CLI"); got != "claude" {
		t.Fatalf("GetIdeVar = %q", got)
	}
	cl.SetIdeVar("demo", "@ide_ai_cli", "", "codex")
	cl.SetIdeVars("demo", []IdeVarPair{{Opt: "@ide_mode", Env: "IDE_MODE", Val: "3pane"}})
	if opts["@ide_ai_cli"] != "codex" || opts["@ide_mode"] != "3pane" {
		t.Fatalf("SetIdeVar/SetIdeVars did not update opts: %+v", opts)
	}
	if got := cl.NormalizePaneCWD("/repo/pkg", "demo", "", "", ""); got != subDir {
		t.Fatalf("NormalizePaneCWD = %q, want %q", got, subDir)
	}
	if !cl.PaneExists("%2") || !cl.WindowExists("@1") || !cl.PaneInWin("%2", "@1") {
		t.Fatal("PaneExists/WindowExists/PaneInWin mismatch")
	}
	if cl.PaneIsParked("%2", "@1") {
		t.Fatal("PaneIsParked should be false for active win")
	}
	if mw := cl.ResolveMainWin("demo", "%2", "%1", ""); mw != "@1" {
		t.Fatalf("ResolveMainWin = %q, want @1", mw)
	}
	if ep := cl.ResolveRolePane("demo", "editor", "@ide_editor_pane", ""); ep != "%2" {
		t.Fatalf("ResolveRolePane = %q, want %%2", ep)
	}
	if mc := cl.MostRecentClient("demo"); mc != "/dev/pts/1" {
		t.Fatalf("MostRecentClient = %q", mc)
	}
	if ac := cl.ResolveActiveClient("demo"); ac != "/dev/pts/1" {
		t.Fatalf("ResolveActiveClient = %q", ac)
	}
	if !strings.Contains(MissingSessionMsg("foo"), "foo") {
		t.Fatal("MissingSessionMsg missing session name")
	}
	if got := cl.ResolveTargetSession("ai-sw-1-2"); got != "demo" {
		t.Fatalf("ResolveTargetSession(ai-sw-1-2) = %q, want demo", got)
	}
	if got := cl.ResolveTargetSession(wsDir); got != "repo" {
		t.Fatalf("ResolveTargetSession(wsDir) = %q, want repo", got)
	}
	t.Setenv("WAYLAND_DISPLAY", "wayland-0")
	t.Setenv("DISPLAY", "")
	cl.DiscoverDisplayEnv("demo", true)
}

func TestDesktopClipboardDisplayAndEnsureConf(t *testing.T) {
	home := t.TempDir()
	binDir := filepath.Join(home, "bin")
	if err := os.MkdirAll(binDir, 0o755); err != nil {
		t.Fatal(err)
	}
	clipLog := filepath.Join(home, "clip.txt")
	clipTool := filepath.Join(binDir, "xsel")
	xselScript := "#!/bin/sh\ncase \"$1\" in -o*) printf 'pasted-clip';; *) cat > \"" + clipLog + "\";; esac\n"
	_ = os.WriteFile(clipTool, []byte(xselScript), 0o755)
	fakeTmux := filepath.Join(binDir, "tmux")
	_ = os.WriteFile(fakeTmux, []byte("#!/bin/sh\nexit 0\n"), 0o755)
	browserLog := filepath.Join(home, "browser.txt")
	fakeBrowser := filepath.Join(binDir, "mybrowser")
	_ = os.WriteFile(fakeBrowser, []byte("#!/bin/sh\nprintf '%s' \"$1\" > \""+browserLog+"\"\n"), 0o755)

	t.Setenv("HOME", home)
	xdgCfg := filepath.Join(home, ".config")
	t.Setenv("XDG_CONFIG_HOME", xdgCfg)
	t.Setenv("PATH", binDir+":/usr/bin:/bin")
	t.Setenv("DISPLAY", ":0")
	t.Setenv("WAYLAND_DISPLAY", "")
	t.Setenv("SSH_CONNECTION", "")
	t.Setenv("SSH_TTY", "")
	t.Setenv("SSH_CLIENT", "")
	t.Setenv("TMUX", "/tmp/tmux-1000/default,42,0")
	t.Setenv("IDE_BROWSER", fakeBrowser)

	tmuxConf := filepath.Join(home, ".tmux.conf")
	if err := os.WriteFile(tmuxConf, []byte("set -g status on\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	hsDir := filepath.Join(xdgCfg, "home-settings")
	if err := os.MkdirAll(filepath.Join(hsDir, "active", "ghostty"), 0o755); err != nil {
		t.Fatal(err)
	}
	_ = os.WriteFile(filepath.Join(hsDir, "active-theme.theme"), []byte("THEME_ID=\"solarized-dark\"\n"), 0o644)
	_ = os.WriteFile(filepath.Join(hsDir, "tmux-theme.conf"), []byte(TmuxThemeV2Header+"\n"), 0o644)
	if !IsV2TmuxThemeConf(filepath.Join(hsDir, "tmux-theme.conf")) {
		t.Fatal("expected IsV2TmuxThemeConf true")
	}
	if ConfDiskVersion(tmuxConf) == "" {
		t.Fatal("expected non-empty ConfDiskVersion")
	}

	r := &fakeRunner{}
	cl := &Client{Runner: r}
	cl.EnsureServerTmuxConf(EnsureConfOpts{ForceReload: true})
	var sawSource bool
	for _, c := range r.calls {
		if len(c) > 0 && c[0] == "source-file" {
			sawSource = true
		}
	}
	if !sawSource {
		t.Fatalf("expected source-file call, got %v", r.calls)
	}
	if cl.OpenBrowserURL("ftp://bad.example.com", "") {
		t.Fatal("expected non-http URL rejected")
	}
	if !cl.OpenBrowserURL("https://example.com/docs", "") {
		t.Fatal("expected IDE_BROWSER OpenBrowserURL true")
	}
	t.Setenv("WAYLAND_DISPLAY", "wayland-0")
	t.Setenv("DISPLAY", "")
	cl.DiscoverDisplayEnv("", false)
	t.Setenv("DISPLAY", ":0")
	t.Setenv("WAYLAND_DISPLAY", "")
	cl.CopyToSystemClipboard(strings.NewReader("hello-clip"), "")
	raw, err := os.ReadFile(clipLog)
	if err != nil || string(raw) != "hello-clip" {
		t.Fatalf("clipLog = (%q, %v)", string(raw), err)
	}
	cl.PasteFromSystemClipboard("%2")
	var sawPaste bool
	for _, c := range r.calls {
		if len(c) > 0 && c[0] == "paste-buffer" {
			sawPaste = true
		}
	}
	if !sawPaste {
		t.Fatalf("expected paste-buffer in %v", r.calls)
	}
	t.Setenv("SSH_CONNECTION", "1.2.3.4 22 5.6.7.8 22")
	if !cl.IsSSHSession("") {
		t.Fatal("expected IsSSHSession true under SSH_CONNECTION")
	}
	_, rc := cl.RunInput([]byte("payload"), "load-buffer", "-")
	if rc != 0 || len(r.inputs) == 0 || string(r.inputs[len(r.inputs)-1]) != "payload" {
		t.Fatalf("RunInput mismatch: rc=%d inputs=%v", rc, r.inputs)
	}
}

func TestEscapeTmuxFormatAndLongLivedCmd(t *testing.T) {
	got := EscapeTmuxFormat("url #(id) %20 \x1b]52;c;abcd\x07ok")
	if strings.Contains(got, "\x1b") || strings.Contains(got, "\x07") {
		t.Fatalf("EscapeTmuxFormat kept escape sequence: %q", got)
	}
	if !strings.Contains(got, "##(id)") || !strings.Contains(got, "%%20") {
		t.Fatalf("EscapeTmuxFormat did not escape #/%%: %q", got)
	}
	if !isLongLivedTmuxCmd([]string{"display-popup", "-E", "sh"}) {
		t.Fatal("expected display-popup to be long-lived")
	}
	if !isLongLivedTmuxCmd([]string{"-L", "sock", "wait-for", "ch"}) {
		t.Fatal("expected wait-for to be long-lived")
	}
	if !isLongLivedTmuxCmd([]string{"attach-session", "-t", "=ws"}) {
		t.Fatal("expected interactive attach-session to be long-lived")
	}
	if isLongLivedTmuxCmd([]string{"attach-session", "-t", "=ws", "-c", "/tmp"}) {
		t.Fatal("expected attach-session -c to have timeout")
	}
	if isLongLivedTmuxCmd([]string{"display-message", "-p", "#{pane_id}"}) {
		t.Fatal("expected display-message to have timeout")
	}
}
