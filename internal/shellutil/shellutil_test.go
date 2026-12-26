package shellutil

import "testing"

func TestSanitizeAndStringHelpers(t *testing.T) {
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
	words := SplitShellWords(`cmd "arg one" 'two' three`)
	if len(words) != 4 || words[1] != "arg one" || words[2] != "two" {
		t.Fatalf("SplitShellWords = %#v", words)
	}
	if w2 := SplitShellWords(""); len(w2) != 0 {
		t.Fatalf("SplitShellWords(empty) = %#v", w2)
	}
}
