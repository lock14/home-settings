// Package vcs provides zero-fork .jj and .git layout discovery, .git/config PR/MR
// badge resolution across five Git forges, Tier 0.5 prompt-cache handling, and
// jj-first or single-fork git status summaries shared by Zsh, Bash, and ide.
package vcs

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"syscall"
	"time"

	"github.com/lock14/home-settings/internal/hooks"
	"github.com/lock14/home-settings/internal/shellutil"
)

var (
	pullMergeRefRe = regexp.MustCompile(
		`^refs/(?:(pull)/([1-9][0-9]*)/head|` +
			`(merge-requests)/([1-9][0-9]*)/head|` +
			`(pull-requests)/([1-9][0-9]*)/(?:from|head))$`,
	)
	repoKeySafeRe = regexp.MustCompile(`[^A-Za-z0-9._-]`)
)

// GitDirs holds the resolved worktree root, gitdir, and commondir for a directory.
type GitDirs struct {
	WorktreeRoot string
	GitDir       string
	CommonDir    string
}

// SummaryResult represents a workspace VCS status summary.
type SummaryResult struct {
	BranchBadge  string `json:"branch_badge"`
	Dirty        bool   `json:"dirty"`
	Detail       string `json:"detail"`
	PRURL        string `json:"pr_url"`
	WorktreeRoot string `json:"worktree_root"`
}

// LocateGitDirs walks upward within the same filesystem device to locate .git dirs.
func LocateGitDirs(workdir string) GitDirs {
	if workdir == "" {
		return GitDirs{}
	}
	cur, err := filepath.Abs(workdir)
	if err != nil {
		return GitDirs{}
	}
	startSt, err := os.Stat(cur)
	if err != nil {
		return GitDirs{}
	}
	startDev, hasDev := statDevice(startSt)

	var wtRoot, gitDir string
	for {
		dotGit := filepath.Join(cur, ".git")
		if st, err := os.Stat(dotGit); err == nil {
			if st.IsDir() {
				wtRoot = cur
				gitDir = dotGit
				break
			}
			if st.Mode().IsRegular() {
				if raw, err := os.ReadFile(dotGit); err == nil {
					first := strings.TrimSpace(firstLine(string(raw)))
					if strings.HasPrefix(strings.ToLower(first), "gitdir:") {
						gdRaw := strings.TrimSpace(first[len("gitdir:"):])
						if gdRaw != "" {
							if filepath.IsAbs(gdRaw) {
								gitDir = filepath.Clean(gdRaw)
							} else {
								gitDir = filepath.Clean(filepath.Join(cur, gdRaw))
							}
							wtRoot = cur
							break
						}
					}
				}
			}
		}
		parent := filepath.Dir(cur)
		if parent == cur {
			break
		}
		if hasDev {
			pst, err := os.Stat(parent)
			if err != nil {
				break
			}
			if pdev, ok := statDevice(pst); ok && pdev != startDev {
				break
			}
		}
		cur = parent
	}

	if gitDir == "" {
		return GitDirs{}
	}

	return GitDirs{WorktreeRoot: wtRoot, GitDir: gitDir, CommonDir: resolveGitCommonDir(gitDir)}
}

func resolveGitCommonDir(gitDir string) string {
	if gitDir == "" {
		return ""
	}
	commonDir := gitDir
	commonFile := filepath.Join(gitDir, "commondir")
	if st, err := os.Stat(commonFile); err == nil && st.Mode().IsRegular() {
		if f, oerr := os.Open(commonFile); oerr == nil {
			raw, rerr := io.ReadAll(io.LimitReader(f, 64<<10))
			_ = f.Close()
			if rerr == nil {
				commonRel := strings.TrimRight(strings.TrimSpace(firstLine(string(raw))), "/")
				if commonRel != "" && commonRel != "." {
					if filepath.IsAbs(commonRel) {
						commonDir = filepath.Clean(commonRel)
					} else {
						commonDir = filepath.Clean(filepath.Join(gitDir, commonRel))
					}
				}
			}
		}
	}
	return commonDir
}

func statDevice(st os.FileInfo) (uint64, bool) {
	if sys, ok := st.Sys().(*syscall.Stat_t); ok {
		return uint64(sys.Dev), true
	}
	return 0, false
}

func firstLine(s string) string {
	if idx := strings.IndexByte(s, '\n'); idx >= 0 {
		return strings.TrimRight(s[:idx], "\r")
	}
	return strings.TrimRight(s, "\r")
}

// MarkGitPRCacheStale marks git-pr-prompt/*.state timestamps stale (0) and clears .lock.
func MarkGitPRCacheStale(workdir string) bool {
	if workdir == "" {
		return false
	}
	if st, err := os.Stat(workdir); err != nil || !st.IsDir() {
		return false
	}
	commonDir := LocateJJDirs(workdir).CommonDir
	if commonDir == "" {
		commonDir = LocateGitDirs(workdir).CommonDir
	}
	if commonDir == "" {
		return false
	}
	cacheDir := gitPRCacheDir()
	if st, err := os.Stat(cacheDir); err != nil || !st.IsDir() {
		return false
	}
	touched := false
	for _, cp := range uniqueRealAndAbs(commonDir) {
		repoKey := repoKeySafeRe.ReplaceAllString(cp, "_")
		stateFile := filepath.Join(cacheDir, repoKey+".state")
		if err := os.Remove(stateFile + ".lock"); err == nil {
			touched = true
		}
		raw, err := os.ReadFile(stateFile)
		if err != nil {
			continue
		}
		lines := strings.Split(string(raw), "\n")
		var out []string
		changed := false
		for i, rawL := range lines {
			if i == len(lines)-1 && rawL == "" {
				continue
			}
			lineS := strings.TrimRight(rawL, "\r")
			if lineS == "" || !strings.Contains(lineS, "|") {
				out = append(out, lineS)
				continue
			}
			parts := strings.Split(lineS, "|")
			switch {
			case len(parts) >= 4:
				if strings.TrimSpace(parts[3]) != "0" {
					parts[3] = "0"
					changed = true
				}
				out = append(out, strings.Join(parts, "|"))
			case len(parts) == 3:
				out = append(out, parts[0]+"|"+parts[1]+"|"+parts[2]+"|0")
				changed = true
			default:
				out = append(out, lineS)
			}
		}
		if !changed {
			continue
		}
		tmpF, err := os.CreateTemp(cacheDir, "."+repoKey+".*.tmp")
		if err != nil {
			continue
		}
		tmpPath := tmpF.Name()
		_, wErr := tmpF.WriteString(strings.Join(out, "\n") + "\n")
		cErr := tmpF.Close()
		if wErr != nil || cErr != nil {
			_ = os.Remove(tmpPath)
			continue
		}
		if err := os.Rename(tmpPath, stateFile); err != nil {
			_ = os.Remove(tmpPath)
			continue
		}
		touched = true
	}
	return touched
}

// Summary computes the VCS status summary via custom hook, jj-first query, or git status.
func Summary(workdir string) SummaryResult {
	return summaryWithOpts(workdir, false)
}

// SummaryReadOnly computes the VCS status summary without snapshotting jj working copies.
func SummaryReadOnly(workdir string) SummaryResult {
	return summaryWithOpts(workdir, true)
}

func summaryWithOpts(workdir string, ignoreJJWC bool) SummaryResult {
	if workdir == "" {
		return SummaryResult{BranchBadge: "-", Detail: "not a repository"}
	}
	if st, err := os.Stat(workdir); err != nil || !st.IsDir() {
		return SummaryResult{BranchBadge: "-", Detail: "not a repository"}
	}
	jjDirs := LocateJJDirs(workdir)
	dirs := LocateGitDirs(workdir)
	if custom, ok := callVCSSummaryHook(workdir); ok {
		if jjDirs.WorkspaceRoot != "" && len(jjDirs.WorkspaceRoot) >= len(dirs.WorktreeRoot) {
			custom.WorktreeRoot = jjDirs.WorkspaceRoot
		} else {
			custom.WorktreeRoot = dirs.WorktreeRoot
		}
		return custom
	}
	if jjDirs.WorkspaceRoot != "" && (dirs.WorktreeRoot == "" || len(jjDirs.WorkspaceRoot) >= len(dirs.WorktreeRoot)) {
		if res, ok := jjSummary(jjDirs, ignoreJJWC); ok {
			return res
		}
	}
	effGitDir := dirs.GitDir
	if effGitDir == "" {
		if envGD := strings.TrimSpace(os.Getenv("GIT_DIR")); envGD != "" {
			effGitDir, _ = filepath.Abs(envGD)
		}
	}
	effCommon := dirs.CommonDir
	if effCommon == "" {
		effCommon = effGitDir
	}
	if effGitDir == "" {
		return SummaryResult{BranchBadge: "-", Detail: "not a repository"}
	}
	gitBin, err := exec.LookPath("git")
	if err != nil {
		return SummaryResult{BranchBadge: "-", Detail: "not a repository"}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 400*time.Millisecond)
	defer cancel()
	cmd := exec.CommandContext(
		ctx, gitBin, "-C", workdir, "--no-optional-locks",
		"status", "--porcelain=v2", "--branch",
	)
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error {
		if cmd.Process != nil {
			return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
		}
		return nil
	}
	cmd.WaitDelay = 100 * time.Millisecond
	var stdout bytes.Buffer
	cmd.Stdout = &stdout
	if err := cmd.Run(); err != nil {
		if ctx.Err() == context.DeadlineExceeded {
			return SummaryResult{BranchBadge: "-", Detail: "unavailable"}
		}
		return SummaryResult{BranchBadge: "-", Detail: "not a repository"}
	}
	outStr := stdout.String()
	if outStr == "" {
		return SummaryResult{BranchBadge: "-", Detail: "not a repository"}
	}

	var branch, oid, upstream string
	var staged, modified, untracked int
	for _, line := range strings.Split(outStr, "\n") {
		switch {
		case strings.HasPrefix(line, "# branch.head "):
			branch = strings.TrimSpace(line[len("# branch.head "):])
		case strings.HasPrefix(line, "# branch.oid "):
			oid = strings.TrimSpace(line[len("# branch.oid "):])
		case strings.HasPrefix(line, "# branch.upstream "):
			upstream = strings.TrimSpace(line[len("# branch.upstream "):])
		case strings.HasPrefix(line, "? "):
			untracked++
		case strings.HasPrefix(line, "1 "), strings.HasPrefix(line, "2 "), strings.HasPrefix(line, "u "):
			parts := strings.SplitN(line, " ", 3)
			if len(parts) > 1 && len(parts[1]) >= 2 {
				if parts[1][0] != '.' {
					staged++
				}
				if parts[1][1] != '.' {
					modified++
				}
			}
		}
	}
	if branch == "" || branch == "(detached)" {
		if oid != "" && oid != "(initial)" {
			short := oid
			if len(short) > 7 {
				short = short[:7]
			}
			branch = "@" + short
		} else {
			branch = "HEAD"
		}
	}
	prNum, prURL := ResolveGitPRBadge(branch, upstream, effGitDir, effCommon, dirs.WorktreeRoot)
	badge := branch
	if prNum != "" {
		badge = branch + "@" + prNum
	}
	dirty := (staged + modified + untracked) > 0
	var detail string
	if !dirty {
		detail = badge + " (clean)"
	} else {
		var counts []string
		if staged > 0 {
			counts = append(counts, fmt.Sprintf("+%d staged", staged))
		}
		if modified > 0 {
			counts = append(counts, fmt.Sprintf("~%d modified", modified))
		}
		if untracked > 0 {
			counts = append(counts, fmt.Sprintf("?%d untracked", untracked))
		}
		detail = fmt.Sprintf("%s (%s)", badge, strings.Join(counts, ", "))
	}
	return SummaryResult{
		BranchBadge:  badge,
		Dirty:        dirty,
		Detail:       detail,
		PRURL:        prURL,
		WorktreeRoot: dirs.WorktreeRoot,
	}
}

func callVCSSummaryHook(workdir string) (SummaryResult, bool) {
	rawOut := hooks.Call("ide_vcs_summary", 400*time.Millisecond, workdir)
	if rawOut == "" {
		return SummaryResult{}, false
	}
	var first string
	for _, ln := range strings.Split(rawOut, "\n") {
		if s := strings.TrimSpace(ln); s != "" {
			first = s
			break
		}
	}
	if first == "" || !strings.Contains(first, "|") {
		return SummaryResult{}, false
	}
	parts := strings.SplitN(first, "|", 4)
	branch := strings.TrimSpace(parts[0])
	if branch == "" {
		branch = "-"
	}
	dirty := false
	if len(parts) > 1 {
		switch strings.ToLower(strings.TrimSpace(parts[1])) {
		case "1", "true", "yes", "dirty", "*":
			dirty = true
		}
	}
	detail := ""
	if len(parts) > 2 {
		detail = strings.TrimSpace(parts[2])
	}
	if detail == "" {
		if dirty {
			detail = branch + " (modified)"
		} else {
			detail = branch + " (clean)"
		}
	}
	prURL := ""
	if len(parts) > 3 {
		prURL = shellutil.SanitizeHTTPURL(parts[3])
	}
	return SummaryResult{BranchBadge: branch, Dirty: dirty, Detail: detail, PRURL: prURL}, true
}

func gitPRCacheDir() string {
	if d := os.Getenv("GIT_PR_CACHE_DIR"); d != "" {
		return d
	}
	xdgCache := os.Getenv("XDG_CACHE_HOME")
	if xdgCache == "" {
		home, _ := os.UserHomeDir()
		xdgCache = filepath.Join(home, ".cache")
	}
	return filepath.Join(xdgCache, "git-pr-prompt")
}

func uniqueRealAndAbs(p string) []string {
	var out []string
	add := func(v string) {
		if v == "" {
			return
		}
		for _, x := range out {
			if x == v {
				return
			}
		}
		out = append(out, v)
	}
	if rp, err := filepath.EvalSymlinks(p); err == nil {
		add(rp)
	}
	if ap, err := filepath.Abs(p); err == nil {
		add(ap)
	}
	return out
}
