package links

import (
	"bytes"
	"context"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"syscall"
	"time"

	"github.com/lock14/home-settings/internal/constants"
	"github.com/lock14/home-settings/internal/hooks"
	"github.com/lock14/home-settings/internal/tmux"
	"github.com/lock14/home-settings/internal/vcs"
)

var (
	reFileURI = regexp.MustCompile(
		`(file://[^()\s\]>"'` + "`" + `\\]+` +
			`(?:\([^()\s\]>"'` + "`" + `\\]*\)[^()\s\]>"'` + "`" + `\\]*)*)`,
	)
	reScheme   = regexp.MustCompile(`(?:https?|file)://[A-Za-z0-9\-._~:/?#@!$&*+,;=%]+`)
	wrapRefRe  = regexp.MustCompile(`(?:(?:https?|file):)?//[A-Za-z0-9\-._~:/?#@!$&*+,;=%]+`)
	reLineCol  = regexp.MustCompile(`^(.+?):[Ll]?([0-9]+)(:[0-9]+)?(-[Ll]?[0-9]+(:[0-9]+)?)?$`)
	reHashLine = regexp.MustCompile(`^(.+)#[Ll]?([0-9]+)(?::[0-9]+)?(?:[-:][Ll]?[0-9]+(?::[0-9]+)?)?$`)
	reMDLabel  = regexp.MustCompile(
		`\[(` + "`" + `[^` + "`" + `\r\n]+` + "`" +
			`|[^\[\]\r\n]+(?:\[[^\[\]\r\n]*\][^\[\]\r\n]*)*)\]\(`,
	)
	reMDLink = regexp.MustCompile(
		`\[(?:` + "`" + `[^` + "`" + `\r\n]+` + "`" +
			`|[^\[\]\r\n]*(?:\[[^\[\]\r\n]*\][^\[\]\r\n]*)*)\]` +
			`\(([^()\s]+(?:\([^()\s]*\)[^()\s]*)*)\)`,
	)
	reMDDestTail = regexp.MustCompile(`^[^(\[\s]*\]\(([^()\s]+(?:\([^()\s]*\)[^()\s]*)*)\)`)
	reToolCall   = regexp.MustCompile(`^(Read|Edit|Write|View|Update|Create|Bash)\((.+)$`)
	rePctEnc     = regexp.MustCompile(`%[0-9A-Fa-f]{2}`)
	reFragID     = regexp.MustCompile(`^[A-Za-z0-9_.:-]+$`)
	urlCharsRe   = regexp.MustCompile(`^[A-Za-z0-9\-._~:/?#@!$&*+,;=%]+$`)
	urlTailRe    = regexp.MustCompile(
		`((?:(?:https?|file):)?//[A-Za-z0-9\-._~:/?#@!$&*+,;=%]+)` +
			`[)\]>\"'` + "`" + `,;.]*$`,
	)
	sgrStripRe  = regexp.MustCompile(`\x1b\[[0-9;:]*m`)
	splitOSC8Re = regexp.MustCompile(
		`\x1b\]8;[^;\x1b]*;([^\x1b\r\n]+)\x1b\\([^\x1b\r\n]+)\x1b\]8;;\x1b\\` +
			`([()\[\]{}<>"'` + "`" + `,;*]*[^\x1b\s()\[\]{}<>"'` + "`" + `,;*]+)`,
	)
	suffixOSC8Re = regexp.MustCompile(
		`([^\x1b\s()\[\]{}<>"'` + "`" + `,;*]+)` +
			`\x1b\]8;[^;\x1b]*;([^\x1b\r\n\x07]+)(?:\x1b\\|\x07)` +
			`([^\x1b\s()\[\]{}<>"'` + "`" + `,;*]+)\x1b\]8;;(?:\x1b\\|\x07)`,
	)
	contLineRe          = regexp.MustCompile(`^[ \t]*\r?\n[ \t]*([^\x1b\s()\[\]{}<>"'` + "`" + `,;*]+)`)
	sendRefSpecRe       = regexp.MustCompile(`^(.*?)(?:[:#][Ll]?([0-9]+)(?:-[Ll]?([0-9]+))?)?$`)
	bracketedPasteEscRe = regexp.MustCompile(`(?:\x1b\[|\x9b)20[01]~`)

	skipScanDirs = map[string]bool{
		".git": true, ".hg": true, ".jj": true, ".svn": true, "node_modules": true, "__pycache__": true,
	}
)

const (
	maxWorkspaceScanEntries = 128
	maxWorkspaceScanDirs    = 128
	gitLSTimeout            = 800 * time.Millisecond
)

func querySessionLinkVars(
	tc *tmux.Client, sess string, needSocket bool,
) (ok bool, workdir, initRoot, sock, dockedIn string) {
	if sess == "" {
		return false, "", "", "", ""
	}
	info := tc.Out("display-message", "-p", "-t", "="+sess+":",
		strings.Join([]string{
			"#{session_name}", "#{@ide_workdir}", "#{@ide_initial_root}",
			"#{@ide_socket}", "#{@ide_docked_in}",
		}, constants.TmuxSep))
	if !strings.Contains(info, constants.TmuxSep) {
		if !tc.SessionExists(sess) {
			return false, "", "", "", ""
		}
		if needSocket {
			sock = tc.GetIdeVar(sess, "@ide_socket", "NVIM_IDE_SOCKET")
		}
		return true,
			tc.GetIdeVar(sess, "@ide_workdir", "IDE_WORKDIR"),
			tc.GetIdeVar(sess, "@ide_initial_root", "IDE_INITIAL_ROOT"),
			sock,
			strings.TrimSpace(tc.Out("show-options", "-qv", "-t", "="+sess+":", "@ide_docked_in"))
	}
	parts := strings.Split(info, constants.TmuxSep)
	for len(parts) < 5 {
		parts = append(parts, "")
	}
	workdir, initRoot, sock, dockedIn = parts[1], parts[2], parts[3], strings.TrimSpace(parts[4])
	if workdir == "" {
		workdir = tc.GetIdeVar(sess, "@ide_workdir", "IDE_WORKDIR")
	}
	if initRoot == "" {
		initRoot = tc.GetIdeVar(sess, "@ide_initial_root", "IDE_INITIAL_ROOT")
	}
	if needSocket && sock == "" {
		sock = tc.GetIdeVar(sess, "@ide_socket", "NVIM_IDE_SOCKET")
	}
	return true, workdir, initRoot, sock, dockedIn
}

func gitLSFilesUniqueMatch(gitRoot, cand string) string {
	if constants.WhichExecutable("git") == "" {
		return ""
	}
	suffix := "/" + cand
	for _, args := range [][]string{
		{"ls-files", "--cached"},
		{"ls-files", "--others", "--exclude-standard"},
	} {
		ctx, cancel := context.WithTimeout(context.Background(), gitLSTimeout)
		cmd := exec.CommandContext(ctx, "git", append([]string{"-C", gitRoot}, args...)...)
		cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
		cmd.Cancel = func() error {
			if cmd.Process != nil {
				return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
			}
			return nil
		}
		cmd.WaitDelay = 100 * time.Millisecond
		var out bytes.Buffer
		cmd.Stdout = &out
		err := cmd.Run()
		cancel()
		if err != nil {
			continue
		}
		var matches []string
		seen := make(map[string]bool)
		for _, rel := range strings.Split(out.String(), "\n") {
			if rel == cand || strings.HasSuffix(rel, suffix) {
				p := filepath.Join(gitRoot, rel)
				if !seen[p] && isFile(p) {
					seen[p] = true
					matches = append(matches, p)
					if len(matches) > 1 {
						break
					}
				}
			}
		}
		if len(matches) == 1 {
			return matches[0]
		}
		if len(matches) > 1 {
			return ""
		}
	}
	return ""
}

// ResolvePrivateLink resolves linkWord through the untracked ide_resolve_link hook if configured.
func ResolvePrivateLink(tc *tmux.Client, linkWord, linkCWD, targetArg string) string {
	sess := ""
	if os.Getenv("IDE_WORKDIR") == "" || os.Getenv("IDE_INITIAL_ROOT") == "" || (linkCWD != "" && !isDir(linkCWD)) {
		if os.Getenv("TMUX") != "" || targetArg != "" {
			sess = tc.ResolveTargetSession(targetArg)
		}
		if sess != "" && tc.SessionExists(sess) {
			if wdir := tc.GetIdeVar(sess, "@ide_workdir", "IDE_WORKDIR"); wdir != "" && os.Getenv("IDE_WORKDIR") == "" {
				_ = os.Setenv("IDE_WORKDIR", wdir)
			}
			if ir := tc.GetIdeVar(sess, "@ide_initial_root", "IDE_INITIAL_ROOT"); ir != "" &&
				os.Getenv("IDE_INITIAL_ROOT") == "" {
				_ = os.Setenv("IDE_INITIAL_ROOT", ir)
			}
		}
	}
	linkCWD = tc.NormalizePaneCWD(linkCWD, sess, targetArg, "", "")
	return hooks.Call("ide_resolve_link", time.Second, linkWord, linkCWD)
}

func unquotePath(s string) string {
	if u, err := url.PathUnescape(s); err == nil {
		return u
	}
	return s
}

// ParseFileTarget extracts (filepath, lineStr) from file://, #L<N>, or :line[:col] targets.
func ParseFileTarget(raw, cwd string) (string, string) {
	exists := func(p string) bool {
		if p == "" {
			return false
		}
		if _, err := os.Stat(p); err == nil {
			return true
		}
		if cwd != "" && !strings.HasPrefix(p, "/") {
			if _, err := os.Stat(filepath.Join(cwd, p)); err == nil {
				return true
			}
		}
		return false
	}

	line := ""
	hadFileScheme := strings.HasPrefix(raw, "file://")
	if hadFileScheme {
		raw = raw[7:]
		if strings.HasPrefix(raw, "localhost/") {
			raw = raw[9:]
		} else if !strings.HasPrefix(raw, "/") {
			if idx := strings.IndexByte(raw, '/'); idx >= 0 {
				raw = raw[idx:]
			}
		}
	}

	if m := reHashLine.FindStringSubmatch(raw); len(m) > 2 {
		raw, line = m[1], m[2]
	} else if strings.ContainsRune(filepath.Base(raw), '#') && !exists(raw) && !exists(unquotePath(raw)) {
		if idx := strings.LastIndexByte(raw, '#'); idx >= 0 {
			baseRaw, frag := raw[:idx], raw[idx+1:]
			baseUnq := unquotePath(baseRaw)
			unqBeforeColon := unquotePath(raw)
			if ci := strings.LastIndexByte(unqBeforeColon, ':'); ci >= 0 {
				unqBeforeColon = unqBeforeColon[:ci]
			}
			fragHead, _, _ := strings.Cut(frag, ":")
			switch {
			case exists(baseRaw) || exists(baseUnq):
				raw = baseRaw
			case hadFileScheme && !exists(unqBeforeColon):
				raw = baseRaw
			case filepath.Ext(baseUnq) != "" && filepath.Ext(fragHead) == "" && reFragID.MatchString(frag):
				raw = baseRaw
			}
		}
	}

	if !exists(raw) && rePctEnc.MatchString(raw) {
		raw = unquotePath(raw)
		if line == "" && strings.ContainsRune(filepath.Base(raw), '#') && !exists(raw) {
			if m := reHashLine.FindStringSubmatch(raw); len(m) > 2 {
				raw, line = m[1], m[2]
			}
		}
	}

	if line == "" && !exists(raw) {
		if m := reLineCol.FindStringSubmatch(raw); len(m) > 2 {
			raw, line = m[1], m[2]
		}
	}

	if !exists(raw) && rePctEnc.MatchString(raw) {
		raw = unquotePath(raw)
	}
	return raw, line
}

// StripTokenWrappers strips surrounding punctuation and unbalanced brackets around terminal words.
func StripTokenWrappers(s string) string {
	s = strings.TrimLeft(s, "([{\"<'`")
	for len(s) > 0 {
		if strings.HasPrefix(s, "//") && (strings.HasSuffix(s, "/...") || strings.HasSuffix(s, "/..")) {
			break
		}
		last := s[len(s)-1]
		switch {
		case strings.ContainsRune(">\"'`,;.:", rune(last)):
			s = s[:len(s)-1]
		case last == ')' && strings.Count(s, ")") > strings.Count(s, "("):
			s = s[:len(s)-1]
		case last == ']' && strings.Count(s, "]") > strings.Count(s, "["):
			s = s[:len(s)-1]
		case last == '}' && strings.Count(s, "}") > strings.Count(s, "{"):
			s = s[:len(s)-1]
		default:
			return s
		}
	}
	return s
}

func directWorkspacePath(cand, cwd, workdir, initRoot string) string {
	if cand == "" || strings.HasPrefix(cand, "//") || strings.HasPrefix(cand, "file://") {
		return ""
	}
	if strings.HasPrefix(cand, "~/") {
		cand = constants.ExpandUser(cand)
	}
	if strings.HasPrefix(cand, "/") {
		if isFileOrDir(cand) {
			return cand
		}
		return ""
	}
	for _, base := range []string{cwd, workdir, initRoot} {
		if base != "" {
			full := filepath.Join(base, cand)
			if isFileOrDir(full) {
				return full
			}
		}
	}
	return ""
}

// ResolveWorkspaceFile locates cand across cwd, @ide_workdir, @ide_initial_root, git index, or bounded scan.
func ResolveWorkspaceFile(tc *tmux.Client, cand, cwd, targetArg string) string {
	if cand == "" {
		return ""
	}
	if strings.HasPrefix(cand, "~/") {
		cand = constants.ExpandUser(cand)
	}
	if strings.HasPrefix(cand, "/") {
		if isFileOrDir(cand) {
			return cand
		}
		return ""
	}

	sess := ""
	if os.Getenv("TMUX") != "" || targetArg != "" {
		sess = tc.ResolveTargetSession(targetArg)
	}
	_, workdir, initRoot, _, _ := querySessionLinkVars(tc, sess, false)
	if direct := directWorkspacePath(cand, cwd, workdir, initRoot); direct != "" {
		return direct
	}

	seenGit := make(map[string]bool)
	for _, base := range []string{cwd, workdir, initRoot} {
		if base == "" || seenGit[base] || !isDir(base) {
			continue
		}
		seenGit[base] = true
		gd := vcs.LocateGitDirs(base)
		gitRoot, gitDir := gd.WorktreeRoot, gd.GitDir
		if gitDir == "" || gitRoot == "" {
			continue
		}
		full := filepath.Join(gitRoot, cand)
		if isFileOrDir(full) {
			return full
		}
		if _, tail, ok := strings.Cut(cand, "/"); ok {
			full2 := filepath.Join(gitRoot, tail)
			if isFileOrDir(full2) {
				return full2
			}
		}
		if gm := gitLSFilesUniqueMatch(gitRoot, cand); gm != "" {
			return gm
		}
		break
	}

	candNorm := filepath.Clean(strings.ReplaceAll(cand, "\\", "/"))
	if strings.HasPrefix(candNorm, "..") || filepath.IsAbs(candNorm) {
		return ""
	}
	var parts []string
	for _, p := range strings.Split(candNorm, "/") {
		if p != "" && p != "." {
			parts = append(parts, p)
		}
	}
	if len(parts) == 0 {
		return ""
	}
	firstSeg := parts[0]
	restRel := ""
	if len(parts) > 1 {
		restRel = filepath.Join(parts[1:]...)
	}

	visited := 0
	seenScan := make(map[string]bool)
	for _, base := range []string{initRoot, workdir, cwd} {
		if base == "" || seenScan[base] || !isDir(base) {
			continue
		}
		seenScan[base] = true
		if visited >= maxWorkspaceScanDirs {
			break
		}
		visited++
		rootEntries, err := os.ReadDir(base)
		if err != nil || len(rootEntries) > maxWorkspaceScanEntries {
			continue
		}
		var curLevel []string
		for _, ent := range rootEntries {
			if skipScanDirs[ent.Name()] {
				continue
			}
			full := filepath.Join(base, ent.Name())
			if isDir(full) {
				curLevel = append(curLevel, full)
			}
		}

		var globMatches []string
		for depth := 1; depth <= 3; depth++ {
			if len(curLevel) == 0 || visited >= maxWorkspaceScanDirs || len(globMatches) > 1 {
				break
			}
			var nextLevel []string
			for _, dPath := range curLevel {
				if visited >= maxWorkspaceScanDirs {
					break
				}
				visited++
				dEntries, err := os.ReadDir(dPath)
				if err != nil {
					continue
				}
				dCapped := len(dEntries) > maxWorkspaceScanEntries
				if dCapped {
					dEntries = dEntries[:maxWorkspaceScanEntries]
				}
				for _, ent := range dEntries {
					entPath := filepath.Join(dPath, ent.Name())
					if ent.Name() == firstSeg {
						if restRel == "" {
							if isFile(entPath) {
								globMatches = append(globMatches, entPath)
							}
						} else if isDir(entPath) {
							candFull := filepath.Join(entPath, restRel)
							if isFile(candFull) {
								globMatches = append(globMatches, candFull)
							}
						}
						if len(globMatches) > 1 {
							break
						}
					}
					if !dCapped && depth < 3 && !skipScanDirs[ent.Name()] && isDir(entPath) {
						nextLevel = append(nextLevel, entPath)
					}
				}
				if len(globMatches) > 1 {
					break
				}
			}
			curLevel = nextLevel
		}
		if len(globMatches) == 1 {
			return globMatches[0]
		}
		break
	}
	return ""
}

func isDir(p string) bool {
	st, err := os.Stat(p)
	return err == nil && st.IsDir()
}

func isFile(p string) bool {
	st, err := os.Stat(p)
	return err == nil && !st.IsDir()
}

func isFileOrDir(p string) bool {
	_, err := os.Stat(p)
	return err == nil
}

func pathExists(p string) bool {
	_, err := os.Stat(p)
	return err == nil
}

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if v != "" {
			return v
		}
	}
	return ""
}

func splitPad(s, sep string, n int) []string {
	parts := strings.Split(s, sep)
	for len(parts) < n {
		parts = append(parts, "")
	}
	return parts[:n]
}
