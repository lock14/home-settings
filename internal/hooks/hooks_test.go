package hooks

import (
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
