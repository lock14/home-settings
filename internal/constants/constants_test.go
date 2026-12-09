package constants

import (
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSanitizeAndVisibleWidth(t *testing.T) {
	if got := SanitizeNameToken("foo.bar: baz!"); got != "foo-bar--baz" {
		t.Fatalf("SanitizeNameToken = %q, want foo-bar--baz", got)
	}
	if got := SanitizeNameToken("---"); got != "workspace" {
		t.Fatalf("SanitizeNameToken(---) = %q, want workspace", got)
	}
	const wantURL = "https://github.com/lock14/home-settings/pull/1"
	if got := SanitizeHTTPURL("  " + wantURL + "  "); got != wantURL {
		t.Fatalf("SanitizeHTTPURL = %q", got)
	}
	if got := SanitizeHTTPURL("javascript:alert(1)"); got != "" {
		t.Fatalf("SanitizeHTTPURL accepted non-http URL: %q", got)
	}
	if got := SanitizeAgentMsg("\x1b[31mHello\x1b[0m   world\n\t!", 20); got != "Hello world !" {
		t.Fatalf("SanitizeAgentMsg = %q", got)
	}
	if got := VisibleWidth("\x1b[38;2;42;161;152mhello\x1b[0m"); got != 5 {
		t.Fatalf("VisibleWidth = %d, want 5", got)
	}
	if got := VisibleWidth(" ab"); got != 4 {
		t.Fatalf("VisibleWidth(Nerd Font PUA) = %d, want 4", got)
	}
	if got := TruncVisible("abcdef", 4, "…"); got != "abc…" {
		t.Fatalf("TruncVisible = %q, want abc…", got)
	}
}

func TestCharCellWidthAndTruncVisibleControlANSI(t *testing.T) {
	for _, r := range []rune{0x00, 0x07, 0x1b, 0x1f, 0x7f, 0x80, 0x9f} {
		if w := CharCellWidth(r); w != 0 {
			t.Fatalf("CharCellWidth(%#x) = %d, want 0", r, w)
		}
	}
	if w := CharCellWidth('界'); w != 2 || !IsWideEastAsian('界') {
		t.Fatalf("expected wide East Asian width 2, got %d", w)
	}
	if w := CharCellWidth('\u0301'); w != 0 {
		t.Fatalf("CharCellWidth(combining acute) = %d, want 0", w)
	}
	if got := TruncVisible("hello", 0, "…"); got != "" {
		t.Fatalf("TruncVisible(maxW=0) = %q, want empty", got)
	}
	colored := "\x1b[31mhe\x07llo\x1b[0m"
	if got := TruncVisible(colored, 4, "…"); got != "\x1b[31mhel…" {
		t.Fatalf("TruncVisible(ANSI+BEL) = %q, want %q", got, "\x1b[31mhel…")
	}
	if got := StripANSI(colored); got != "he\x07llo" {
		t.Fatalf("StripANSI = %q", got)
	}
	if got := PadVisible("hi", 5); got != "hi   " {
		t.Fatalf("PadVisible = %q", got)
	}
}

func TestCalibratePathAndMiseResolve(t *testing.T) {
	tmp := t.TempDir()
	home := filepath.Join(tmp, "home")
	localBin := filepath.Join(home, ".local", "bin")
	miseShims := filepath.Join(tmp, "mise", "shims")
	v1 := filepath.Join(tmp, "mise", "installs", "fzf", "0.55.0", "bin")
	v2 := filepath.Join(tmp, "mise", "installs", "fzf", "0.60.2", "bin")
	for _, d := range []string{localBin, miseShims, v1, v2} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	for _, d := range []string{miseShims, v1, v2} {
		if err := os.WriteFile(filepath.Join(d, "fzf"), []byte("#!/bin/sh\nexit 0\n"), 0o755); err != nil {
			t.Fatal(err)
		}
	}

	t.Setenv("HOME", home)
	t.Setenv("MISE_DATA_DIR", filepath.Join(tmp, "mise"))
	t.Setenv("PATH", localBin+":"+localBin+"/:"+miseShims)
	t.Setenv("IDE_STRICT_PATH", "0")
	t.Setenv("IDE_FZF_BIN", "")

	CalibratePath()
	parts := strings.Split(os.Getenv("PATH"), string(os.PathListSeparator))
	seen := make(map[string]int)
	for _, p := range parts {
		seen[p]++
		if seen[p] > 1 {
			t.Fatalf("CalibratePath produced duplicate PATH entry %q in %v", p, parts)
		}
	}

	gotFzf := ResolveMiseToolBin("fzf", "", "IDE_FZF_BIN")
	if gotFzf != filepath.Join(v2, "fzf") {
		t.Fatalf("ResolveMiseToolBin(fzf) = %q, want %q", gotFzf, filepath.Join(v2, "fzf"))
	}

	override := filepath.Join(tmp, "custom-fzf")
	if err := os.WriteFile(override, []byte("#!/bin/sh\nexit 0\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("IDE_FZF_BIN", override)
	if got := ResolveMiseToolBin("fzf", "", "IDE_FZF_BIN"); got != override {
		t.Fatalf("ResolveMiseToolBin override = %q, want %q", got, override)
	}

	t.Setenv("HOME", "")
	t.Setenv("PATH", "/usr/bin:/bin:/usr/bin")
	CalibratePath()
	for _, p := range strings.Split(os.Getenv("PATH"), string(os.PathListSeparator)) {
		if p == "/.local/bin" || strings.HasPrefix(p, "/.") {
			t.Fatalf("CalibratePath with empty HOME emitted bogus %q", p)
		}
	}
}

func TestCommonHelpersAndSockets(t *testing.T) {
	tmp := t.TempDir()
	f := filepath.Join(tmp, "exec.sh")
	if err := os.WriteFile(f, []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	if !IsDir(tmp) || IsDir(f) || !IsFile(f) || IsFile(tmp) || !IsExecFile(f) {
		t.Fatal("IsDir/IsFile/IsExecFile assertion failed")
	}
	if FirstNonEmpty("", "a", "b") != "a" || FirstNonEmpty("", "") != "" {
		t.Fatal("FirstNonEmpty mismatch")
	}
	if got := SplitPad("x\ty", "\t", 4); len(got) != 4 || got[0] != "x" || got[3] != "" {
		t.Fatalf("SplitPad = %#v", got)
	}
	if got := SplitPadTrim(" x | y ", "|", 3); len(got) != 3 || got[0] != "x" || got[1] != "y" || got[2] != "" {
		t.Fatalf("SplitPadTrim = %#v", got)
	}
	if ShellQuote("a'b c") != `'a'"'"'b c'` {
		t.Fatalf("ShellQuote = %q", ShellQuote("a'b c"))
	}
	t.Setenv("HOME", tmp)
	if got := ExpandUser("~/sub"); got != filepath.Join(tmp, "sub") {
		t.Fatalf("ExpandUser = %q", got)
	}
	if got := ShortenHome(filepath.Join(tmp, "sub")); got != "~/sub" {
		t.Fatalf("ShortenHome = %q", got)
	}
	words := SplitShellWords(`cmd "arg one" 'two' three`)
	if len(words) != 4 || words[1] != "arg one" || words[2] != "two" {
		t.Fatalf("SplitShellWords = %#v", words)
	}
	if w2 := SplitShellWords(""); len(w2) != 0 {
		t.Fatalf("SplitShellWords(empty) = %#v", w2)
	}
	if !IsSwitcherSessionName("ai-sw-foo") || IsSwitcherSessionName("work") {
		t.Fatal("IsSwitcherSessionName mismatch")
	}
	t.Setenv("TERM", "dumb")
	if UseNerdFonts() {
		t.Fatal("expected TERM=dumb to disable Nerd Fonts")
	}
	if SafeGetwd() == "" {
		t.Fatal("SafeGetwd returned empty")
	}
	sockBase := "/tmp"
	if resolved, err := filepath.EvalSymlinks(sockBase); err == nil && len(resolved) < 32 {
		sockBase = resolved
	}
	sockDir, err := os.MkdirTemp(sockBase, "hs-")
	if err != nil {
		sockDir = tmp
	} else {
		defer func() { _ = os.RemoveAll(sockDir) }()
	}
	sock := filepath.Join(sockDir, "s.sock")
	ln, err := net.Listen("unix", sock)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = ln.Close() }()
	if !IsSocketPath(sock) || !IsLiveSocket(sock) {
		t.Fatal("expected IsSocketPath and IsLiveSocket to report true")
	}
	_ = ln.Close()
	if IsLiveSocket(sock) {
		t.Fatal("expected closed socket to fail IsLiveSocket")
	}
}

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
