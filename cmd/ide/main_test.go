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
	// Explicit flag forms (including empty --href= and single-quoted session name)
	h, w, c, tgt = parseOpenLinkArgs([]string{
		"--href=", "--word", "README.md", "--cwd=" + tmp, "--session=my'ws",
	})
	if h != "" || w != "README.md" || c != tmp || tgt != "my'ws" {
		t.Fatalf("explicit flag parse = (%q,%q,%q,%q)", h, w, c, tgt)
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

func TestCLIValidationAndVCS(t *testing.T) {
	val, next, ok := extractOptValue([]string{"--agent=claude"}, 0, "--agent", "agent name")
	if !ok || val != "claude" || next != 1 {
		t.Fatalf("extractOptValue(=) = (%q, %d, %v)", val, next, ok)
	}
	val, next, ok = extractOptValue([]string{"--agent", "codex"}, 0, "--agent", "agent name")
	if !ok || val != "codex" || next != 2 {
		t.Fatalf("extractOptValue(space) = (%q, %d, %v)", val, next, ok)
	}
	t.Setenv("IDE_AI_CLI", "")
	if !normalizeAICLI("openai", true) || os.Getenv("IDE_AI_CLI") != "codex" {
		t.Fatalf("normalizeAICLI(openai) failed: %q", os.Getenv("IDE_AI_CLI"))
	}
	if !looksLikeJSONObj(` {"ok":true} `) || looksLikeJSONObj("plain") {
		t.Fatal("looksLikeJSONObj mismatch")
	}

	if rc := runList([]string{"--plain", "--json"}); rc != 1 {
		t.Fatalf("runList conflict rc = %d, want 1", rc)
	}
	if rc := runList([]string{"--unknown"}); rc != 1 {
		t.Fatalf("runList unknown rc = %d, want 1", rc)
	}
	t.Setenv("PATH", t.TempDir())
	if rc := runList([]string{"--json"}); rc != 0 {
		t.Fatalf("runList no-tmux --json rc = %d, want 0", rc)
	}
	if rc := runList([]string{"--plain"}); rc != 0 {
		t.Fatalf("runList no-tmux --plain rc = %d, want 0", rc)
	}

	if rc := runState(nil, nil); rc != 1 {
		t.Fatalf("runState(empty) = %d, want 1", rc)
	}
	if rc := runState(nil, []string{"--message"}); rc != 1 {
		t.Fatalf("runState(--message missing) = %d, want 1", rc)
	}
	if rc := runState(nil, []string{"--bad"}); rc != 1 {
		t.Fatalf("runState(--bad) = %d, want 1", rc)
	}
	if rc := runAck(nil, []string{"--bad"}); rc != 1 {
		t.Fatalf("runAck(--bad) = %d, want 1", rc)
	}
	if rc := runPR(nil, []string{"--bad"}); rc != 1 {
		t.Fatalf("runPR(--bad) = %d, want 1", rc)
	}
	if rc := runPR(nil, []string{"a", "b"}); rc != 1 {
		t.Fatalf("runPR(extra) = %d, want 1", rc)
	}
	if rc := runVCS([]string{"--help"}); rc != 0 {
		t.Fatalf("runVCS(--help) = %d", rc)
	}
	if rc := runVCS([]string{"summary", "--json", t.TempDir()}); rc != 0 {
		t.Fatalf("runVCS(summary --json) = %d", rc)
	}
	if rc := runVCS([]string{"pr-badge", "main", "", t.TempDir()}); rc != 0 {
		t.Fatalf("runVCS(pr-badge) = %d", rc)
	}
	if rc := runVCS([]string{"pr-url", "https://github.com/org/repo.git", "42"}); rc != 0 {
		t.Fatalf("runVCS(pr-url) = %d", rc)
	}
	if rc := runVCS([]string{"stale", t.TempDir()}); rc != 0 {
		t.Fatalf("runVCS(stale) = %d", rc)
	}
	if rc := dispatchInternal([]string{"unknown-op"}); rc != 1 {
		t.Fatalf("dispatchInternal(unknown) = %d, want 1", rc)
	}
	if rc := dispatchInternal(nil); rc != 1 {
		t.Fatalf("dispatchInternal(empty) = %d, want 1", rc)
	}
}
