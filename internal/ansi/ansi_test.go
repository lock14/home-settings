package ansi

import (
	"strings"
	"testing"
)

func TestSanitizeAndVisibleWidth(t *testing.T) {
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

func TestTruncVisibleStripsOSCAndUseNerdFonts(t *testing.T) {
	// Short string containing OSC 52 must have the non-SGR escape stripped even on fast path.
	raw := "\x1b]52;c;AAAA\x07hi"
	if got := TruncVisible(raw, 40, "…"); strings.Contains(got, "\x1b") || got != "hi" {
		t.Fatalf("TruncVisible(OSC52) = %q, want %q", got, "hi")
	}
	// Valid SGR sequences remain intact.
	sgr := "\x1b[32mok\x1b[0m"
	if got := TruncVisible(sgr, 40, "…"); got != sgr {
		t.Fatalf("TruncVisible(SGR) = %q, want %q", got, sgr)
	}
	t.Setenv("TERM", "dumb")
	if UseNerdFonts() {
		t.Fatal("expected TERM=dumb to disable Nerd Fonts")
	}
}
