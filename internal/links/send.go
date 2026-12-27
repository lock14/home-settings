package links

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/lock14/home-settings/internal/constants"
	"github.com/lock14/home-settings/internal/dock"
	"github.com/lock14/home-settings/internal/envpath"
	"github.com/lock14/home-settings/internal/fleet"
	"github.com/lock14/home-settings/internal/layout"
	"github.com/lock14/home-settings/internal/proc"
	"github.com/lock14/home-settings/internal/shellutil"
	"github.com/lock14/home-settings/internal/tmux"
)

func formatAIRef(tc *tmux.Client, rawRef, sess, aiPane string) string {
	stripped := strings.TrimSpace(rawRef)
	rawAICWD := strings.TrimSpace(tc.Out("display-message", "-p", "-t", aiPane, "#{pane_current_path}"))
	aiCWD := tc.NormalizePaneCWD(rawAICWD, sess, "", "", "")
	workdir := tc.GetIdeVar(sess, "@ide_workdir", "IDE_WORKDIR")
	initRoot := tc.GetIdeVar(sess, "@ide_initial_root", "IDE_INITIAL_ROOT")
	var candRoots []string
	for _, r := range []string{aiCWD, workdir, initRoot} {
		if r != "" {
			candRoots = append(candRoots, r)
		}
	}
	baseCWD := shellutil.FirstNonEmpty(aiCWD, workdir, initRoot)

	existingTarget := func(p string) string {
		if p == "" {
			return ""
		}
		if filepath.IsAbs(p) {
			if pathExists(p) {
				return p
			}
			return ""
		}
		for _, root := range candRoots {
			joined := filepath.Join(root, p)
			if pathExists(joined) {
				return joined
			}
		}
		if pathExists(p) {
			if abs, err := filepath.Abs(p); err == nil {
				return abs
			}
			return p
		}
		return ""
	}

	var rawPath, l1S, l2S string
	if ex := existingTarget(stripped); ex != "" {
		rawPath = ex
	} else {
		m := sendRefSpecRe.FindStringSubmatch(stripped)
		if len(m) < 4 {
			return "@" + stripped + " "
		}
		rawPath, l1S, l2S = m[1], m[2], m[3]
		if rawPath == "" {
			rawPath, l1S, l2S = stripped, "", ""
		}
	}

	suffix := ""
	if l1S != "" && l2S != "" {
		a, _ := strconv.Atoi(l1S)
		b, _ := strconv.Atoi(l2S)
		lo, hi := a, b
		if lo > hi {
			lo, hi = hi, lo
		}
		if lo < 1 {
			lo = 1
		}
		if hi < 1 {
			hi = 1
		}
		if lo == hi {
			suffix = fmt.Sprintf("#L%d", lo)
		} else {
			suffix = fmt.Sprintf("#L%d-L%d", lo, hi)
		}
	} else if l1S != "" {
		n, _ := strconv.Atoi(l1S)
		if n < 1 {
			n = 1
		}
		suffix = fmt.Sprintf("#L%d", n)
	}

	var absPath string
	switch {
	case existingTarget(rawPath) != "":
		absPath, _ = filepath.Abs(existingTarget(rawPath))
	case filepath.IsAbs(rawPath):
		absPath, _ = filepath.Abs(rawPath)
	case baseCWD != "":
		absPath, _ = filepath.Abs(filepath.Join(baseCWD, rawPath))
	default:
		absPath, _ = filepath.Abs(rawPath)
	}

	var realFile string
	if pathExists(absPath) {
		if rp, err := filepath.EvalSymlinks(absPath); err == nil {
			realFile = rp
		} else {
			realFile = absPath
		}
	} else {
		parent := filepath.Dir(absPath)
		realParent := parent
		if envpath.IsDir(parent) {
			if rp, err := filepath.EvalSymlinks(parent); err == nil {
				realParent = rp
			}
		}
		realFile = filepath.Join(realParent, filepath.Base(absPath))
	}

	realBase := baseCWD
	if baseCWD != "" && envpath.IsDir(baseCWD) {
		if rp, err := filepath.EvalSymlinks(baseCWD); err == nil {
			realBase = rp
		}
	}

	inWorkspace := false
	for _, cr := range candRoots {
		rr := cr
		if envpath.IsDir(cr) {
			if rp, err := filepath.EvalSymlinks(cr); err == nil {
				rr = rp
			}
		} else if abs, err := filepath.Abs(cr); err == nil {
			rr = abs
		}
		if rr == "/" {
			continue
		}
		if rel, err := filepath.Rel(rr, realFile); err == nil && rel != ".." && !strings.HasPrefix(rel, "../") {
			inWorkspace = true
			break
		}
	}

	displayPath := realFile
	if inWorkspace && realBase != "" {
		if rel, err := filepath.Rel(realBase, realFile); err == nil {
			displayPath = rel
		}
	}
	return "@" + displayPath + suffix + " "
}

// StripBracketedPasteEscapes iteratively strips ESC[200~ / ESC[201~ bracketed-paste control sequences.
func StripBracketedPasteEscapes(text string) string {
	cleaned := text
	for bracketedPasteEscRe.MatchString(cleaned) {
		cleaned = bracketedPasteEscRe.ReplaceAllString(cleaned, "")
	}
	return cleaned
}

// SendToAI stages context into the target AI Agent prompt via _ide_send_<pid> buffer without Enter.
func SendToAI(
	tc *tmux.Client,
	sendMode, sendPayload string,
	noFocus, switchSession bool,
	targetArg string,
	stdin io.Reader,
	stderr io.Writer,
) int {
	if sendMode == "" {
		_, _ = fmt.Fprintln(stderr, "Error: 'ide send' requires '--stdin', '--ref <PATH>', or '<TEXT>'.")
		return 1
	}
	originSess := ""
	if os.Getenv("TMUX") != "" {
		originSess = tc.CurrentIdeSession()
	}
	sess := tc.ResolveTargetSession(targetArg)
	if sess == "" || !tc.SessionExists(sess) {
		_, _ = fmt.Fprintf(stderr, "Error: %s\n", tmux.MissingSessionMsg(sess))
		return 1
	}

	var stdinText string
	switch sendMode {
	case "stdin":
		b, _ := io.ReadAll(io.LimitReader(stdin, 4<<20))
		stdinText = string(b)
		if stdinText == "" {
			return 0
		}
	case "ref":
		if strings.TrimSpace(sendPayload) == "" {
			return 0
		}
	default:
		if sendPayload == "" {
			return 0
		}
	}

	aiPane := tc.ResolveRolePane(sess, "ai", "@ide_ai_pane", "IDE_AI_PANE")
	if !tc.PaneExists(aiPane) {
		errMsg := fmt.Sprintf("Refused to send to '%s': AI pane is not running an AI CLI.", sess)
		tc.Runner.Run("display-message", "-d", "4000", "-t", "="+sess+":", tmux.EscapeTmuxFormat(errMsg))
		_, _ = fmt.Fprintf(stderr, "Error: %s\n", errMsg)
		return 1
	}
	aiInfo := tc.Out("display-message", "-p", "-t", aiPane, "#{pane_pid}"+constants.TmuxSep+"#{pane_current_command}")
	aiPID, aiCmd, _ := strings.Cut(aiInfo, constants.TmuxSep)
	if !proc.PaneHasChildProcs(aiPID, aiCmd) {
		errMsg := fmt.Sprintf(
			"Refused to send to '%s': AI pane is at an idle shell prompt (launch an AI CLI first).",
			sess,
		)
		tc.Runner.Run("display-message", "-d", "4000", "-t", "="+sess+":", tmux.EscapeTmuxFormat(errMsg))
		_, _ = fmt.Fprintf(stderr, "Error: %s\n", errMsg)
		return 1
	}

	effNoFocus := noFocus && !switchSession
	inSwTarget := constants.IsSwitcherSessionName(targetArg) && !switchSession
	prevPane := ""
	if effNoFocus {
		prevPane = tc.Out("display-message", "-p", "-t", "="+sess+":", "#{pane_id}")
	}
	if !effNoFocus {
		tgt := sess
		if inSwTarget {
			tgt = targetArg
		}
		layout.ToggleMainPane(tc, "focus-ai", tgt, layout.ToggleOpts{ClearQuitErr: true}, stderr)
		aiPane = tc.ResolveRolePane(sess, "ai", "@ide_ai_pane", "IDE_AI_PANE")
	} else {
		edPane := tc.ResolveRolePane(sess, "editor", "@ide_editor_pane", "NVIM_IDE_PANE")
		tmPane := tc.ResolveRolePane(sess, "term", "@ide_term_pane", "IDE_TERM_PANE")
		mainWin := tc.ResolveMainWin(sess, edPane, aiPane, tmPane)
		if tc.PaneIsParked(aiPane, mainWin) {
			wasZoomed := mainWin != "" && tc.Out("display-message", "-p", "-t", mainWin, "#{window_zoomed_flag}") == "1"
			layout.UnparkRolePane(tc, sess, "ai", mainWin, aiPane, edPane, tmPane, "")
			if tc.PaneExists(prevPane) {
				tc.Runner.Run("select-pane", "-t", prevPane)
				if wasZoomed && tc.Out("display-message", "-p", "-t", mainWin, "#{window_zoomed_flag}") == "0" {
					tc.Runner.Run("resize-pane", "-Z", "-t", prevPane)
				}
			}
		}
	}
	if !tc.PaneExists(aiPane) {
		_, _ = fmt.Fprintf(stderr, "Error: Could not resolve AI pane for session '%s'.\n", sess)
		return 1
	}

	var payload string
	switch sendMode {
	case "stdin":
		payload = stdinText
	case "ref":
		payload = formatAIRef(tc, sendPayload, sess, aiPane)
	default:
		payload = sendPayload
	}
	payload = StripBracketedPasteEscapes(payload)
	if payload == "" {
		return 0
	}

	bufName := fmt.Sprintf("_ide_send_%d", os.Getpid())
	loadRC := 1
	if _, ok := tc.Runner.(tmux.InputRunner); ok {
		_, loadRC = tc.RunInput([]byte(payload), "load-buffer", "-b", bufName, "-")
	} else {
		tf, err := os.CreateTemp("", "ide-send.*")
		if err != nil {
			return 1
		}
		tmpPath := tf.Name()
		_, _ = tf.WriteString(payload)
		_ = tf.Close()
		defer func() { _ = os.Remove(tmpPath) }()
		_, loadRC = tc.Runner.Run("load-buffer", "-b", bufName, tmpPath)
	}

	if loadRC == 0 {
		if tc.Out("display-message", "-p", "-t", aiPane, "#{pane_in_mode}") == "1" {
			tc.Runner.Run("copy-mode", "-q", "-t", aiPane)
		}
		if _, pRC := tc.Runner.Run("paste-buffer", "-p", "-d", "-b", bufName, "-t", aiPane); pRC != 0 {
			if !strings.ContainsAny(payload, "\r\n") {
				tc.Runner.Run("paste-buffer", "-d", "-b", bufName, "-t", aiPane)
			} else {
				tc.Runner.Run("delete-buffer", "-b", bufName)
				_, _ = fmt.Fprintf(stderr, "Error: Refused non-bracketed paste of multiline payload into '%s'.\n", sess)
				return 1
			}
		}
		tc.Runner.Run("delete-buffer", "-b", bufName)
	}

	if switchSession {
		rc := dock.SwitchOrAttachSession(tc, sess, originSess, "")
		fleet.AckAISession(tc, []string{sess}, true, false, false)
		return rc
	}
	return 0
}
