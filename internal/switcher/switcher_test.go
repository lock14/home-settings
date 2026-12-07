package switcher

import (
	"strings"
	"testing"

	"github.com/lock14/home-settings/internal/constants"
)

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
