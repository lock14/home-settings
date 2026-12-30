package fleet

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"

	"github.com/lock14/home-settings/internal/constants"
	"github.com/lock14/home-settings/internal/tmux"
)

func TestParseHookEventAndQuotaDetection(t *testing.T) {
	ev := ParseHookEvent(
		`{"terminationReason":"ERROR","error":"HTTP/2 429 rate limit exceeded","conversationId":"c1"}`,
		nil,
	)
	if !ev.HasPayload || !ev.IsQuotaError || ev.ConversationID != "c1" || ev.IsChild {
		t.Fatalf("unexpected quota event: %+v", ev)
	}

	child := ParseHookEvent(`{"conversationId":"sub-1","parentConversationId":"root-1","message":"done"}`, nil)
	if !child.IsChild {
		t.Fatalf("expected child conversation to be filtered")
	}

	notIdle := ParseHookEvent(`{"fullyIdle":false,"terminationReason":"SUCCESS"}`, nil)
	if notIdle.FullyIdle == nil || *notIdle.FullyIdle {
		t.Fatalf("expected fullyIdle=false")
	}

	canceled := ParseHookEvent(`{"terminationReason":"USER_CANCELED"}`, nil)
	if canceled.NotifType != "user_canceled" {
		t.Fatalf("expected user_canceled notif type, got %q", canceled.NotifType)
	}

	truncated := ParseHookEvent(
		`{"conversationId":"c2","terminationReason":"ERROR","error":"RESOURCE_EXHAUSTED: quota","extra":"trunc`,
		nil,
	)
	if !truncated.IsQuotaError || truncated.ConversationID != "c2" {
		t.Fatalf("expected regex fallback on truncated payload: %+v", truncated)
	}

	raw429 := `{"terminationReason":"ERROR","error":"Rate limit exceeded (429)","last-assistant-message":"Retry soon"`
	rate429 := ParseHookEvent(raw429, nil)
	if !rate429.IsQuotaError || rate429.Msg != "Retry soon" {
		t.Fatalf("expected 429 + last-assistant-message fallback: %+v", rate429)
	}
	nonQuota429 := ParseHookEvent(`{"terminationReason":"ERROR","error":"Port 429 failed to bind"}`, nil)
	if nonQuota429.IsQuotaError {
		t.Fatalf("unexpected quota classification on non-rate-limit 429: %+v", nonQuota429)
	}

	for _, raw := range []string{
		`{"last_assistant_message":"snake msg",`,
		`{"summary":"sum msg",`,
		`{"title":"title msg",`,
	} {
		if ev := ParseHookEvent(raw, nil); ev.Msg == "" {
			t.Fatalf("expected fallback message extracted from %q", raw)
		}
	}

	pr, pw, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = pw.Close() }()
	_, _ = pw.WriteString(`{"message":"partial"}`)
	out := drainReaderWithTimeout(pr, 4096, 8192, 1024)
	if !strings.Contains(out, "partial") {
		t.Fatalf("drainReaderWithTimeout = %q", out)
	}
}

func TestIsNonForegroundConversationFlock(t *testing.T) {
	tmp := t.TempDir()
	pres := filepath.Join(tmp, "presence")
	if err := os.MkdirAll(pres, 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("IDE_PROC_ROOT", filepath.Join(tmp, "no-proc"))

	heldPath := filepath.Join(pres, "fg-conv.lock")
	if err := os.WriteFile(heldPath, []byte("1"), 0o600); err != nil {
		t.Fatal(err)
	}
	f, err := os.OpenFile(heldPath, os.O_RDWR, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = syscall.Flock(int(f.Fd()), syscall.LOCK_UN) }()

	if IsNonForegroundConversation("fg-conv", tmp) {
		t.Fatal("expected exclusively locked conversation to be foreground")
	}
	if !IsNonForegroundConversation("bg-conv", tmp) {
		t.Fatal("expected unlocked/missing conversation to be non-foreground")
	}
}

type mockTmuxRunner struct {
	calls [][]string
	reply func(args []string) (string, int)
}

func (m *mockTmuxRunner) Run(args ...string) (string, int) {
	m.calls = append(m.calls, append([]string{}, args...))
	if m.reply != nil {
		return m.reply(args)
	}
	return "", 0
}

func TestSetAgentStateAndAckLifecycle(t *testing.T) {
	t.Setenv("IDE_NOTIFY", "0")
	t.Setenv("IDE_SKIP_CHECKTIME", "1")
	t.Setenv("IDE_LINK_RULES", filepath.Join(t.TempDir(), "none.sh"))

	sep := constants.TmuxSep
	runner := &mockTmuxRunner{
		reply: func(args []string) (string, int) {
			if len(args) > 0 && args[0] == "display-message" {
				// InspectSessionAIView response: unfocused detached session
				cols := make([]string, 22)
				cols[0] = "demo"
				cols[1] = "0"
				cols[2] = "1"
				cols[11] = "%1"
				cols[13] = "running"
				cols[14] = "0"
				cols[17] = "agy"
				return strings.Join(cols, sep), 0
			}
			return "", 0
		},
	}
	tc := &tmux.Client{Runner: runner}
	var errBuf bytes.Buffer
	rc := SetAgentState(tc, "approval", "demo", "Approve bash command", nil, "", &errBuf)
	if rc != 0 {
		t.Fatalf("SetAgentState rc=%d err=%s", rc, errBuf.String())
	}
	foundSet := false
	for _, c := range runner.calls {
		joined := strings.Join(c, " ")
		if strings.Contains(joined, "@ide_ai_state approval") && strings.Contains(joined, "@ide_ai_attn 1") {
			foundSet = true
		}
	}
	if !foundSet {
		t.Fatalf("expected @ide_ai_state approval and @ide_ai_attn 1 write, calls=%v", runner.calls)
	}

	// AckAISession + PrintList (plain & json) + QuerySnapshot + FormatSwitcherPaneLabel
	tmp := t.TempDir()
	sFields := make([]string, len(SessionFmtFields))
	sFields[0] = "demo"
	sFields[4] = "1"
	sFields[9] = "agy"
	sFields[10] = tmp
	sFields[11] = tmp
	sFields[12] = "done"
	sFields[13] = "1"
	sFields[17] = "Ready"
	pFields := make([]string, len(PaneFmtFields))
	pFields[0] = "demo"
	pFields[1] = "@1"
	pFields[2] = "ide"
	pFields[3] = "%1"
	pFields[4] = "1"
	pFields[5] = "1"
	pFields[6] = "1"
	pFields[8] = "ai"
	pFields[9] = tmp
	pFields[10] = "agy"

	listRunner := &mockTmuxRunner{
		reply: func(args []string) (string, int) {
			joined := strings.Join(args, " ")
			switch args[0] {
			case "has-session":
				return "", 0
			case "list-sessions":
				if strings.Contains(joined, "SESS"+sep) {
					return "SESS" + sep + strings.Join(sFields, sep) + "\n" +
						"PANE" + sep + strings.Join(pFields, sep) + "\n", 0
				}
				return "demo\n", 0
			case "display-message":
				if strings.Contains(joined, "#{@ide_ai_state}") {
					return strings.Join([]string{"done", "1", "100", "100", "Ready", "%1", "1", "agy"}, sep), 0
				}
				return "demo", 0
			}
			return "", 0
		},
	}
	tcList := &tmux.Client{Runner: listRunner}
	var outBuf bytes.Buffer
	if rc := PrintList(tcList, &outBuf, true, false, false); rc != 0 || !strings.Contains(outBuf.String(), "demo") {
		t.Fatalf("PrintList(plain) rc=%d out=%q", rc, outBuf.String())
	}
	outBuf.Reset()
	rcJSON := PrintList(tcList, &outBuf, false, true, false)
	if rcJSON != 0 || !strings.Contains(outBuf.String(), `"session": "demo"`) {
		t.Fatalf("PrintList(json) rc=%d out=%q", rcJSON, outBuf.String())
	}
	outBuf.Reset()
	if rc := PrintList(tcList, &outBuf, false, false, true); rc != 0 || !strings.Contains(outBuf.String(), "demo") {
		t.Fatalf("PrintList(table) rc=%d out=%q", rc, outBuf.String())
	}
	if rc := AckAISession(tcList, []string{"demo"}, false, true, false); rc != 0 {
		t.Fatalf("AckAISession = %d", rc)
	}
	if lbl := FormatSwitcherPaneLabel("demo", "agy", "ATTN"); !strings.Contains(lbl, "demo") {
		t.Fatalf("FormatSwitcherPaneLabel = %q", lbl)
	}
	if badge := MapRawAIStateBadge("approval", "1"); badge == "" {
		t.Fatal("expected non-empty MapRawAIStateBadge")
	}
}

func TestClassifyFromSnapshotPreservesUnfocusedDoneAttention(t *testing.T) {
	unfocusedRunner := &mockTmuxRunner{
		reply: func(args []string) (string, int) {
			if len(args) > 0 && args[0] == "list-clients" {
				return "attached\n", 0
			}
			return "", 0
		},
	}
	tcUnfocused := &tmux.Client{Runner: unfocusedRunner}
	rawSess := []RawSession{{
		Sess: "alpha-ws", IdeSess: "1", Attached: "1", IdeWin: "@1",
		AIPane: "%1", EdPane: "%2", AICLI: "agy",
		AIState: "done", AIAttn: "1", AIStateTS: "100", AIAttnTS: "100",
	}}
	panes := []PaneRow{{
		Sess: "alpha-ws", WinID: "@1", WinName: "ide", PaneID: "%1",
		PanePID: "101", PaneActive: "1", WinActive: "1", Role: "ai", Cmd: "agy",
	}}

	entries := ClassifyFromSnapshot(
		tcUnfocused, rawSess, panes, false, "", 105, map[int]bool{101: true},
	)
	if len(entries) != 1 || entries[0].State != "DONE" || !entries[0].NeedsAttn {
		t.Fatalf("expected DONE + NeedsAttn=true for unfocused attached client, got %+v", entries)
	}
	for _, c := range unfocusedRunner.calls {
		if strings.Contains(strings.Join(c, " "), "@ide_ai_state idle") {
			t.Fatalf("must not auto-ack unfocused attached client: %v", unfocusedRunner.calls)
		}
	}

	focusedRunner := &mockTmuxRunner{
		reply: func(args []string) (string, int) {
			if len(args) > 0 && args[0] == "list-clients" {
				return "attached,focused\n", 0
			}
			return "", 0
		},
	}
	tcFocused := &tmux.Client{Runner: focusedRunner}
	focusedEntries := ClassifyFromSnapshot(
		tcFocused, rawSess, panes, false, "", 105, map[int]bool{101: true},
	)
	if len(focusedEntries) != 1 || focusedEntries[0].State != "IDLE" || focusedEntries[0].NeedsAttn {
		t.Fatalf("expected IDLE + NeedsAttn=false for focused attached client, got %+v", focusedEntries)
	}
}

func TestClassifyReadOnlySkipsMutations(t *testing.T) {
	runner := &mockTmuxRunner{
		reply: func(args []string) (string, int) {
			if len(args) > 0 && args[0] == "list-clients" {
				return "attached,focused\n", 0
			}
			return "", 0
		},
	}
	tc := &tmux.Client{Runner: runner}
	rawSess := []RawSession{{
		Sess: "alpha-ws", IdeSess: "1", Attached: "1", IdeWin: "@1",
		AIPane: "%1", EdPane: "%2", AICLI: "agy",
		AIState: "done", AIAttn: "1", AIStateTS: "100", AIAttnTS: "100",
		QuitErr: "stale quit err",
	}}
	panes := []PaneRow{{
		Sess: "alpha-ws", WinID: "@1", WinName: "ide", PaneID: "%1",
		PanePID: "101", PaneActive: "1", WinActive: "1", Role: "ai", Cmd: "bash",
	}}
	entries := ClassifyWithOpts(tc, ClassifyOpts{
		ReadOnly:          true,
		HasSnapshot:       true,
		RawSessions:       rawSess,
		PaneRows:          panes,
		NowTS:             105,
		AlivePIDsOverride: map[int]bool{},
	})
	if len(entries) != 1 || entries[0].State != "SHELL" {
		t.Fatalf("expected SHELL state for exited AI, got %+v", entries)
	}
	for _, c := range runner.calls {
		if len(c) > 0 && (c[0] == "set-option" || c[0] == "refresh-client") {
			t.Fatalf("ReadOnly classify mutated tmux state: %v", runner.calls)
		}
	}
}

func TestSetAgentStateSnapshotsJJOnTurnBoundaries(t *testing.T) {
	tmp := t.TempDir()
	fakeBin := filepath.Join(tmp, "bin")
	if err := os.MkdirAll(fakeBin, 0o755); err != nil {
		t.Fatal(err)
	}
	repo := filepath.Join(tmp, "repo")
	if err := os.MkdirAll(filepath.Join(repo, ".jj"), 0o755); err != nil {
		t.Fatal(err)
	}
	logFile := filepath.Join(tmp, "jj.log")
	mockJJ := "#!/bin/sh\nprintf '%s\\n' \"$*\" >> \"" + logFile + "\"\nexit 0\n"
	if err := os.WriteFile(filepath.Join(fakeBin, "jj"), []byte(mockJJ), 0o755); err != nil {
		t.Fatal(err)
	}

	t.Setenv("PATH", fakeBin+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("IDE_NOTIFY", "0")
	t.Setenv("IDE_SKIP_CHECKTIME", "1")
	t.Setenv("IDE_JJ_AUTO_SNAPSHOT", "1")
	t.Setenv("IDE_SKIP_JJ_SNAPSHOT", "0")
	t.Setenv("IDE_LINK_RULES", filepath.Join(tmp, "none.sh"))

	sep := constants.TmuxSep
	curState := "idle"
	runner := &mockTmuxRunner{
		reply: func(args []string) (string, int) {
			if len(args) > 0 && args[0] == "display-message" {
				cols := make([]string, 22)
				cols[0] = "demo"
				cols[1] = "0"
				cols[2] = "1"
				cols[11] = "%1"
				cols[13] = curState
				cols[14] = "0"
				cols[17] = "agy"
				cols[18] = repo
				return strings.Join(cols, sep), 0
			}
			return "", 0
		},
	}
	tc := &tmux.Client{Runner: runner}
	var errBuf bytes.Buffer

	countCalls := func() int {
		raw, err := os.ReadFile(logFile)
		if err != nil {
			return 0
		}
		n := 0
		for _, ln := range strings.Split(strings.TrimSpace(string(raw)), "\n") {
			if ln != "" {
				n++
			}
		}
		return n
	}

	// idle -> running snapshots once.
	if rc := SetAgentState(tc, "running", "demo", "", nil, "", &errBuf); rc != 0 {
		t.Fatalf("running rc=%d err=%s", rc, errBuf.String())
	}
	if got := countCalls(); got != 1 {
		t.Fatalf("idle->running snapshot count = %d, want 1", got)
	}

	// running -> running must NOT re-snapshot.
	curState = "running"
	if rc := SetAgentState(tc, "running", "demo", "", nil, "", &errBuf); rc != 0 {
		t.Fatalf("repeat running rc=%d err=%s", rc, errBuf.String())
	}
	if got := countCalls(); got != 1 {
		t.Fatalf("running->running snapshot count = %d, want 1", got)
	}

	// running -> done snapshots again.
	if rc := SetAgentState(tc, "done", "demo", "ok", nil, "", &errBuf); rc != 0 {
		t.Fatalf("done rc=%d err=%s", rc, errBuf.String())
	}
	if got := countCalls(); got != 2 {
		t.Fatalf("running->done snapshot count = %d, want 2", got)
	}
}
