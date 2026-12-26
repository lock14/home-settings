package layout

import (
	"fmt"
	"io"
	"os"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/lock14/home-settings/internal/constants"
	"github.com/lock14/home-settings/internal/dock"
	"github.com/lock14/home-settings/internal/envpath"
	"github.com/lock14/home-settings/internal/fleet"
	"github.com/lock14/home-settings/internal/nvimrpc"
	"github.com/lock14/home-settings/internal/proc"
	"github.com/lock14/home-settings/internal/shellutil"
	"github.com/lock14/home-settings/internal/tmux"
)

type togglePaneInfo struct {
	wid, wname, role string
	left, top        int
	active, zoomed   string
	lastPane         string
	pid, cmd         string
	launchTS, path   string
}

type toggleState struct {
	tc            *tmux.Client
	sess          string
	mode          string
	skipChecktime bool

	editorPane, aiPane, termPane, mainWin, layoutMode, sock, aiCLI string
	initRoot, workdirOpt, lastPaneID, lastNonAI, quitErrCur        string
	snapAIState, snapAIAttn, snapAIMsg, snapDockedIn               string
	curDir                                                         string
	activePane, activeRole, lastPane, mainWinZoomed                string
	startedInAI                                                    bool
	edJustHealed, aiJustHealed, termJustHealed, layoutMutated      bool

	panes       map[string]togglePaneInfo
	pendingCmds []string
}

func (s *toggleState) querySnapshot() (string, int) {
	return s.tc.Runner.Run(
		"display-message", "-p", "-t", "="+s.sess+":",
		strings.Join([]string{
			"OPTS", "#{@ide_editor_pane}", "#{@ide_ai_pane}", "#{@ide_term_pane}",
			"#{@ide_main_win}", "#{@ide_layout_mode}", "#{@ide_socket}",
			"#{@ide_ai_cli}", "#{@ide_initial_root}", "#{@ide_workdir}",
			"#{@ide_last_pane_id}", "#{@ide_last_non_ai}", "#{@ide_quit_err}",
			"#{@ide_ai_state}", "#{@ide_ai_attn}", "#{@ide_ai_msg}", "#{@ide_docked_in}",
		}, constants.TmuxSep),
		";",
		"list-panes", "-s", "-t", "="+s.sess+":", "-F",
		strings.Join([]string{
			"PANE", "#{pane_id}", "#{window_id}", "#{window_name}", "#{@ide_role}",
			"#{pane_left}", "#{pane_top}", "#{pane_active}", "#{window_zoomed_flag}",
			"#{@ide_last_pane}", "#{pane_pid}", "#{pane_current_command}",
			"#{@ide_nvim_launch_ts}", "#{pane_current_path}",
		}, constants.TmuxSep),
	)
}

func (s *toggleState) parseSnapshot(raw string) {
	s.panes = make(map[string]togglePaneInfo)
	optsPfx := "OPTS" + constants.TmuxSep
	panePfx := "PANE" + constants.TmuxSep
	for _, ln := range strings.Split(raw, "\n") {
		ln = strings.TrimRight(ln, "\r")
		if strings.HasPrefix(ln, optsPfx) {
			op := shellutil.SplitPad(ln[len(optsPfx):], constants.TmuxSep, 16)
			s.editorPane, s.aiPane, s.termPane, s.mainWin, s.layoutMode, s.sock, s.aiCLI =
				op[0], op[1], op[2], op[3], op[4], op[5], op[6]
			s.initRoot, s.workdirOpt, s.lastPaneID, s.lastNonAI, s.quitErrCur =
				op[7], op[8], op[9], op[10], op[11]
			s.snapAIState, s.snapAIAttn, s.snapAIMsg, s.snapDockedIn = op[12], op[13], op[14], op[15]
		} else if strings.HasPrefix(ln, panePfx) {
			pp := strings.Split(ln[len(panePfx):], constants.TmuxSep)
			if len(pp) >= 13 {
				left, e1 := strconv.Atoi(pp[4])
				top, e2 := strconv.Atoi(pp[5])
				if e1 == nil && e2 == nil {
					s.panes[pp[0]] = togglePaneInfo{
						wid: pp[1], wname: pp[2], role: pp[3], left: left, top: top,
						active: pp[6], zoomed: pp[7], lastPane: pp[8],
						pid: pp[9], cmd: pp[10], launchTS: pp[11], path: pp[12],
					}
				}
			}
		}
	}
}

func (s *toggleState) resolveCachedRole(curP, role, optName, envName string, checkEnv bool) string {
	if curP != "" {
		if _, ok := s.panes[curP]; ok {
			return curP
		}
	}
	for pid, p := range s.panes {
		if p.role == role {
			s.tc.SetIdeVar(s.sess, optName, envName, pid)
			return pid
		}
	}
	if checkEnv {
		envLine := s.tc.Out("show-environment", "-t", "="+s.sess, envName)
		pfx := envName + "="
		if strings.HasPrefix(envLine, pfx) {
			fb := envLine[len(pfx):]
			if _, ok := s.panes[fb]; fb != "" && ok {
				return fb
			}
		}
	}
	return ""
}

func (s *toggleState) healMissingPanes(needTerm bool) {
	if s.aiPane == "" || s.editorPane == "" || (s.termPane == "" && needTerm) {
		type posRow struct {
			left, top int
			pid, role string
		}
		var rows []posRow
		for pid, p := range s.panes {
			if p.wid == s.mainWin {
				rows = append(rows, posRow{p.left, p.top, pid, p.role})
			}
		}
		sort.Slice(rows, func(i, j int) bool {
			if rows[i].left != rows[j].left {
				return rows[i].left < rows[j].left
			}
			return rows[i].top < rows[j].top
		})
		if s.aiPane == "" {
			for _, r := range rows {
				if r.left == 0 && r.top == 0 && (r.role == "" || r.role == "ai") {
					s.aiPane = r.pid
					p := s.panes[r.pid]
					p.role = "ai"
					s.panes[r.pid] = p
					s.tc.Runner.Run("set-option", "-p", "-t", s.aiPane, "@ide_role", "ai")
					s.tc.SetIdeVar(s.sess, "@ide_ai_pane", "IDE_AI_PANE", s.aiPane)
					break
				}
			}
		}
		if s.editorPane == "" {
			for _, r := range rows {
				if r.left > 0 && (r.role == "" || r.role == "editor") {
					s.editorPane = r.pid
					p := s.panes[r.pid]
					p.role = "editor"
					s.panes[r.pid] = p
					s.tc.Runner.Run("set-option", "-p", "-t", s.editorPane, "@ide_role", "editor")
					s.tc.SetIdeVar(s.sess, "@ide_editor_pane", "NVIM_IDE_PANE", s.editorPane)
					break
				}
			}
		}
		if s.termPane == "" && needTerm {
			for _, r := range rows {
				if r.left == 0 && r.top > 0 && (r.role == "" || r.role == "term") {
					s.termPane = r.pid
					p := s.panes[r.pid]
					p.role = "term"
					s.panes[r.pid] = p
					s.tc.Runner.Run("set-option", "-p", "-t", s.termPane, "@ide_role", "term")
					s.tc.SetIdeVar(s.sess, "@ide_term_pane", "IDE_TERM_PANE", s.termPane)
					break
				}
			}
		}
	}

	rawCurDir := shellutil.FirstNonEmpty(s.panes[s.editorPane].path, s.panes[s.aiPane].path)
	s.curDir = s.tc.NormalizePaneCWD(rawCurDir, s.sess, "", s.workdirOpt, s.initRoot)
	if s.initRoot == "" {
		s.initRoot = s.curDir
	}

	if s.editorPane != "" && s.aiPane != "" && (s.termPane != "" || !needTerm) {
		return
	}
	s.layoutMutated = true
	wasZoomed := shellutil.FirstNonEmpty(
		s.tc.Out("display-message", "-p", "-t", s.mainWin, "#{window_zoomed_flag}"),
		"0",
	)
	if wasZoomed == "1" {
		s.tc.Runner.Run("resize-pane", "-Z", "-t", s.mainWin)
	}
	if s.editorPane == "" {
		s.editorPane = HealSplitForRole(s.tc, s.sess, "editor", s.mainWin, s.aiPane, s.editorPane, s.termPane, s.curDir,
			sessionEnvFlags(s.sess, s.aiCLI, s.sock, s.initRoot, "", ""))
		if s.editorPane != "" {
			s.edJustHealed = true
			s.tc.Runner.Run("set-option", "-p", "-t", s.editorPane, "@ide_role", "editor")
			s.tc.SetIdeVars(s.sess, []tmux.IdeVarPair{
				{Opt: "@ide_editor_pane", Env: "NVIM_IDE_PANE", Val: s.editorPane},
				{Opt: "@ide_ed_parked", Env: "IDE_ED_PARKED", Val: "0"},
			})
			nvimrpc.SendEditorLaunchKeys(s.tc, s.editorPane, s.sock, "")
		}
	}
	if s.aiPane == "" {
		s.aiPane = HealSplitForRole(s.tc, s.sess, "ai", s.mainWin, s.aiPane, s.editorPane, s.termPane, s.curDir,
			sessionEnvFlags(s.sess, s.aiCLI, s.sock, s.initRoot, s.editorPane, ""))
		if s.aiPane != "" {
			s.aiJustHealed = true
			s.tc.Runner.Run(
				"set-option", "-p", "-t", s.aiPane, "@ide_role", "ai", ";",
				"set-option", "-p", "-t", s.aiPane, "@ide_owner_sess", s.sess,
			)
			s.tc.SetIdeVars(s.sess, []tmux.IdeVarPair{
				{Opt: "@ide_ai_pane", Env: "IDE_AI_PANE", Val: s.aiPane},
				{Opt: "@ide_ai_parked", Env: "IDE_AI_PARKED", Val: "0"},
				{Opt: "@ide_ai_state", Env: "IDE_AI_STATE", Val: ""},
				{Opt: "@ide_ai_attn", Env: "IDE_AI_ATTN", Val: "0"},
				{Opt: "@ide_ai_attn_ts", Env: "IDE_AI_ATTN_TS", Val: ""},
				{Opt: "@ide_ai_state_ts", Env: "IDE_AI_STATE_TS", Val: strconv.FormatInt(time.Now().Unix(), 10)},
				{Opt: "@ide_ai_msg", Env: "IDE_AI_MSG", Val: ""},
			})
			s.snapAIState, s.snapAIAttn, s.snapAIMsg = "", "0", ""
			if aiCmd := proc.ResolveAICmd(s.aiCLI); aiCmd != "" {
				s.tc.Runner.Run("send-keys", "-t", s.aiPane, " "+aiCmd, "C-m")
			}
		}
	}
	if s.termPane == "" && needTerm {
		s.termPane = HealSplitForRole(s.tc, s.sess, "term", s.mainWin, s.aiPane, s.editorPane, s.termPane, s.curDir,
			sessionEnvFlags(s.sess, s.aiCLI, s.sock, s.initRoot, s.editorPane, ""))
		if s.termPane != "" {
			s.termJustHealed = true
			s.tc.Runner.Run("set-option", "-p", "-t", s.termPane, "@ide_role", "term")
			s.tc.SetIdeVars(s.sess, []tmux.IdeVarPair{
				{Opt: "@ide_term_pane", Env: "IDE_TERM_PANE", Val: s.termPane},
				{Opt: "@ide_term_parked", Env: "IDE_TERM_PARKED", Val: "0"},
			})
		}
	}
	if wasZoomed == "1" && s.tc.Out("display-message", "-p", "-t", s.mainWin, "#{window_zoomed_flag}") == "0" {
		s.tc.Runner.Run("resize-pane", "-Z", "-t", s.mainWin)
	}
}

func (s *toggleState) inWin(paneID string) bool {
	if paneID == "" || s.mainWin == "" {
		return false
	}
	if !s.layoutMutated {
		p, ok := s.panes[paneID]
		return ok && p.wid == s.mainWin
	}
	return s.tc.PaneInWin(paneID, s.mainWin)
}

func (s *toggleState) isParked(paneID string) bool {
	if paneID == "" || s.mainWin == "" {
		return false
	}
	if !s.layoutMutated {
		p, ok := s.panes[paneID]
		return ok && p.wid != s.mainWin
	}
	return s.tc.PaneIsParked(paneID, s.mainWin)
}

func (s *toggleState) unpark(role, sockArg string) {
	targetP := PaneForRole(role, s.aiPane, s.editorPane, s.termPane)
	if !s.layoutMutated && !s.isParked(targetP) {
		return
	}
	UnparkRolePane(s.tc, s.sess, role, s.mainWin, s.aiPane, s.editorPane, s.termPane, sockArg)
	s.layoutMutated = true
}

func (s *toggleState) ensureEdNvim() bool {
	var cachedCmd, cachedTS, pidHint string
	if !s.layoutMutated {
		if ed, ok := s.panes[s.editorPane]; ok {
			cachedCmd, cachedTS, pidHint = ed.cmd, ed.launchTS, ed.pid
		}
	}
	return nvimrpc.EnsureEditorNvimRunning(s.tc, s.editorPane, s.sock, "", cachedCmd, cachedTS, s.sess, pidHint)
}

func (s *toggleState) flushPending() {
	if len(s.pendingCmds) > 0 {
		s.tc.Runner.Run(s.pendingCmds...)
		s.pendingCmds = nil
	}
}

func (s *toggleState) focusWinPane(targetP string) {
	pre := s.pendingCmds
	s.pendingCmds = nil
	if !s.layoutMutated && s.activePane != "" {
		FocusPanePreservingZoom(s.tc, s.mainWin, targetP, s.activePane, s.mainWinZoomed, true, pre)
	} else {
		FocusPanePreservingZoom(s.tc, s.mainWin, targetP, "", "", false, pre)
	}
}

func (s *toggleState) recordNonAIOrigin() {
	if s.activePane != "" && !s.startedInAI && s.inWin(s.activePane) {
		if len(s.pendingCmds) > 0 {
			s.pendingCmds = append(s.pendingCmds, ";")
		}
		s.pendingCmds = append(s.pendingCmds,
			"set-option", "-q", "-t", "="+s.sess+":", "@ide_last_pane_id", s.activePane,
			";",
			"set-option", "-q", "-t", "="+s.sess+":", "@ide_last_non_ai", s.activeRole,
		)
	}
}

func (s *toggleState) needsAIAckOrCleanup() bool {
	if (s.snapAIAttn != "" && s.snapAIAttn != "0") || s.snapAIState == "done" {
		return true
	}
	if s.snapAIState == "" && s.snapAIMsg == "" {
		return false
	}
	if s.layoutMutated || s.aiPane == "" {
		return true
	}
	aiV, ok := s.panes[s.aiPane]
	if !ok {
		return true
	}
	return !proc.PaneHasChildProcs(aiV.pid, aiV.cmd)
}

func (s *toggleState) focusAIWithAck() {
	if s.needsAIAckOrCleanup() {
		fleet.AckAISession(s.tc, []string{s.sess}, false, false, true)
	}
	s.focusWinPane(s.aiPane)
}

// ToggleOpts configures ToggleMainPane behavior without package-level callbacks.
type ToggleOpts struct {
	SkipChecktime   bool
	ClearQuitErr    bool
	OnUndockPreview func(tc *tmux.Client, swSess, targetSess string)
}

func handleSwitcherPaneToggle(
	tc *tmux.Client, swSess, mode string, onUndock func(tc *tmux.Client, swSess, targetSess string), stderr io.Writer,
) int {
	raw := tc.Out("display-message", "-p", "-t", "="+swSess+":", strings.Join([]string{
		"#{@ide_switcher}", "#{@ide_sw_fzf_pane}", "#{@ide_sw_slot_pane}",
		"#{@ide_sw_docked_pane}", "#{@ide_sw_docked_sess}", "#{@ide_sw_selected_sess}",
		"#{@ide_sw_client}", "#{@ide_sw_result_file}", "#{pane_id}",
		"#{window_id}", "#{window_zoomed_flag}", "#{@ide_sw_mode}",
	}, constants.TmuxSep))
	if !strings.Contains(raw, constants.TmuxSep) {
		return 0
	}
	p := shellutil.SplitPad(raw, constants.TmuxSep, 12)
	for i := range p {
		p[i] = strings.TrimSpace(p[i])
	}
	isSw, fzfPane, slotPane, dockedPane, dockedSess, selSess, swClient, resFile, actPane, swWin, swZoom, swMode :=
		p[0], p[1], p[2], p[3], p[4], p[5], p[6], p[7], p[8], p[9], p[10], p[11]
	if isSw != "1" || swMode == "new" {
		return 0
	}
	activeTarget := shellutil.FirstNonEmpty(dockedSess, selSess)

	if mode == "toggle" || mode == "ai" || mode == "focus-ai" {
		wantRight := mode == "focus-ai" || actPane == fzfPane
		if wantRight {
			if (dockedPane == "" || !tc.PaneExists(dockedPane)) && activeTarget != "" {
				if dock.SessionIntoSwitcher(tc, swSess, activeTarget, nil) {
					dockedPane = strings.TrimSpace(
						tc.Out("show-options", "-qv", "-t", "="+swSess+":", "@ide_sw_docked_pane"),
					)
					dockedSess = activeTarget
				}
			}
			targetP := slotPane
			if tc.PaneExists(dockedPane) {
				targetP = dockedPane
			}
			if targetP != "" && swWin != "" && tc.PaneExists(targetP) {
				FocusPanePreservingZoom(tc, swWin, targetP, actPane, shellutil.FirstNonEmpty(swZoom, "0"), true, nil)
				if dockedPane != "" && targetP == dockedPane && dockedSess != "" {
					tc.Runner.Run("set-option", "-q", "-t", "="+swSess+":", "@ide_sw_visited_ai", "1")
					fleet.AckAISession(tc, []string{dockedSess}, true, true, true)
				}
			}
		} else if fzfPane != "" && swWin != "" && tc.PaneExists(fzfPane) {
			if swZoom == "1" {
				tc.Runner.Run("resize-pane", "-Z", "-t", swWin)
			}
			FocusPanePreservingZoom(tc, swWin, fzfPane, actPane, "0", true, nil)
			if dockedPane != "" {
				dock.UndockSwitcherSession(tc, swSess)
				if activeTarget != "" && onUndock != nil {
					onUndock(tc, swSess, activeTarget)
				}
			}
		}
		return 0
	}

	if mode == "editor" || mode == "focus-editor" || mode == "term" || mode == "focus-term" {
		if activeTarget != "" && tc.SessionExists(activeTarget) {
			pressedKey := "ctrl-t"
			focusMode := "focus-term"
			if strings.Contains(mode, "editor") {
				pressedKey = "ctrl-e"
				focusMode = "focus-editor"
			}
			dock.CloseSwitcherSession(tc, swSess, dock.CloseSwitcherOpts{
				Action: "switch", Target: activeTarget, Pressed: pressedKey, ResFileHint: resFile,
			})
			if resFile == "" && swClient != "" {
				ToggleMainPane(
					tc, focusMode, activeTarget,
					ToggleOpts{ClearQuitErr: true, OnUndockPreview: onUndock}, stderr,
				)
				tc.Runner.Run("switch-client", "-c", swClient, "-t", "="+activeTarget)
			}
		}
	}
	return 0
}

// ToggleMainPane focuses, bounces back, unparks, or parks ai, editor, or term panes.
func ToggleMainPane(tc *tmux.Client, mode, targetArg string, opts ToggleOpts, stderr io.Writer) int {
	if constants.IsSwitcherSessionName(targetArg) {
		return handleSwitcherPaneToggle(tc, targetArg, mode, opts.OnUndockPreview, stderr)
	}
	skipChecktime := opts.SkipChecktime
	clearQuitErr := opts.ClearQuitErr
	sess := tc.ResolveTargetSession(targetArg)
	if sess == "" {
		_, _ = fmt.Fprintf(stderr, "Error: %s\n", tmux.MissingSessionMsg(sess))
		return 1
	}

	s := &toggleState{tc: tc, sess: sess, mode: mode, skipChecktime: skipChecktime}
	snapOut, rc := s.querySnapshot()
	if rc != 0 || snapOut == "" {
		_, _ = fmt.Fprintf(stderr, "Error: %s\n", tmux.MissingSessionMsg(sess))
		return 1
	}
	s.parseSnapshot(snapOut)

	if cleanDocked := strings.TrimSpace(s.snapDockedIn); constants.IsSwitcherSessionName(cleanDocked) {
		if dock.PaneInSwitcherSession(tc, cleanDocked) {
			return handleSwitcherPaneToggle(tc, cleanDocked, mode, opts.OnUndockPreview, stderr)
		}
		dock.UndockSessionIfDocked(tc, sess, cleanDocked)
		if out2, rc2 := s.querySnapshot(); rc2 == 0 && out2 != "" {
			s.parseSnapshot(out2)
		}
	}

	s.snapAIState = strings.ToLower(strings.TrimSpace(s.snapAIState))
	s.snapAIAttn = strings.TrimSpace(s.snapAIAttn)
	s.snapAIMsg = strings.TrimSpace(s.snapAIMsg)
	if clearQuitErr && s.quitErrCur != "" {
		s.pendingCmds = append(s.pendingCmds, "set-option", "-q", "-u", "-t", "="+sess+":", "@ide_quit_err")
	}

	needTerm := shellutil.FirstNonEmpty(s.layoutMode, "3pane") != "2pane" ||
		mode == "term" || mode == "focus-term" || mode == "toggle-term"
	s.editorPane = s.resolveCachedRole(s.editorPane, "editor", "@ide_editor_pane", "NVIM_IDE_PANE", true)
	s.aiPane = s.resolveCachedRole(s.aiPane, "ai", "@ide_ai_pane", "IDE_AI_PANE", true)
	s.termPane = s.resolveCachedRole(s.termPane, "term", "@ide_term_pane", "IDE_TERM_PANE", needTerm)

	mainValid := false
	if s.mainWin != "" {
		for _, p := range s.panes {
			if p.wid == s.mainWin && !strings.HasPrefix(p.wname, "_ide_park_") {
				mainValid = true
				break
			}
		}
	}
	if !mainValid {
		s.mainWin = tc.ResolveMainWin(sess, s.editorPane, s.aiPane, s.termPane)
	}
	if s.sock == "" {
		s.sock = tc.GetIdeVar(sess, "@ide_socket", "NVIM_IDE_SOCKET")
	}
	if s.sock == "" {
		s.sock = envpath.DefaultSessionSocketPath(sess)
	}
	if s.aiCLI == "" {
		s.aiCLI = shellutil.FirstNonEmpty(os.Getenv("IDE_AI_CLI"), "agy")
	}

	s.healMissingPanes(needTerm)

	s.mainWinZoomed = "0"
	if !s.layoutMutated && s.mainWin != "" {
		for pid, p := range s.panes {
			if p.wid == s.mainWin {
				if p.zoomed == "1" {
					s.mainWinZoomed = "1"
				}
				if p.active == "1" && s.activePane == "" {
					s.activePane, s.activeRole, s.lastPane = pid, p.role, p.lastPane
				}
			}
		}
	}
	if s.activePane == "" {
		winState := tc.Out("display-message", "-p", "-t", s.mainWin,
			strings.Join([]string{
				"#{pane_id}", "#{@ide_role}", "#{@ide_last_pane}", "#{window_zoomed_flag}",
			}, constants.TmuxSep))
		wp := shellutil.SplitPad(winState, constants.TmuxSep, 4)
		s.activePane, s.activeRole, s.lastPane = wp[0], wp[1], wp[2]
		s.mainWinZoomed = shellutil.FirstNonEmpty(wp[3], "0")
	}
	s.startedInAI = s.activePane == s.aiPane || s.activeRole == "ai"

	enteredAI := false
	switch mode {
	case "toggle", "ai":
		if s.startedInAI {
			if s.lastPaneID != "" && s.lastPaneID != s.aiPane && s.inWin(s.lastPaneID) {
				if s.lastPaneID == s.editorPane && !s.ensureEdNvim() && !skipChecktime {
					nvimrpc.RecoverAndChecktime(s.sock, s.curDir, "")
				}
				s.focusWinPane(s.lastPaneID)
			} else if s.lastNonAI == "term" && s.inWin(s.termPane) {
				s.focusWinPane(s.termPane)
			} else {
				if s.isParked(s.editorPane) && !s.inWin(s.termPane) {
					s.unpark("editor", s.sock)
				}
				if s.inWin(s.editorPane) {
					if !s.ensureEdNvim() && !skipChecktime {
						nvimrpc.RecoverAndChecktime(s.sock, s.curDir, "")
					}
					s.focusWinPane(s.editorPane)
				} else if s.inWin(s.termPane) {
					s.focusWinPane(s.termPane)
				} else {
					s.unpark("editor", s.sock)
					s.ensureEdNvim()
					s.focusWinPane(s.editorPane)
				}
			}
		} else {
			s.recordNonAIOrigin()
			s.unpark("ai", s.sock)
			s.focusAIWithAck()
			enteredAI = true
		}
	case "focus-ai":
		s.recordNonAIOrigin()
		s.unpark("ai", s.sock)
		s.focusAIWithAck()
		enteredAI = true
	case "editor":
		if s.activePane == s.editorPane || s.activeRole == "editor" {
			if s.edJustHealed || s.ensureEdNvim() {
				s.focusWinPane(s.editorPane)
			} else if s.lastPane != "" && s.lastPane != s.editorPane && s.inWin(s.lastPane) {
				if s.lastPane == s.aiPane {
					s.recordNonAIOrigin()
					s.focusAIWithAck()
					enteredAI = true
				} else {
					s.focusWinPane(s.lastPane)
				}
			} else if s.inWin(s.aiPane) {
				s.recordNonAIOrigin()
				s.focusAIWithAck()
				enteredAI = true
			} else if s.inWin(s.termPane) {
				s.focusWinPane(s.termPane)
			} else {
				s.recordNonAIOrigin()
				s.unpark("ai", s.sock)
				s.focusAIWithAck()
				enteredAI = true
			}
		} else {
			s.unpark("editor", s.sock)
			if !s.ensureEdNvim() && !skipChecktime {
				nvimrpc.RecoverAndChecktime(s.sock, s.curDir, "")
			}
			s.focusWinPane(s.editorPane)
		}
	case "focus-editor":
		sockArg := s.sock
		if skipChecktime {
			sockArg = ""
		}
		s.unpark("editor", sockArg)
		if !s.ensureEdNvim() && !skipChecktime {
			nvimrpc.RecoverAndChecktime(s.sock, s.curDir, "")
		}
		s.focusWinPane(s.editorPane)
	case "term":
		if s.activePane == s.termPane || s.activeRole == "term" {
			if s.lastPane != "" && s.lastPane != s.termPane && s.inWin(s.lastPane) {
				if s.lastPane == s.editorPane {
					if !s.ensureEdNvim() && !skipChecktime {
						nvimrpc.RecoverAndChecktime(s.sock, s.curDir, "")
					}
					s.focusWinPane(s.lastPane)
				} else if s.lastPane == s.aiPane {
					s.recordNonAIOrigin()
					s.focusAIWithAck()
					enteredAI = true
				} else {
					s.focusWinPane(s.lastPane)
				}
			} else if s.inWin(s.editorPane) {
				if !s.ensureEdNvim() && !skipChecktime {
					nvimrpc.RecoverAndChecktime(s.sock, s.curDir, "")
				}
				s.focusWinPane(s.editorPane)
			} else if s.inWin(s.aiPane) {
				s.recordNonAIOrigin()
				s.focusAIWithAck()
				enteredAI = true
			} else {
				s.unpark("editor", s.sock)
				s.ensureEdNvim()
				s.focusWinPane(s.editorPane)
			}
		} else {
			s.unpark("term", s.sock)
			s.focusWinPane(s.termPane)
		}
	case "focus-term":
		s.unpark("term", s.sock)
		s.focusWinPane(s.termPane)
	case "toggle-editor":
		if s.edJustHealed || s.isParked(s.editorPane) {
			s.unpark("editor", s.sock)
			s.ensureEdNvim()
			s.focusWinPane(s.editorPane)
		} else {
			s.flushPending()
			ParkRolePane(tc, sess, "editor", s.mainWin, s.aiPane, s.editorPane, s.termPane, s.sock)
		}
	case "toggle-ai":
		if s.aiJustHealed || s.isParked(s.aiPane) {
			s.recordNonAIOrigin()
			s.unpark("ai", s.sock)
			s.focusAIWithAck()
			enteredAI = true
		} else {
			s.flushPending()
			ParkRolePane(tc, sess, "ai", s.mainWin, s.aiPane, s.editorPane, s.termPane, s.sock)
		}
	case "toggle-term":
		if s.termJustHealed || s.isParked(s.termPane) {
			s.unpark("term", s.sock)
			s.focusWinPane(s.termPane)
		} else {
			s.flushPending()
			ParkRolePane(tc, sess, "term", s.mainWin, s.aiPane, s.editorPane, s.termPane, s.sock)
		}
	}

	s.flushPending()
	if s.startedInAI && !enteredAI && s.needsAIAckOrCleanup() {
		fleet.AckAISession(tc, []string{sess}, true, false, false)
	}
	return 0
}
