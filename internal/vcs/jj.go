package vcs

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"
)

const jjSummaryTemplate = `if(current_working_copy, "WC", "BM") ++ "\t" ++ ` +
	`change_id.shortest(4) ++ "\t" ++ ` +
	`if(empty, "1", "0") ++ "\t" ++ ` +
	`if(conflict, "1", "0") ++ "\t" ++ ` +
	`if(divergent, "1", "0") ++ "\t" ++ ` +
	`local_bookmarks.map(|b| b.name()).join(",") ++ "\t" ++ ` +
	`remote_bookmarks.filter(|b| b.remote() != "git").map(|b| b.name()).join(",") ++ "\t" ++ ` +
	`if(current_working_copy, ` +
	`working_copies.filter(|w| w.current_workspace()).map(|w| w.name()).join(""), "") ++ "\t" ++ ` +
	`if(current_working_copy, self.diff().files().len(), "0") ++ "\n"`

// JJDirs holds the resolved workspace root, .jj/repo dir, and backing Git dirs.
type JJDirs struct {
	WorkspaceRoot string
	RepoDir       string
	GitDir        string
	CommonDir     string
}

// LocateJJDirs walks upward within the same filesystem device to locate .jj dirs.
func LocateJJDirs(workdir string) JJDirs {
	if workdir == "" {
		return JJDirs{}
	}
	cur, err := filepath.Abs(workdir)
	if err != nil {
		return JJDirs{}
	}
	startSt, err := os.Stat(cur)
	if err != nil {
		return JJDirs{}
	}
	startDev, hasDev := statDevice(startSt)

	var wsRoot, jjDir string
	for {
		cand := filepath.Join(cur, ".jj")
		if st, err := os.Stat(cand); err == nil && st.IsDir() {
			wsRoot = cur
			jjDir = cand
			break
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
	if jjDir == "" {
		return JJDirs{}
	}

	repoPath := filepath.Join(jjDir, "repo")
	var repoDir string
	if st, err := os.Stat(repoPath); err == nil {
		if st.IsDir() {
			repoDir = repoPath
		} else if st.Mode().IsRegular() {
			if raw, rerr := readSmallFile(repoPath, 64<<10); rerr == nil {
				ptr := strings.TrimSpace(firstLine(raw))
				if ptr != "" {
					candRepo := ptr
					if !filepath.IsAbs(candRepo) {
						candRepo = filepath.Clean(filepath.Join(jjDir, ptr))
					} else {
						candRepo = filepath.Clean(candRepo)
					}
					if rst, serr := os.Stat(candRepo); serr == nil && rst.IsDir() {
						repoDir = candRepo
					}
				}
			}
		}
	}

	var gitDir string
	if repoDir != "" {
		storeDir := filepath.Join(repoDir, "store")
		gtPath := filepath.Join(storeDir, "git_target")
		if st, err := os.Stat(gtPath); err == nil && st.Mode().IsRegular() {
			if raw, rerr := readSmallFile(gtPath, 64<<10); rerr == nil {
				gt := strings.TrimSpace(firstLine(raw))
				if gt != "" {
					candGD := gt
					if !filepath.IsAbs(candGD) {
						candGD = filepath.Clean(filepath.Join(storeDir, gt))
					} else {
						candGD = filepath.Clean(candGD)
					}
					if gst, serr := os.Stat(candGD); serr == nil && gst.IsDir() {
						gitDir = candGD
					}
				}
			}
		}
	}
	if gitDir == "" {
		gitDir = LocateGitDirs(wsRoot).GitDir
	}
	commonDir := resolveGitCommonDir(gitDir)
	return JJDirs{
		WorkspaceRoot: wsRoot,
		RepoDir:       repoDir,
		GitDir:        gitDir,
		CommonDir:     commonDir,
	}
}

func readSmallFile(path string, limit int64) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer func() { _ = f.Close() }()
	raw, err := io.ReadAll(io.LimitReader(f, limit))
	if err != nil {
		return "", err
	}
	return string(raw), nil
}

func isTrunkBookmark(name string) bool {
	switch name {
	case "main", "master", "trunk", "develop":
		return true
	default:
		return false
	}
}

func splitNonEmptyCSV(raw string) []string {
	if raw == "" {
		return nil
	}
	var out []string
	for _, part := range strings.Split(raw, ",") {
		if s := strings.TrimSpace(part); s != "" {
			out = append(out, s)
		}
	}
	return out
}

func pickJJBookmark(wcLocal, bmLocal, wcRemote, bmRemote []string) string {
	for _, list := range [][]string{wcLocal, bmLocal} {
		for _, b := range list {
			if !isTrunkBookmark(b) {
				return b
			}
		}
	}
	for _, list := range [][]string{wcLocal, bmLocal} {
		if len(list) > 0 {
			return list[0]
		}
	}
	for _, list := range [][]string{wcRemote, bmRemote} {
		for _, b := range list {
			if b != "git" && b != "HEAD" && !isTrunkBookmark(b) {
				return b
			}
		}
	}
	for _, list := range [][]string{wcRemote, bmRemote} {
		for _, b := range list {
			if b != "git" && b != "HEAD" {
				return b
			}
		}
	}
	return ""
}

func runJJLogTemplate(jjBin, wsRoot string, ignoreWC bool) (string, bool, bool) {
	ctx, cancel := context.WithTimeout(context.Background(), 400*time.Millisecond)
	defer cancel()

	args := []string{"--no-pager", "--color=never"}
	if ignoreWC {
		args = append(args, "--ignore-working-copy")
	}
	args = append(
		args, "-R", wsRoot, "log", "--no-graph",
		"-r", `@ | heads(::@ & (bookmarks() | remote_bookmarks(remote=~exact:"git")))`,
		"-T", jjSummaryTemplate,
	)

	cmd := exec.CommandContext(ctx, jjBin, args...)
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
		return "", false, ctx.Err() == context.DeadlineExceeded
	}
	return stdout.String(), true, false
}

func jjSummary(dirs JJDirs, ignoreWC bool) (SummaryResult, bool) {
	jjBin, err := exec.LookPath("jj")
	if err != nil {
		return SummaryResult{}, false
	}
	if os.Getenv("IDE_JJ_IGNORE_WORKING_COPY") == "1" {
		ignoreWC = true
	}

	outStr, ok, timedOut := runJJLogTemplate(jjBin, dirs.WorkspaceRoot, ignoreWC)
	if !ok && !ignoreWC && !timedOut {
		outStr, ok, timedOut = runJJLogTemplate(jjBin, dirs.WorkspaceRoot, true)
	}
	if !ok {
		if timedOut {
			return SummaryResult{BranchBadge: "-", Detail: "unavailable", WorktreeRoot: dirs.WorkspaceRoot}, true
		}
		return SummaryResult{}, false
	}

	var changeID, wsName string
	var empty, conflict, divergent bool
	var diffCount int
	var wcLocal, bmLocal, wcRemote, bmRemote []string
	hasWC := false

	for _, rawLine := range strings.Split(outStr, "\n") {
		line := strings.TrimRight(rawLine, "\r")
		if line == "" {
			continue
		}
		cols := strings.Split(line, "\t")
		if len(cols) < 9 {
			continue
		}
		kind := cols[0]
		rowLocal := splitNonEmptyCSV(cols[5])
		rowRemote := splitNonEmptyCSV(cols[6])
		if kind == "WC" {
			hasWC = true
			changeID = strings.TrimSpace(cols[1])
			empty = cols[2] == "1"
			conflict = cols[3] == "1"
			divergent = cols[4] == "1"
			wcLocal = append(wcLocal, rowLocal...)
			wcRemote = append(wcRemote, rowRemote...)
			for _, w := range splitNonEmptyCSV(cols[7]) {
				if w != "default" {
					wsName = w
					break
				}
			}
			if n, perr := strconv.Atoi(strings.TrimSpace(cols[8])); perr == nil && n > 0 {
				diffCount = n
			}
		} else if kind == "BM" {
			bmLocal = append(bmLocal, rowLocal...)
			bmRemote = append(bmRemote, rowRemote...)
		}
	}
	if !hasWC || changeID == "" {
		return SummaryResult{}, false
	}

	bookmark := pickJJBookmark(wcLocal, bmLocal, wcRemote, bmRemote)
	var prNum, prURL string
	if bookmark != "" && dirs.GitDir != "" {
		prNum, prURL = ResolveGitPRBadge(bookmark, "", dirs.GitDir, dirs.CommonDir, dirs.WorkspaceRoot)
	}

	badge := changeID
	if bookmark != "" {
		badge = bookmark
		if prNum != "" {
			badge = bookmark + "@" + prNum
		}
	}

	dirty := !empty || conflict || divergent
	refTag := changeID
	if wsName != "" && wsName != "default" {
		refTag = wsName + "@" + changeID
	}

	var detail string
	if !dirty {
		if bookmark != "" {
			detail = fmt.Sprintf("%s [%s] (clean)", badge, refTag)
		} else {
			detail = fmt.Sprintf("%s (clean)", refTag)
		}
	} else {
		var tags []string
		if conflict {
			tags = append(tags, "conflict")
		}
		if divergent {
			tags = append(tags, "divergent")
		}
		if !empty {
			if diffCount > 0 {
				tags = append(tags, fmt.Sprintf("~%d changed", diffCount))
			} else {
				tags = append(tags, "modified")
			}
		}
		if bookmark != "" {
			detail = fmt.Sprintf("%s [%s] (%s)", badge, refTag, strings.Join(tags, ", "))
		} else {
			detail = fmt.Sprintf("%s (%s)", refTag, strings.Join(tags, ", "))
		}
	}

	return SummaryResult{
		BranchBadge:  badge,
		Dirty:        dirty,
		Detail:       detail,
		PRURL:        prURL,
		WorktreeRoot: dirs.WorkspaceRoot,
	}, true
}

// SnapshotJJ triggers a working-copy snapshot for the jj workspace containing workdir.
// Returns true when a snapshot command succeeded.
func SnapshotJJ(workdir string) bool {
	if os.Getenv("IDE_JJ_AUTO_SNAPSHOT") == "0" || os.Getenv("IDE_SKIP_JJ_SNAPSHOT") == "1" {
		return false
	}
	dirs := LocateJJDirs(workdir)
	if dirs.WorkspaceRoot == "" {
		return false
	}
	jjBin, err := exec.LookPath("jj")
	if err != nil {
		return false
	}
	ctx, cancel := context.WithTimeout(context.Background(), 1500*time.Millisecond)
	defer cancel()
	cmd := exec.CommandContext(ctx, jjBin, "--no-pager", "--color=never", "-R", dirs.WorkspaceRoot, "status")
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error {
		if cmd.Process != nil {
			return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
		}
		return nil
	}
	cmd.WaitDelay = 100 * time.Millisecond
	cmd.Stdout = io.Discard
	cmd.Stderr = io.Discard
	return cmd.Run() == nil
}
