package tmux

import (
	"strings"
	"testing"

	"github.com/lock14/home-settings/internal/constants"
)

type fakeRunner struct {
	fn func(args ...string) (string, int)
}

func (f fakeRunner) Run(args ...string) (string, int) { return f.fn(args...) }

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

	cl := &Client{Runner: fakeRunner{fn: func(args ...string) (string, int) {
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
