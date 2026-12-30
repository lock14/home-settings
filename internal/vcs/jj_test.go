package vcs

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func runCmd(t *testing.T, dir, name string, args ...string) string {
	t.Helper()
	cmd := exec.Command(name, args...)
	if dir != "" {
		cmd.Dir = dir
	}
	cmd.Env = append(os.Environ(), "GIT_AUTHOR_NAME=T", "GIT_AUTHOR_EMAIL=t@e.com",
		"GIT_COMMITTER_NAME=T", "GIT_COMMITTER_EMAIL=t@e.com")
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("%s %v failed: %v\n%s", name, args, err, string(out))
	}
	return string(out)
}

func requireJJ(t *testing.T) string {
	t.Helper()
	jjBin, err := exec.LookPath("jj")
	if err != nil {
		t.Skip("jj not installed")
	}
	return jjBin
}

func initColocatedJJRepo(t *testing.T, jjBin string) (string, string) {
	t.Helper()
	root := t.TempDir()
	primary := filepath.Join(root, "primary")
	if err := os.MkdirAll(primary, 0o755); err != nil {
		t.Fatal(err)
	}
	runCmd(t, primary, "git", "init", "-q", "-b", "main")
	if err := os.WriteFile(filepath.Join(primary, "a.txt"), []byte("hello\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	runCmd(t, primary, "git", "add", "a.txt")
	runCmd(t, primary, "git", "commit", "-q", "-m", "init")
	runCmd(t, primary, jjBin, "--config", "user.name=T", "--config", "user.email=t@e.com", "git", "init", "--colocate")
	return root, primary
}

func TestLocateJJDirsAndSummaryColocatedAndSecondary(t *testing.T) {
	jjBin := requireJJ(t)
	root, primary := initColocatedJJRepo(t, jjBin)
	runCmd(t, primary, "git", "remote", "add", "origin", "git@github.com:lock14/demo.git")

	// Add a feature bookmark with Tier 0 PR badge in .git/config despite detached Git HEAD.
	runCmd(t, primary, jjBin, "bookmark", "create", "feat/jj-badge", "-r", "@")
	gitCfgPath := filepath.Join(primary, ".git", "config")
	f, err := os.OpenFile(gitCfgPath, os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.WriteString("\n[branch \"feat/jj-badge\"]\n\tpr = 42\n"); err != nil {
		_ = f.Close()
		t.Fatal(err)
	}
	_ = f.Close()

	dirs := LocateJJDirs(primary)
	if dirs.WorkspaceRoot != primary || dirs.GitDir == "" || dirs.CommonDir == "" {
		t.Fatalf("unexpected primary JJDirs: %+v", dirs)
	}

	sum := Summary(primary)
	if sum.BranchBadge != "feat/jj-badge@42" {
		t.Fatalf("BranchBadge = %q, want feat/jj-badge@42", sum.BranchBadge)
	}
	if sum.PRURL != "https://github.com/lock14/demo/pull/42" {
		t.Fatalf("PRURL = %q", sum.PRURL)
	}
	if sum.Dirty {
		t.Fatalf("expected clean summary, got %+v", sum)
	}

	// Dirty working copy and read-only summary check.
	if err := os.WriteFile(filepath.Join(primary, "b.txt"), []byte("new\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	dirtySum := Summary(primary)
	if !dirtySum.Dirty || !strings.Contains(dirtySum.Detail, "changed") {
		t.Fatalf("expected dirty changed summary, got %+v", dirtySum)
	}

	roSum := SummaryReadOnly(primary)
	if roSum.WorktreeRoot != primary || roSum.BranchBadge != "feat/jj-badge@42" {
		t.Fatalf("unexpected SummaryReadOnly: %+v", roSum)
	}

	// Secondary workspace via .jj/repo pointer.
	secondary := filepath.Join(root, "ws2")
	runCmd(t, primary, jjBin, "--config", "user.name=T", "--config", "user.email=t@e.com",
		"workspace", "add", "--name", "ws2", "-r", "main", secondary)
	sDirs := LocateJJDirs(secondary)
	if sDirs.WorkspaceRoot != secondary || sDirs.RepoDir != dirs.RepoDir {
		t.Fatalf("secondary JJDirs mismatch: got %+v, primary repo %q", sDirs, dirs.RepoDir)
	}
	secSum := Summary(secondary)
	if !strings.Contains(secSum.Detail, "ws2@") {
		t.Fatalf("expected workspace tag ws2@ in detail, got %q", secSum.Detail)
	}

	// Shared-commit multi-workspace isolation: move ws2 onto primary's @ commit.
	primaryCID := strings.TrimSpace(runCmd(t, primary, jjBin, "--no-pager", "log", "--no-graph",
		"-r", "@", "-T", "change_id.short()"))
	runCmd(t, secondary, jjBin, "--no-pager", "edit", primaryCID)
	primShared := Summary(primary)
	if strings.Contains(primShared.Detail, "ws2@") {
		t.Fatalf("default workspace leaked ws2@ tag when sharing commit: %q", primShared.Detail)
	}
	secShared := Summary(secondary)
	if !strings.Contains(secShared.Detail, "ws2@") {
		t.Fatalf("ws2 workspace lost ws2@ tag when sharing commit: %q", secShared.Detail)
	}

	// Untracked remote bookmark resolution (origin/main when local main is deleted).
	remoteBare := filepath.Join(root, "remote.git")
	runCmd(t, root, "git", "init", "-q", "--bare", remoteBare)
	runCmd(t, primary, "git", "remote", "set-url", "origin", remoteBare)
	runCmd(t, primary, jjBin, "--no-pager", "git", "push", "--bookmark", "main")
	runCmd(t, primary, jjBin, "--no-pager", "bookmark", "untrack", "main", "--remote", "origin")
	runCmd(t, primary, jjBin, "--no-pager", "bookmark", "delete", "main")
	runCmd(t, primary, jjBin, "--no-pager", "bookmark", "delete", "feat/jj-badge")
	remoteSum := Summary(primary)
	if remoteSum.BranchBadge != "main" {
		t.Fatalf("expected untracked remote bookmark main, got %q (detail=%q)", remoteSum.BranchBadge, remoteSum.Detail)
	}
}

func TestNonColocatedJJAndSnapshotControls(t *testing.T) {
	jjBin := requireJJ(t)
	root := t.TempDir()
	nc := filepath.Join(root, "nc")
	runCmd(t, root, jjBin, "--config", "user.name=T", "--config", "user.email=t@e.com",
		"git", "init", "--no-colocate", nc)

	dirs := LocateJJDirs(nc)
	if dirs.WorkspaceRoot != nc || dirs.GitDir == "" || dirs.CommonDir == "" {
		t.Fatalf("non-colocated JJDirs invalid: %+v", dirs)
	}

	// SnapshotJJ respects disable env vars.
	t.Setenv("IDE_JJ_AUTO_SNAPSHOT", "0")
	if SnapshotJJ(nc) {
		t.Fatal("expected SnapshotJJ=false when IDE_JJ_AUTO_SNAPSHOT=0")
	}
	t.Setenv("IDE_JJ_AUTO_SNAPSHOT", "1")
	t.Setenv("IDE_SKIP_JJ_SNAPSHOT", "1")
	if SnapshotJJ(nc) {
		t.Fatal("expected SnapshotJJ=false when IDE_SKIP_JJ_SNAPSHOT=1")
	}
	t.Setenv("IDE_SKIP_JJ_SNAPSHOT", "0")
	if !SnapshotJJ(nc) {
		t.Fatal("expected SnapshotJJ=true inside jj workspace")
	}
	if SnapshotJJ(t.TempDir()) {
		t.Fatal("expected SnapshotJJ=false outside jj workspace")
	}

	// MarkGitPRCacheStale works on non-colocated .jj backing git dir.
	cacheDir := filepath.Join(root, "cache")
	if err := os.MkdirAll(cacheDir, 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("GIT_PR_CACHE_DIR", cacheDir)
	realCD, _ := filepath.EvalSymlinks(dirs.CommonDir)
	key := repoKeySafeRe.ReplaceAllString(realCD, "_")
	statePath := filepath.Join(cacheDir, key+".state")
	if err := os.WriteFile(statePath, []byte("feat/x|12||1700000000\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if !MarkGitPRCacheStale(nc) {
		t.Fatal("expected MarkGitPRCacheStale=true on non-colocated jj repo")
	}
	raw, _ := os.ReadFile(statePath)
	if !strings.Contains(string(raw), "feat/x|12||0") {
		t.Fatalf("expected cache timestamp reset to 0, got %q", string(raw))
	}
}
