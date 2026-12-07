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
}
