package constants

import (
	"path/filepath"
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
