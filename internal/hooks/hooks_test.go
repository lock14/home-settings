package hooks

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestHooksValidationCacheAndDebug(t *testing.T) {
	dir := t.TempDir()
	rules := filepath.Join(dir, "links.sh")
	logFile := filepath.Join(dir, "hooks.log")
	script := `
# ide_commented_out is only in a comment
ide_session_name() {
  echo "ws-$1"
}
ide_broken() {
  echo "broken detail" >&2
  return 7
}
ide_env_echo() {
  echo "$CUSTOM_HOOK_VAR:$1"
}
`
	if err := os.WriteFile(rules, []byte(script), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("IDE_LINK_RULES", rules)
	t.Setenv("IDE_DEBUG_HOOKS", "1")
	t.Setenv("IDE_HOOK_DEBUG_LOG", logFile)

	if RulesWithFn("ide_commented_out") != "" {
		t.Fatal("commented-out function should not match")
	}
	if RulesWithFn("ide_session_name; rm -rf /") != "" {
		t.Fatal("invalid identifier should be rejected")
	}
	if got := Call("ide_session_name", time.Second, "alpha"); got != "ws-alpha" {
		t.Fatalf("Call(ide_session_name) = %q, want ws-alpha", got)
	}
	if got := CallWithEnv("ide_env_echo", time.Second, []string{"CUSTOM_HOOK_VAR=ok"}, "x"); got != "ok:x" {
		t.Fatalf("CallWithEnv = %q, want ok:x", got)
	}
	if got := Call("ide_broken", time.Second); got != "" {
		t.Fatalf("Call(ide_broken) = %q, want empty", got)
	}
	logRaw, err := os.ReadFile(logFile)
	if err != nil {
		t.Fatalf("expected debug log: %v", err)
	}
	if !strings.Contains(string(logRaw), "broken detail") {
		t.Fatalf("debug log missing stderr detail: %s", string(logRaw))
	}

	batch := CallMany("ide_session_name", time.Second, []string{"a", "b", "c"}, 2)
	if batch["a"] != "ws-a" || batch["b"] != "ws-b" || batch["c"] != "ws-c" {
		t.Fatalf("CallMany unexpected: %+v", batch)
	}
}

func TestWorkspaceRootsResolveAndCreate(t *testing.T) {
	tmp := t.TempDir()
	wsParent := filepath.Join(tmp, "workspaces")
	alpha := filepath.Join(wsParent, "alpha")
	sub := filepath.Join(alpha, "sub")
	if err := os.MkdirAll(sub, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(wsParent, ".hidden"), 0o755); err != nil {
		t.Fatal(err)
	}
	rules := filepath.Join(tmp, "links.sh")
	hookScript := `
ide_workspace_roots() {
  echo "` + alpha + `"
}
ide_create_workspace() {
  if [ "$1" = "fail-tty" ]; then
    echo "hook tty failure" >&2
    return 1
  fi
  target="$IDE_WORKSPACE_PARENT/$1"
  mkdir -p "$target"
  echo "$target"
}
`
	if err := os.WriteFile(rules, []byte(hookScript), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("IDE_LINK_RULES", rules)
	t.Setenv("IDE_WORKSPACE_PARENT", wsParent)
	t.Setenv("IDE_WORKSPACE_DIRS", alpha)
	t.Setenv("IDE_SCAN_DIRS", wsParent)

	roots, managedParents, parentCache := CollectConfiguredWorkspaceRoots(nil, true)
	if len(roots) == 0 || roots[0] != alpha || !managedParents[wsParent] || len(parentCache) == 0 {
		t.Fatalf("CollectConfiguredWorkspaceRoots = (%v, %v, %v)", roots, managedParents, parentCache)
	}
	if got := ResolveWorkspaceTarget("alpha/sub"); got != sub {
		t.Fatalf("ResolveWorkspaceTarget(alpha/sub) = %q, want %q", got, sub)
	}
	if got := ResolveWorkspaceTarget("alpha/../etc"); got != "" {
		t.Fatalf("expected traversal rejection, got %q", got)
	}
	if got := SanitizeSessionName("/tmp/My Repo.git/"); got != "My-Repo-git" {
		t.Fatalf("SanitizeSessionName = %q", got)
	}
	if !HasCreateWorkspaceHook() {
		t.Fatal("expected HasCreateWorkspaceHook true")
	}

	created, errMsg := CreateWorkspaceDirectory("beta", 2*time.Second, false)
	if errMsg != "" || created != filepath.Join(wsParent, "beta") {
		t.Fatalf("CreateWorkspaceDirectory(hook) = (%q, %q)", created, errMsg)
	}

	// P1-4 regression: interactiveTTY=true tees stderr into captured errMsg while forwarding to os.Stderr.
	origStderr := os.Stderr
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	os.Stderr = w
	_, ttyErr := CreateWorkspaceDirectory("fail-tty", 2*time.Second, true)
	_ = w.Close()
	os.Stderr = origStderr
	var teed bytes.Buffer
	_, _ = io.Copy(&teed, r)
	_ = r.Close()
	if !strings.Contains(ttyErr, "hook tty failure") || !strings.Contains(teed.String(), "hook tty failure") {
		t.Fatalf("interactiveTTY stderr tee failed: errMsg=%q teed=%q", ttyErr, teed.String())
	}

	// Fallback mkdir without hook + traversal rejections
	t.Setenv("IDE_LINK_RULES", filepath.Join(tmp, "missing-links.sh"))
	if _, msg := CreateWorkspaceDirectory("../bad", time.Second, false); msg == "" {
		t.Fatal("expected traversal error")
	}
	if dir, msg := CreateWorkspaceDirectory("gamma", time.Second, false); msg != "" || dir == "" {
		t.Fatalf("CreateWorkspaceDirectory(fallback) = (%q, %q)", dir, msg)
	}
}

func TestCreateWorkspaceDirectoryFromJJ(t *testing.T) {
	if _, err := os.Stat("/bin/sh"); err != nil {
		t.Skip("no /bin/sh")
	}
	tmp := t.TempDir()
	fakeBin := filepath.Join(tmp, "bin")
	if err := os.MkdirAll(fakeBin, 0o755); err != nil {
		t.Fatal(err)
	}
	logFile := filepath.Join(tmp, "jj.log")
	mockJJ := "#!/bin/sh\n" +
		"printf '%s\\n' \"$*\" >> \"" + logFile + "\"\n" +
		"if [ \"$4\" = \"workspace\" ] && [ \"$5\" = \"add\" ]; then\n" +
		"  target=\"$8\"\n" +
		"  mkdir -p \"$target/.jj\"\n" +
		"  exit 0\n" +
		"fi\n" +
		"exit 1\n"
	jjPath := filepath.Join(fakeBin, "jj")
	if err := os.WriteFile(jjPath, []byte(mockJJ), 0o755); err != nil {
		t.Fatal(err)
	}
	repo := filepath.Join(tmp, "repo")
	if err := os.MkdirAll(filepath.Join(repo, ".jj"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", fakeBin+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("IDE_LINK_RULES", filepath.Join(tmp, "no-links.sh"))
	t.Setenv("IDE_WORKSPACE_PARENT", "")

	// Nested workspace rejected.
	if _, msg := CreateWorkspaceDirectoryFrom(filepath.Join(repo, "sub"), repo, 2*time.Second, false); msg == "" {
		t.Fatal("expected nested jj workspace error")
	}
	// Sibling workspace created via mock jj workspace add.
	got, msg := CreateWorkspaceDirectoryFrom("worker-1", repo, 2*time.Second, false)
	want := filepath.Join(tmp, "worker-1")
	if msg != "" || got != want {
		t.Fatalf("CreateWorkspaceDirectoryFrom(jj) = (%q, %q), want (%q, \"\")", got, msg, want)
	}
	logged, err := os.ReadFile(logFile)
	if err != nil || !strings.Contains(string(logged), "workspace add --name worker-1 "+want) {
		t.Fatalf("unexpected jj call log: %q (%v)", string(logged), err)
	}
	// Existing directory returns immediately without re-invoking jj.
	got2, msg2 := CreateWorkspaceDirectoryFrom("worker-1", repo, 2*time.Second, false)
	if msg2 != "" || got2 != want {
		t.Fatalf("existing jj workspace = (%q, %q)", got2, msg2)
	}
}
