package sessions

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/lock14/home-settings/internal/constants"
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

func TestNextAttentionAndBuildSessionsLines(t *testing.T) {
	t.Setenv("TMUX", "")
	t.Setenv("TMUX_PANE", "")
	t.Setenv("IDE_CLIENT", "")

	sFields := make([]string, len(fleet.SessionFmtFields))
	sFields[0] = "proj-attn"
	sFields[4] = "1"
	sFields[6] = "@1"
	sFields[7] = "%1"
	sFields[8] = "%2"
	sFields[9] = "agy"
	sFields[12] = "approval"
	sFields[13] = "1"
	sFields[14] = "100"
	pFields := make([]string, len(fleet.PaneFmtFields))
	pFields[0] = "proj-attn"
	pFields[1] = "@1"
	pFields[2] = "ide"
	pFields[3] = "%1"
	pFields[4] = "1"
	pFields[5] = "1"
	pFields[6] = "1"
	pFields[8] = "ai"
	pFields[10] = "agy"

	sep := constants.TmuxSep
	fr := &fakeRunner{}
	fr.fn = func(args ...string) (string, int) {
		joined := strings.Join(args, " ")
		switch args[0] {
		case "list-sessions":
			if strings.Contains(joined, "SESS"+sep) {
				return "SESS" + sep + strings.Join(sFields, sep) + "\n" +
					"PANE" + sep + strings.Join(pFields, sep) + "\n", 0
			}
			return "proj-attn\n", 0
		case "has-session":
			return "", 0
		case "display-message":
			if strings.Contains(joined, "#{@ide_session}") {
				return strings.Join([]string{"proj-attn", "1", "", "%1", "", "@1", ""}, sep), 0
			}
			return "proj-attn", 0
		case "list-clients":
			return "100\t/dev/pts/1\tproj-attn\t1\n", 0
		}
		return "", 0
	}
	tc := &tmux.Client{Runner: fr}

	rows := BuildSessionsLines(tc, "proj-attn")
	if len(rows) != 1 || !strings.HasPrefix(rows[0], "proj-attn\t") {
		t.Fatalf("BuildSessionsLines = %#v", rows)
	}

	var stdout, stderr bytes.Buffer
	if rc := NextAttention(tc, "proj-attn", &stdout, &stderr); rc != 0 {
		t.Fatalf("NextAttention = %d (%s)", rc, stderr.String())
	}

	if got := uiHintSepForEnv(map[string]string{"TERM": "dumb"}); got != " | " {
		t.Fatalf("uiHintSepForEnv(dumb) = %q, want ' | '", got)
	}
	if got := uiHintSepForEnv(map[string]string{"TERM": "xterm-256color"}); got != " · " {
		t.Fatalf("uiHintSepForEnv(xterm) = %q", got)
	}

	tmp := t.TempDir()
	proj := filepath.Join(tmp, "alpha")
	_ = os.MkdirAll(proj, 0o755)
	fakeZoxide := filepath.Join(tmp, "zoxide")
	_ = os.WriteFile(fakeZoxide, []byte("#!/bin/sh\necho \""+proj+"\"\n"), 0o755)
	t.Setenv("HOME", tmp)
	t.Setenv("IDE_ZOXIDE_BIN", fakeZoxide)
	t.Setenv("IDE_WORKSPACE_DIRS", proj)
	t.Setenv("IDE_WORKSPACE_PARENT", tmp)
	t.Setenv("IDE_LINK_RULES", filepath.Join(tmp, "missing-links.sh"))
	dirs := CollectLauncherDirs()
	if len(dirs) == 0 {
		t.Fatal("expected CollectLauncherDirs non-empty")
	}

	// Non-interactive RunNewWorkspaceCommand with invalid traversal vs valid creation (detachMode=true)
	if rc := RunNewWorkspaceCommand(tc, LaunchOpts{TargetArg: "../bad"}, &stderr); rc != 1 {
		t.Fatalf("RunNewWorkspaceCommand(../bad) = %d, want 1", rc)
	}
	notifyTmuxOrStdout(tc, "hello", "", "", &stdout)
	if !strings.Contains(stdout.String(), "hello") {
		t.Fatalf("notifyTmuxOrStdout stdout = %q", stdout.String())
	}
	fakeFzf := filepath.Join(tmp, "fzf")
	_ = os.WriteFile(fakeFzf, []byte("#!/bin/sh\necho enter\necho 'proj-attn\trow'\n"), 0o755)
	t.Setenv("IDE_FZF_BIN", fakeFzf)
	t.Setenv("IDE_IN_POPUP", "0")
	t.Setenv("IDE_NO_POPUP", "1")
	if rc := RunSessionsPicker(tc, LaunchOpts{IdeSelf: "/tmp/ide", DetachOnly: true}, &stdout, &stderr); rc != 0 {
		t.Fatalf("RunSessionsPicker rc = %d, want 0 (stderr=%s)", rc, stderr.String())
	}
	if rc := RunAgentCommand(tc, "claude", "proj-attn", "/tmp/ide", &stderr); rc != 0 {
		t.Fatalf("RunAgentCommand rc = %d, want 0 (stderr=%s)", rc, stderr.String())
	}
}
