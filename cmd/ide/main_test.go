package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestIsPosLineArg(t *testing.T) {
	for _, good := range []string{"1", "42", "+10", "+999"} {
		if !isPosLineArg(good) {
			t.Errorf("isPosLineArg(%q) = false, want true", good)
		}
	}
	for _, bad := range []string{"", "0", "+0", "-5", "abc", "+abc"} {
		if isPosLineArg(bad) {
			t.Errorf("isPosLineArg(%q) = true, want false", bad)
		}
	}
}

func TestParseOpenLinkArgs(t *testing.T) {
	tmp := t.TempDir()
	h, w, c, tgt := parseOpenLinkArgs([]string{"https://example.com", "example", tmp, "my-sess"})
	if h != "https://example.com" || w != "example" || c != tmp || tgt != "my-sess" {
		t.Fatalf("4-arg parse = (%q,%q,%q,%q)", h, w, c, tgt)
	}
	h, w, c, tgt = parseOpenLinkArgs([]string{"README.md", tmp, "my-sess"})
	if h != "" || w != "README.md" || c != tmp || tgt != "my-sess" {
		t.Fatalf("3-arg word+cwd+sess parse = (%q,%q,%q,%q)", h, w, c, tgt)
	}
	sub := filepath.Join(tmp, "sub")
	_ = os.Mkdir(sub, 0o755)
	h, w, c, tgt = parseOpenLinkArgs([]string{sub, "sess-only"})
	if h != "" || w != "" || c != sub || tgt != "sess-only" {
		t.Fatalf("2-arg cwd+sess parse = (%q,%q,%q,%q)", h, w, c, tgt)
	}
}

func TestHelpAndDumpKeymap(t *testing.T) {
	if rc := run([]string{"--help"}); rc != 0 {
		t.Fatalf("--help rc = %d", rc)
	}
	if rc := run([]string{"switch", "--help"}); rc != 0 {
		t.Fatalf("switch --help rc = %d", rc)
	}
	if rc := run([]string{"_internal", "dump-keymap"}); rc != 0 {
		t.Fatalf("_internal dump-keymap rc = %d", rc)
	}
	if rc := run([]string{"--bogus-flag"}); rc != 1 {
		t.Fatalf("unknown flag rc = %d, want 1", rc)
	}
}
