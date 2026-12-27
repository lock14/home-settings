// Package links implements workspace file lookup, OSC 8 and wrapped URL link
// routing into Neovim or browser, and bracketed-paste-safe AI prompt staging.
package links

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/lock14/home-settings/internal/constants"
	"github.com/lock14/home-settings/internal/dock"
	"github.com/lock14/home-settings/internal/envpath"
	"github.com/lock14/home-settings/internal/layout"
	"github.com/lock14/home-settings/internal/nvimrpc"
	"github.com/lock14/home-settings/internal/shellutil"
	"github.com/lock14/home-settings/internal/tmux"
)

// OpenInEditor opens or previews filePath (at optional line) in the Main Neovim Editor via RPC.
func OpenInEditor(tc *tmux.Client, filePath string, focus bool, targetArg, line string, stderr io.Writer) int {
	var swToClose, swClient, swResFile string
	if constants.IsSwitcherSessionName(targetArg) {
		dockedS, swCl, swRF := tc.ResolveSwitcherContext(targetArg)
		if dockedS == "" {
			return 0
		}
		swToClose, swClient, swResFile, targetArg = targetArg, swCl, swRF, dockedS
	}

	cwd := tc.NormalizePaneCWD(envpath.SafeGetwd(), "", targetArg, "", "")
	if strings.HasPrefix(filePath, "~/") {
		filePath = envpath.ExpandUser(filePath)
	}

	sess := tc.ResolveTargetSession(targetArg)
	sessOK, workdir, initRoot, sock, dockedIn := querySessionLinkVars(tc, sess, true)
	if !sessOK {
		_, _ = fmt.Fprintf(stderr, "Error: %s\n", tmux.MissingSessionMsg(sess))
		return 1
	}

	if swToClose == "" && focus &&
		constants.IsSwitcherSessionName(dockedIn) && dock.PaneInSwitcherSession(tc, dockedIn) {
		_, swCl2, swRF2 := tc.ResolveSwitcherContext(dockedIn)
		swToClose, swClient, swResFile, targetArg = dockedIn, swCl2, swRF2, sess
	}
	if swToClose != "" && focus {
		dock.UndockSwitcherSession(tc, swToClose)
	}

	if direct := directWorkspacePath(filePath, cwd, workdir, initRoot); direct != "" {
		filePath = direct
	} else if privURL := ResolvePrivateLink(tc, filePath, cwd, targetArg); strings.HasPrefix(privURL, "file://") {
		pPath, pLine := ParseFileTarget(privURL, cwd)
		if pPath != "" {
			filePath = pPath
			if line == "" && pLine != "" {
				line = pLine
			}
		}
	} else if strings.HasPrefix(filePath, "file://") || !pathExists(filePath) {
		pPath, pLine := ParseFileTarget(filePath, cwd)
		if pPath != "" {
			filePath = pPath
			if line == "" && pLine != "" {
				line = pLine
			}
		}
	}

	if !strings.HasPrefix(filePath, "/") {
		wsRes := directWorkspacePath(filePath, cwd, workdir, initRoot)
		if wsRes == "" {
			wsRes = ResolveWorkspaceFile(tc, filePath, cwd, targetArg)
		}
		if wsRes != "" {
			d := filepath.Dir(wsRes)
			b := filepath.Base(wsRes)
			if rp, err := filepath.EvalSymlinks(d); err == nil && envpath.IsDir(d) {
				filePath = filepath.Join(rp, b)
			} else {
				filePath = wsRes
			}
		} else {
			d := filepath.Dir(filePath)
			b := filepath.Base(filePath)
			if envpath.IsDir(d) {
				if rp, err := filepath.EvalSymlinks(d); err == nil {
					filePath = filepath.Join(rp, b)
				}
			} else {
				filePath = filepath.Join(cwd, strings.TrimPrefix(filePath, "./"))
			}
		}
	}

	if sock == "" {
		sock = envpath.DefaultSessionSocketPath(sess)
	}

	prevPane := ""
	if !focus {
		prevPane = tc.Out("display-message", "-p", "-t", "="+sess+":", "#{pane_id}")
	}
	if focus {
		layout.ToggleMainPane(
			tc, "focus-editor", targetArg, layout.ToggleOpts{SkipChecktime: true, ClearQuitErr: true}, stderr,
		)
	} else {
		edPane := tc.ResolveRolePane(sess, "editor", "@ide_editor_pane", "NVIM_IDE_PANE")
		aiPane := tc.ResolveRolePane(sess, "ai", "@ide_ai_pane", "IDE_AI_PANE")
		tmPane := tc.ResolveRolePane(sess, "term", "@ide_term_pane", "IDE_TERM_PANE")
		mainWin := tc.ResolveMainWin(sess, edPane, aiPane, tmPane)
		switch {
		case tc.PaneIsParked(edPane, mainWin):
			layout.UnparkRolePane(tc, sess, "editor", mainWin, aiPane, edPane, tmPane, "")
			nvimrpc.EnsureEditorNvimRunning(tc, edPane, sock, "", "", "", sess, "")
		case !tc.PaneExists(edPane):
			layout.ToggleMainPane(
				tc, "focus-editor", targetArg, layout.ToggleOpts{SkipChecktime: true, ClearQuitErr: true}, stderr,
			)
		default:
			nvimrpc.EnsureEditorNvimRunning(tc, edPane, sock, "", "", "", sess, "")
		}
	}

	hasNvim := nvimrpc.ResolveNvimBin() != ""
	if hasNvim {
		sock = nvimrpc.WaitForEditorSocket(tc, sess, sock, 3*time.Second)
	} else if sock == "" {
		sock = tc.GetIdeVar(sess, "@ide_socket", "NVIM_IDE_SOCKET")
	}
	if sock != "" && envpath.IsLiveSocket(sock) && hasNvim {
		wsDir := shellutil.FirstNonEmpty(
			workdir, initRoot,
			tc.GetIdeVar(sess, "@ide_workdir", "IDE_WORKDIR"),
			tc.GetIdeVar(sess, "@ide_initial_root", "IDE_INITIAL_ROOT"),
			cwd,
		)
		nvimrpc.RemoteFile(sock, filePath, line, wsDir)
	}
	if focus && swToClose != "" {
		dock.CloseSwitcherSession(tc, swToClose, dock.CloseSwitcherOpts{
			Action: "switch", Target: sess, ResFileHint: swResFile,
		})
		if swResFile == "" && swClient != "" {
			tc.Runner.Run("switch-client", "-c", swClient, "-t", "="+sess)
		}
	} else if !focus && tc.PaneExists(prevPane) {
		tc.Runner.Run("select-pane", "-t", prevPane)
	}
	return 0
}

func openFileOrDirTarget(tc *tmux.Client, fpath, line, targetArg string, stderr io.Writer) bool {
	if envpath.IsFile(fpath) {
		OpenInEditor(tc, fpath, true, targetArg, line, stderr)
		return true
	}
	if envpath.IsDir(fpath) {
		if swSess := dock.CallerSwitcherSession(tc, targetArg); swSess != "" {
			dockedS, swCl, swRF := tc.ResolveSwitcherContext(swSess)
			if dockedS == "" {
				return false
			}
			dock.UndockSwitcherSession(tc, swSess)
			layout.CdIdeWorkspace(tc, fpath, dockedS, stderr)
			dock.CloseSwitcherSession(tc, swSess, dock.CloseSwitcherOpts{
				Action: "switch", Target: dockedS, ResFileHint: swRF,
			})
			if swRF == "" && swCl != "" {
				tc.Runner.Run("switch-client", "-c", swCl, "-t", "="+dockedS)
			}
			return true
		}
		layout.CdIdeWorkspace(tc, fpath, targetArg, stderr)
		return true
	}
	return false
}

func resolveAndOpenTarget(tc *tmux.Client, rawTarget, cwd, targetArg, fallbackLine string, stderr io.Writer) bool {
	parsePath, parseLine := ParseFileTarget(rawTarget, cwd)
	if parseLine == "" && fallbackLine != "" {
		parseLine = fallbackLine
	}
	if parsePath == "" {
		return false
	}
	if !strings.HasPrefix(parsePath, "/") && !strings.HasPrefix(parsePath, "~/") {
		if resolved := ResolveWorkspaceFile(tc, parsePath, cwd, targetArg); resolved != "" {
			return openFileOrDirTarget(tc, resolved, parseLine, targetArg, stderr)
		}
		return openFileOrDirTarget(tc, parsePath, parseLine, targetArg, stderr)
	}
	if openFileOrDirTarget(tc, parsePath, parseLine, targetArg, stderr) {
		return true
	}
	if resolved := ResolveWorkspaceFile(tc, parsePath, cwd, targetArg); resolved != "" {
		return openFileOrDirTarget(tc, resolved, parseLine, targetArg, stderr)
	}
	return false
}

func resolveCapturePaneTargets(tc *tmux.Client, targetArg string) [][]string {
	if envpath.WhichExecutable("tmux") == "" {
		return nil
	}
	if os.Getenv("TMUX") == "" && os.Getenv("TMUX_TMPDIR") == "" && targetArg == "" {
		return nil
	}
	if strings.HasPrefix(targetArg, "%") {
		return [][]string{{"-t", targetArg}}
	}

	contains := func(list [][]string, id string) bool {
		for _, item := range list {
			if len(item) == 2 && item[1] == id {
				return true
			}
		}
		return false
	}

	var swTargets, swPlaceholder [][]string
	if constants.IsSwitcherSessionName(targetArg) {
		var swActive, swOther [][]string
		out := tc.Out(
			"list-panes", "-t", "="+targetArg+":", "-F",
			"#{pane_active}\t#{pane_id}\t#{@ide_sw_role}\t#{@ide_sw_placeholder}",
		)
		for _, ln := range strings.Split(out, "\n") {
			p := shellutil.SplitPad(ln, "\t", 4)
			sAct, sPID, sRole, sPH := p[0], strings.TrimSpace(p[1]), strings.TrimSpace(p[2]), strings.TrimSpace(p[3])
			if sPID == "" || sRole == "list" {
				continue
			}
			if sPH == "1" {
				if !contains(swPlaceholder, sPID) {
					swPlaceholder = append(swPlaceholder, []string{"-t", sPID})
				}
				continue
			}
			if sAct == "1" {
				if !contains(swActive, sPID) {
					swActive = append(swActive, []string{"-t", sPID})
				}
			} else if !contains(swOther, sPID) {
				swOther = append(swOther, []string{"-t", sPID})
			}
		}
		swTargets = append(swActive, swOther...)
	}

	if sess := tc.ResolveTargetSession(targetArg); sess != "" {
		var activeT, otherT, parkedT [][]string
		out := tc.Out(
			"list-panes", "-s", "-t", "="+sess+":", "-F",
			"#{pane_active}\t#{pane_id}\t#{@ide_sw_placeholder}\t#{window_name}",
		)
		for _, ln := range strings.Split(out, "\n") {
			if !strings.Contains(ln, "\t") {
				continue
			}
			p := shellutil.SplitPad(ln, "\t", 4)
			isAct, pid, rPH, rWName := p[0], strings.TrimSpace(p[1]), strings.TrimSpace(p[2]), strings.TrimSpace(p[3])
			if pid == "" || rPH == "1" || contains(swTargets, pid) {
				continue
			}
			switch {
			case strings.HasPrefix(rWName, "_ide_park_"):
				if !contains(parkedT, pid) {
					parkedT = append(parkedT, []string{"-t", pid})
				}
			case isAct == "1":
				if !contains(activeT, pid) {
					activeT = append(activeT, []string{"-t", pid})
				}
			default:
				if !contains(otherT, pid) {
					otherT = append(otherT, []string{"-t", pid})
				}
			}
		}
		dockedIn := strings.TrimSpace(tc.Out("show-options", "-qv", "-t", "="+sess+":", "@ide_docked_in"))
		if constants.IsSwitcherSessionName(dockedIn) {
			dp := strings.TrimSpace(tc.Out("show-options", "-qv", "-t", "="+dockedIn+":", "@ide_sw_docked_pane"))
			if dp != "" && !contains(swTargets, dp) && !contains(activeT, dp) && !contains(otherT, dp) {
				otherT = append([][]string{{"-t", dp}}, otherT...)
			}
		}
		var combined [][]string
		combined = append(combined, swTargets...)
		combined = append(combined, activeT...)
		combined = append(combined, otherT...)
		combined = append(combined, parkedT...)
		combined = append(combined, swPlaceholder...)
		if len(combined) > 0 {
			return combined
		}
		if tc.SessionExists(sess) {
			return [][]string{{"-t", "=" + sess + ":"}}
		}
	}
	if len(swTargets) > 0 || len(swPlaceholder) > 0 {
		return append(swTargets, swPlaceholder...)
	}
	if pane := os.Getenv("TMUX_PANE"); pane != "" {
		return [][]string{{"-t", pane}}
	}
	return nil
}

// UnsplitWrappedURL stitches soft-wrapped or indented multi-line URLs across visible panes.
func UnsplitWrappedURL(tc *tmux.Client, word, targetArg string) string {
	if word == "" {
		return word
	}
	for _, pt := range resolveCapturePaneTargets(tc, targetArg) {
		joinedOut := tc.Out(append([]string{"capture-pane", "-p", "-J", "-S", "-200"}, pt...)...)
		if joinedOut == "" {
			continue
		}
		for _, m := range wrapRefRe.FindAllString(joinedOut, -1) {
			full := StripTokenWrappers(m)
			if len(full) > len(word) && (strings.HasPrefix(full, word) || strings.HasSuffix(full, word)) {
				return full
			}
		}
		if !strings.Contains(joinedOut, word) || !wrapRefRe.MatchString(joinedOut) {
			continue
		}
		rawLines := strings.Split(tc.Out(append([]string{"capture-pane", "-p", "-S", "-200"}, pt...)...), "\n")
		for idx, line := range rawLines {
			mTail := urlTailRe.FindStringSubmatch(strings.TrimSpace(line))
			if len(mTail) < 2 {
				continue
			}
			frags := []string{StripTokenWrappers(mTail[1])}
			curLine := strings.TrimRight(line, " \t\r")
			for j := idx + 1; j < len(rawLines); j++ {
				last := frags[len(frags)-1]
				endsCont := len(last) > 0 && strings.ContainsRune("-/_=?&#", rune(last[len(last)-1]))
				if !endsCont && len(curLine) < 60 {
					break
				}
				nextS := strings.TrimSpace(rawLines[j])
				if nextS == "" {
					break
				}
				toks := strings.Fields(nextS)
				cont := StripTokenWrappers(toks[0])
				if cont == "" || strings.HasPrefix(cont, "http://") || strings.HasPrefix(cont, "https://") ||
					strings.HasPrefix(cont, "file://") || strings.HasPrefix(cont, "//") ||
					!urlCharsRe.MatchString(cont) {
					break
				}
				frags = append(frags, cont)
				curLine = strings.TrimRight(rawLines[j], " \t\r")
				if len(toks) > 1 {
					break
				}
			}
			if len(frags) > 1 {
				full := strings.Join(frags, "")
				inFrags := false
				for _, f := range frags {
					if f == word {
						inFrags = true
						break
					}
				}
				if inFrags || strings.HasPrefix(full, word) || strings.HasSuffix(full, word) {
					return full
				}
			}
		}
	}
	return word
}

func unwrapToolOrToken(word string) string {
	word = StripTokenWrappers(word)
	if m := reToolCall.FindStringSubmatch(word); len(m) > 2 {
		word = strings.TrimSuffix(m[2], ")")
		word = StripTokenWrappers(word)
	}
	return word
}

func extractWordTarget(rawWord, cwd string) (string, string) {
	w := strings.TrimSpace(rawWord)
	if m := reMDLabel.FindStringSubmatch(w); len(m) > 1 {
		w = m[1]
	}
	return ParseFileTarget(unwrapToolOrToken(w), cwd)
}

// RecoverSplitOSC8Href recovers an OSC 8 href when only a leading char or <branch>@<N> suffix was wrapped.
func RecoverSplitOSC8Href(tc *tmux.Client, word, targetArg string) string {
	cleanWord := StripTokenWrappers(strings.TrimSpace(word))
	if cleanWord == "" {
		return ""
	}
	cleanNoStar := strings.TrimRight(cleanWord, "*")
	for _, pt := range resolveCapturePaneTargets(tc, targetArg) {
		escOut := tc.Out(append([]string{"capture-pane", "-e", "-p", "-J", "-S", "-500"}, pt...)...)
		if escOut == "" {
			continue
		}
		cleanEsc := sgrStripRe.ReplaceAllString(escOut, "")
		matches := splitOSC8Re.FindAllStringSubmatchIndex(cleanEsc, -1)
		for i := len(matches) - 1; i >= 0; i-- {
			m := matches[i]
			candHref, pfx, sfx := cleanEsc[m[2]:m[3]], cleanEsc[m[4]:m[5]], cleanEsc[m[6]:m[7]]
			combined := pfx + sfx
			if combined == cleanWord || StripTokenWrappers(combined) == cleanWord {
				return candHref
			}
		}
		sfxMatches := suffixOSC8Re.FindAllStringSubmatch(cleanEsc, -1)
		for i := len(sfxMatches) - 1; i >= 0; i-- {
			pfx, candHref, sfx := sfxMatches[i][1], sfxMatches[i][2], sfxMatches[i][3]
			combined := pfx + sfx
			sc := StripTokenWrappers(combined)
			sp := StripTokenWrappers(pfx)
			if combined == cleanWord || combined == cleanNoStar || sc == cleanWord || sc == cleanNoStar ||
				pfx == cleanWord || pfx == cleanNoStar || sp == cleanWord || sp == cleanNoStar {
				return candHref
			}
		}
		for i := len(matches) - 1; i >= 0; i-- {
			m := matches[i]
			candHref, pfx, sfx := cleanEsc[m[2]:m[3]], cleanEsc[m[4]:m[5]], cleanEsc[m[6]:m[7]]
			combined := pfx + sfx
			sfxStripped := strings.TrimLeft(sfx, constants.TmuxWordSeps)
			if len(pfx) == 1 && len(sfxStripped) >= 2 &&
				(sfxStripped == cleanWord || StripTokenWrappers(sfxStripped) == cleanWord) {
				return candHref
			}
			if p, _ := ParseFileTarget(StripTokenWrappers(combined), ""); p == cleanWord {
				return candHref
			}
			if len(sfx) > 0 && strings.ContainsRune("-_./:", rune(sfx[len(sfx)-1])) {
				if cm := contLineRe.FindStringSubmatch(cleanEsc[m[1]:]); len(cm) > 1 {
					cont := StripTokenWrappers(cm[1])
					fullComb := StripTokenWrappers(combined + cont)
					if fullComb == cleanWord || (len(cont) >= 3 && cont == cleanWord) {
						return candHref
					}
				}
			}
		}
	}
	return ""
}

const markdownAnchorLua = `local s = ...
local ok, p = pcall(vim.treesitter.get_parser, 0, "markdown")
if not ok or not p then return 0 end
local t = (p:parse() or {})[1]
if not t then return 0 end
local q = vim.treesitter.query.parse("markdown", "(atx_heading (inline) @h)")
local seen = {}
for _, n in q:iter_captures(t:root(), 0) do
  local h = vim.treesitter.get_node_text(n, 0):gsub("^%s+", ""):gsub("%s+$", "")
    :gsub("%[(.-)%]%b()", "%1"):gsub("%[(.-)%]%b[]", "%1"):gsub("<[^>]+>", "")
    :gsub("–", ""):gsub("—", ""):gsub("‘", ""):gsub("’", ""):gsub("“", ""):gsub("”", "")
  h = vim.fn.tolower(h):gsub("%p", function(c) return (c == "-" or c == "_") and c or "" end):gsub(" ", "-")
  local c = seen[h] or 0
  seen[h] = c + 1
  if (c == 0 and h == s) or (string.format("%s-%d", h, c) == s) then
    local l = (n:range()) + 1
    vim.cmd("normal! m'")
    vim.cmd(string.format("keepjumps call cursor(%d, 1) | normal! ^zz", l))
    return l
  end
end
return 0`

func jumpNvimMarkdownAnchor(tc *tmux.Client, anchor, targetArg string, focus bool, stderr io.Writer) bool {
	slug := strings.ToLower(strings.TrimSpace(unquotePath(strings.TrimLeft(anchor, "#"))))
	if slug == "" {
		return false
	}
	var swToClose, swClient, swResFile string
	if focus {
		if candSw := dock.CallerSwitcherSession(tc, targetArg); candSw != "" {
			dockedS, swCl, swRF := tc.ResolveSwitcherContext(candSw)
			if dockedS == "" {
				return false
			}
			swToClose, swClient, swResFile, targetArg = candSw, swCl, swRF, dockedS
		}
	}
	sess := tc.ResolveTargetSession(targetArg)
	if sess == "" || !tc.SessionExists(sess) {
		return false
	}
	if swToClose != "" && focus {
		dock.UndockSwitcherSession(tc, swToClose)
	}
	if focus {
		layout.ToggleMainPane(
			tc, "focus-editor", sess, layout.ToggleOpts{SkipChecktime: true, ClearQuitErr: true}, stderr,
		)
	}
	hasNvim := nvimrpc.ResolveNvimBin() != ""
	var sock string
	if hasNvim {
		sock = nvimrpc.EnsureSessionEditorSocket(tc, sess, "", "")
	} else {
		sock = tc.GetIdeVar(sess, "@ide_socket", "NVIM_IDE_SOCKET")
	}
	if sock == "" || !envpath.IsLiveSocket(sock) {
		return false
	}
	out, ok := nvimrpc.ExecLuaWithFallback(sock, markdownAnchorLua, slug)
	jumped := ok && out != "" && out != "0"
	if jumped && focus && swToClose != "" {
		dock.CloseSwitcherSession(tc, swToClose, dock.CloseSwitcherOpts{
			Action: "switch", Target: sess, ResFileHint: swResFile,
		})
		if swResFile == "" && swClient != "" {
			tc.Runner.Run("switch-client", "-c", swClient, "-t", "="+sess)
		}
	}
	return jumped
}

func openOSC8Href(tc *tmux.Client, href, word, cwd, targetArg string, stderr io.Writer) (int, bool) {
	if strings.HasPrefix(href, "#") {
		if jumpNvimMarkdownAnchor(tc, href, targetArg, true, stderr) {
			return 0, true
		}
		return 0, false
	}
	if !strings.HasPrefix(href, "file://") {
		if priv := ResolvePrivateLink(tc, href, cwd, targetArg); priv != "" {
			href = priv
		}
	}
	if strings.HasPrefix(href, "file://") || !reScheme.MatchString(href) {
		hrefPath, hrefLine := ParseFileTarget(href, cwd)
		if hrefLine == "" && word != "" {
			wPath, wLine := extractWordTarget(word, cwd)
			if wLine != "" && filepath.Base(hrefPath) == filepath.Base(wPath) {
				hrefLine = wLine
			}
		}
		frag := ""
		if hrefLine == "" {
			if idx := strings.LastIndexByte(href, '#'); idx >= 0 {
				frag = href[idx+1:]
			}
		}
		if resolveAndOpenTarget(tc, href, cwd, targetArg, hrefLine, stderr) {
			if frag != "" {
				jumpNvimMarkdownAnchor(tc, frag, targetArg, false, stderr)
			}
			return 0, true
		}
	} else if strings.HasPrefix(href, "http://") || strings.HasPrefix(href, "https://") {
		if tc.OpenBrowserURL(href, targetArg) {
			return 0, true
		}
		return 1, true
	}
	return 0, false
}

func openEmbeddedFileURI(tc *tmux.Client, word, lblPath, lblLine, cwd, targetArg string, stderr io.Writer) bool {
	m := reFileURI.FindStringSubmatch(word)
	if len(m) < 2 {
		return false
	}
	embHref := UnsplitWrappedURL(tc, m[1], targetArg)
	for len(embHref) > 7 && strings.ContainsRune(",;.", rune(embHref[len(embHref)-1])) && !pathExists(embHref[7:]) {
		embHref = embHref[:len(embHref)-1]
	}
	embPath, embLine := ParseFileTarget(embHref, cwd)
	fbLine := ""
	if embLine == "" && lblLine != "" && filepath.Base(embPath) == filepath.Base(lblPath) {
		fbLine = lblLine
	}
	return resolveAndOpenTarget(tc, embHref, cwd, targetArg, fbLine, stderr)
}

func normalizeClickedWord(word string) string {
	if m := reMDLink.FindStringSubmatch(word); len(m) > 1 {
		word = m[1]
	} else if m := reMDDestTail.FindStringSubmatch(word); len(m) > 1 {
		word = m[1]
	}
	return unwrapToolOrToken(word)
}

// OpenIdeLink routes Ctrl+Click or Alt+Click OSC 8 / plain-text tokens into Neovim or browser.
func OpenIdeLink(tc *tmux.Client, href, word, cwd, targetArg string, stderr io.Writer) int {
	if constants.IsSwitcherSessionName(targetArg) {
		if strings.TrimSpace(tc.Out("show-options", "-qv", "-t", "="+targetArg+":", "@ide_sw_docked_pane")) == "" {
			if selS := tc.ResolveTargetSession(targetArg); selS != "" {
				cwd = shellutil.FirstNonEmpty(
					tc.GetIdeVar(selS, "@ide_workdir", "IDE_WORKDIR"),
					tc.GetIdeVar(selS, "@ide_initial_root", "IDE_INITIAL_ROOT"),
					cwd,
				)
			}
		}
	}
	cwd = tc.NormalizePaneCWD(cwd, "", targetArg, "", "")
	if os.Getenv("TMUX") != "" || os.Getenv("TMUX_TMPDIR") != "" || targetArg != "" {
		tc.Runner.Run("set-option", "-gq", "word-separators", constants.TmuxWordSeps)
	}

	if href == "" && word != "" {
		href = RecoverSplitOSC8Href(tc, word, targetArg)
	}
	if href != "" {
		if rc, handled := openOSC8Href(tc, href, word, cwd, targetArg, stderr); handled {
			return rc
		}
	}

	word = strings.TrimSpace(word)
	if word == "" {
		return 0
	}

	var bracketLabel, lblPath, lblLine string
	if m := reMDLabel.FindStringSubmatch(word); len(m) > 1 {
		bracketLabel = StripTokenWrappers(m[1])
		lblPath, lblLine = ParseFileTarget(bracketLabel, cwd)
	}
	if openEmbeddedFileURI(tc, word, lblPath, lblLine, cwd, targetArg, stderr) {
		return 0
	}

	word = normalizeClickedWord(word)
	if word == "" {
		return 0
	}
	word = UnsplitWrappedURL(tc, word, targetArg)
	if privURL := ResolvePrivateLink(tc, word, cwd, targetArg); privURL != "" {
		if strings.HasPrefix(privURL, "file://") {
			pPath, pLine := ParseFileTarget(privURL, cwd)
			fbLine := ""
			if pLine == "" && lblLine != "" && filepath.Base(pPath) == filepath.Base(lblPath) {
				fbLine = lblLine
			}
			privFrag := ""
			if pLine == "" && fbLine == "" {
				if idx := strings.LastIndexByte(privURL, '#'); idx >= 0 {
					privFrag = privURL[idx+1:]
				}
			}
			if resolveAndOpenTarget(tc, privURL, cwd, targetArg, fbLine, stderr) {
				if privFrag != "" {
					jumpNvimMarkdownAnchor(tc, privFrag, targetArg, false, stderr)
				}
				return 0
			}
		}
		if tc.OpenBrowserURL(privURL, targetArg) {
			return 0
		}
		return 1
	}

	if strings.HasPrefix(word, "http://") || strings.HasPrefix(word, "https://") {
		if tc.OpenBrowserURL(word, targetArg) {
			return 0
		}
		return 1
	}

	wpCand, wlCand := ParseFileTarget(word, cwd)
	fbWordLine := ""
	if wlCand == "" && lblLine != "" && filepath.Base(wpCand) == filepath.Base(lblPath) {
		fbWordLine = lblLine
	}
	if resolveAndOpenTarget(tc, word, cwd, targetArg, fbWordLine, stderr) {
		return 0
	}

	if strings.Contains(word, "...") && strings.ContainsRune(word, '/') {
		truncBase := word[strings.LastIndexByte(word, '/')+1:]
		if truncBase != "" && truncBase != word &&
			resolveAndOpenTarget(tc, truncBase, cwd, targetArg, lblLine, stderr) {
			return 0
		}
	}

	if bracketLabel != "" && bracketLabel != word {
		if lblPriv := ResolvePrivateLink(tc, bracketLabel, cwd, targetArg); strings.HasPrefix(lblPriv, "file://") &&
			resolveAndOpenTarget(tc, lblPriv, cwd, targetArg, "", stderr) {
			return 0
		}
		if resolveAndOpenTarget(tc, bracketLabel, cwd, targetArg, "", stderr) {
			return 0
		}
	}
	return 0
}
