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
