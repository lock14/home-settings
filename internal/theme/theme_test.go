package theme

import (
	"os"
	"path/filepath"
	"testing"
)

func TestHexToFGAndPaletteLoad(t *testing.T) {
	if got := HexToFG("#2AA198", "truecolor", "CYAN"); got != "\x1b[38;2;42;161;152m" {
		t.Fatalf("HexToFG truecolor = %q", got)
	}
	if got := HexToFG("#2AA198", "nocolor", "CYAN"); got != "" {
		t.Fatalf("HexToFG nocolor = %q, want empty", got)
	}
	if got := HexToFG("#2AA198", "16color", "CYAN"); got != "\x1b[36m" {
		t.Fatalf("HexToFG 16color = %q", got)
	}
	if got := HexToFG("#2AA198", "256color", "CYAN"); got == "" {
		t.Fatal("HexToFG 256color returned empty")
	}

	tmpCfg := t.TempDir()
	hsDir := filepath.Join(tmpCfg, "home-settings")
	if err := os.MkdirAll(hsDir, 0o755); err != nil {
		t.Fatal(err)
	}
	themeFile := filepath.Join(hsDir, "active-theme.theme")
	if err := os.WriteFile(themeFile, []byte("CYAN=\"#88C0D0\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("XDG_CONFIG_HOME", tmpCfg)
	t.Setenv("NO_COLOR", "")
	t.Setenv("TERM", "xterm-256color")
	t.Setenv("COLORTERM", "truecolor")

	hexMap, escMap := LoadActivePalette()
	if hexMap["CYAN"] != "#88C0D0" {
		t.Fatalf("LoadActivePalette CYAN = %q, want #88C0D0", hexMap["CYAN"])
	}
	if escMap["CYAN"] != "\x1b[38;2;136;192;208m" {
		t.Fatalf("escMap CYAN = %q", escMap["CYAN"])
	}
}

func TestFourTierColorAndFzfDegradation(t *testing.T) {
	cases := []struct {
		noColor   string
		colorTerm string
		term      string
		wantTier  string
		wantPfx   string
	}{
		{"1", "truecolor", "xterm-256color", "nocolor", "--no-color "},
		{"", "", "dumb", "mono", "--color=bw "},
		{"", "", "screen-256color", "256color", "--color="},
		{"", "256color", "xterm-256color", "256color", "--color="},
		{"", "", "xterm", "16color", "--color="},
		{"", "truecolor", "xterm-256color", "truecolor", "--color="},
	}
	for _, tc := range cases {
		t.Setenv("NO_COLOR", tc.noColor)
		t.Setenv("COLORTERM", tc.colorTerm)
		t.Setenv("TERM", tc.term)
		if got := DetectColorTier(); got != tc.wantTier {
			t.Fatalf("DetectColorTier(%+v) = %q, want %q", tc, got, tc.wantTier)
		}
		hexMap, _ := LoadActivePalette()
		fzfEnv := BuildFzfEnv(hexMap, nil)
		opts := fzfEnv["FZF_DEFAULT_OPTS"]
		if len(opts) < len(tc.wantPfx) || opts[:len(tc.wantPfx)] != tc.wantPfx {
			t.Fatalf("FZF_DEFAULT_OPTS(%s) = %q, want prefix %q", tc.wantTier, opts, tc.wantPfx)
		}
	}
}
