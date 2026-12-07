package dock

import (
	"os"
	"strconv"
	"strings"
	"syscall"

	"github.com/lock14/home-settings/internal/constants"
	"github.com/lock14/home-settings/internal/tmux"
)

// FindSwitcherForClient returns an active ai-sw-* session currently bound to clientName.
func FindSwitcherForClient(tc *tmux.Client, clientName string) string {
	if clientName == "" {
		return ""
	}
	out := tc.Out("list-sessions", "-F", strings.Join([]string{
		"#{session_name}", "#{@ide_switcher}", "#{@ide_sw_client}", "#{@ide_sw_done}",
	}, constants.TmuxSep))
	for _, ln := range strings.Split(out, "\n") {
		if !strings.Contains(ln, constants.TmuxSep) {
			continue
		}
		p := splitPad(ln, constants.TmuxSep, 4)
		if constants.IsSwitcherSessionName(strings.TrimSpace(p[0])) &&
			strings.TrimSpace(p[1]) == "1" &&
			strings.TrimSpace(p[2]) == clientName &&
			strings.TrimSpace(p[3]) != "1" {
			return strings.TrimSpace(p[0])
		}
	}
	return ""
}

// SessionIntoSwitcher embeds targetSess's live AI pane into the right pane of swSess.
func SessionIntoSwitcher(tc *tmux.Client, swSess, targetSess string, cancelCheck func() bool) bool {
	if !constants.IsSwitcherSessionName(swSess) {
		return false
	}
	ok := false
	WithSwitcherLock(swSess, "", func(deferred *[]os.Signal) {
		if len(*deferred) > 0 || (cancelCheck != nil && cancelCheck()) {
			return
		}
		snapOut, rc := tc.Runner.Run(
			"display-message", "-p", "-t", "="+swSess+":",
			strings.Join([]string{
				"SW", "#{@ide_switcher}", "#{@ide_sw_fzf_pane}", "#{@ide_sw_slot_pane}",
				"#{@ide_sw_docked_pane}", "#{@ide_sw_docked_sess}", "#{@ide_sw_was_zoomed}",
				"#{@ide_sw_zoomed_pane}", "#{@ide_sw_mode}", "#{window_id}",
				"#{window_zoomed_flag}", "#{@ide_sw_copy_pos}", "#{@ide_sw_ed_view}",
			}, constants.TmuxSep),
			";",
			"list-sessions", "-F",
			strings.Join([]string{
				"SESS", "#{session_name}", "#{@ide_session}", "#{@ide_socket}",
				"#{@ide_main_win}", "#{@ide_ai_pane}", "#{@ide_ai_cli}", "#{@ide_docked_in}",
			}, constants.TmuxSep),
			";",
			"list-panes", "-a", "-F",
			strings.Join([]string{
				"PANE", "#{pane_id}", "#{session_name}", "#{window_id}", "#{pane_active}",
				"#{window_zoomed_flag}", "#{@ide_role}", "#{@ide_sw_docked_by}",
				"#{@ide_sw_placeholder}", "#{pane_in_mode}", "#{scroll_position}",
			}, constants.TmuxSep),
		)
		if rc != 0 || snapOut == "" {
			return
		}

		type sMeta struct{ ideSess, ideSock, ideWin, aiPane, aiCLI, dockedIn string }
		type pCopy struct{ inMode, pos string }
		swPfx := "SW" + constants.TmuxSep
		sessPfx := "SESS" + constants.TmuxSep
		panePfx := "PANE" + constants.TmuxSep
		var swParts []string
		sessMeta := make(map[string]sMeta)
		panesByID := make(map[string]PaneInfo)
		paneCopyByID := make(map[string]pCopy)
		sessPanes := make(map[string][]SessPaneBrief)
		winActivePane := make(map[string]string)

		parsePaneRow := func(pc []string) {
			pid := strings.TrimSpace(pc[0])
			if pid == "" {
				return
			}
			psess, pwin, pact, pzoom, prole, pdocked, pph :=
				strings.TrimSpace(pc[1]), strings.TrimSpace(pc[2]), strings.TrimSpace(pc[3]),
				strings.TrimSpace(pc[4]), strings.TrimSpace(pc[5]), strings.TrimSpace(pc[6]), strings.TrimSpace(pc[7])
			panesByID[pid] = PaneInfo{psess, pwin, pact, pzoom, prole, pdocked, pph}
			paneCopyByID[pid] = pCopy{strings.TrimSpace(pc[8]), strings.TrimSpace(pc[9])}
			sessPanes[psess] = append(sessPanes[psess], SessPaneBrief{pid, prole, pph})
			if pact == "1" && pwin != "" {
				winActivePane[pwin] = pid
			}
		}

		for _, ln := range strings.Split(snapOut, "\n") {
			ln = strings.TrimRight(ln, "\r")
			switch {
			case strings.HasPrefix(ln, swPfx):
				swParts = splitPad(ln[len(swPfx):], constants.TmuxSep, 12)
				for i := range swParts {
					swParts[i] = strings.TrimSpace(swParts[i])
				}
			case strings.HasPrefix(ln, sessPfx):
				sc := splitPad(ln[len(sessPfx):], constants.TmuxSep, 7)
				if sn := strings.TrimSpace(sc[0]); sn != "" {
					sessMeta[sn] = sMeta{
						strings.TrimSpace(sc[1]), strings.TrimSpace(sc[2]), strings.TrimSpace(sc[3]),
						strings.TrimSpace(sc[4]), strings.TrimSpace(sc[5]), strings.TrimSpace(sc[6]),
					}
				}
			case strings.HasPrefix(ln, panePfx):
				parsePaneRow(splitPad(ln[len(panePfx):], constants.TmuxSep, 10))
			}
		}

		if len(swParts) < 12 {
			return
		}
		isSw, fzfPane, slotPane, curDockedPane, curDockedSess, prevWasZoomed :=
			swParts[0], swParts[1], swParts[2], swParts[3], swParts[4], swParts[5]
		prevZoomedPane, swMode, swWin, swZoom, prevCopyPos, prevEdView :=
			swParts[6], swParts[7], swParts[8], swParts[9], swParts[10], swParts[11]
		if isSw != "1" || swMode == "new" {
			return
		}

		cleanTarget := strings.TrimSpace(targetSess)
		if cleanTarget != "" && cleanTarget == curDockedSess && curDockedPane != "" {
			if curLoc0, exists := panesByID[curDockedPane]; exists && curLoc0.Sess == swSess {
				ok = true
				return
			}
		}

		var inlineUndockCmds []string
		var restorePrevCopyPane, restorePrevCopyPos, restorePrevEdSess, restorePrevEdSock, restorePrevEdView string
		if curDockedPane != "" {
			curLoc, hasCur := panesByID[curDockedPane]
			slotLoc, hasSlot := panesByID[slotPane]
			if hasCur && hasSlot && curLoc.Sess == swSess && slotLoc.Sess != swSess {
				cp := paneCopyByID[curDockedPane]
				if cp.inMode == "1" {
					if n, err := strconv.Atoi(cp.pos); err == nil && n > 0 {
						restorePrevCopyPos = cp.pos
					} else {
						restorePrevCopyPos = prevCopyPos
					}
					if restorePrevCopyPos != "" {
						restorePrevCopyPane = curDockedPane
					}
				}
				if swZoom == "1" && swWin != "" {
					inlineUndockCmds = append(inlineUndockCmds, "resize-pane", "-Z", "-t", swWin, ";")
					swZoom = "0"
				}
				inlineUndockCmds = append(inlineUndockCmds,
					"swap-pane", "-d", "-s", curDockedPane, "-t", slotPane, ";",
					"set-option", "-p", "-q", "-u", "-t", curDockedPane, "@ide_sw_docked_by", ";",
				)
				if _, exists := sessMeta[curDockedSess]; curDockedSess != "" && exists {
					inlineUndockCmds = append(
						inlineUndockCmds,
						"set-option", "-q", "-u", "-t", "="+curDockedSess+":", "@ide_docked_in", ";",
					)
				}
				if prevWasZoomed == "1" {
					if zpInfo, exists := panesByID[prevZoomedPane]; exists &&
						(prevZoomedPane == curDockedPane || zpInfo.WinID == slotLoc.WinID) {
						inlineUndockCmds = append(inlineUndockCmds, "resize-pane", "-Z", "-t", prevZoomedPane, ";")
						if prevZoomedPane != curDockedPane && curDockedSess != "" && prevEdView != "" {
							restorePrevEdSess = curDockedSess
							restorePrevEdSock = sessMeta[curDockedSess].ideSock
							restorePrevEdView = prevEdView
						}
					}
				}
			} else {
				undockSwitcherLocked(tc, swSess)
				slotPane = strings.TrimSpace(tc.Out("show-options", "-qv", "-t", "="+swSess+":", "@ide_sw_slot_pane"))
				swZoom = strings.TrimSpace(
					tc.Out("display-message", "-p", "-t", "="+swSess+":", "#{window_zoomed_flag}"),
				)
				panesByID = make(map[string]PaneInfo)
				paneCopyByID = make(map[string]pCopy)
				sessPanes = make(map[string][]SessPaneBrief)
				winActivePane = make(map[string]string)
				out2 := tc.Out("list-panes", "-a", "-F", strings.Join([]string{
					"#{pane_id}", "#{session_name}", "#{window_id}", "#{pane_active}",
					"#{window_zoomed_flag}", "#{@ide_role}", "#{@ide_sw_docked_by}",
					"#{@ide_sw_placeholder}", "#{pane_in_mode}", "#{scroll_position}",
				}, constants.TmuxSep))
				for _, ln2 := range strings.Split(out2, "\n") {
					if ln2 != "" {
						parsePaneRow(splitPad(ln2, constants.TmuxSep, 10))
					}
				}
			}
		}

		finishPrevRestores := func() {
			if restorePrevCopyPane != "" && restorePrevCopyPos != "" {
				restoreCopyScrollPos(tc, restorePrevCopyPane, restorePrevCopyPos)
			}
			if restorePrevEdSess != "" && restorePrevEdView != "" {
				restoreZoomedEditorView(tc, restorePrevEdSess, restorePrevEdView, restorePrevEdSock)
			}
		}

		abortAfterUndock := func(fallbackLabel string) {
			if len(inlineUndockCmds) > 0 {
				cmdsAb := append(append([]string{}, inlineUndockCmds...), BuildClearSwitcherDockOpts(swSess, true)...)
				if fallbackLabel != "" {
					cmdsAb[len(cmdsAb)-1] = fallbackLabel
				}
				tc.Runner.Run(cmdsAb...)
				finishPrevRestores()
			} else {
				tc.Runner.Run("set-option", "-q", "-t", "="+swSess+":", "@ide_sw_label", fallbackLabel)
			}
		}

		tMeta, hasMeta := sessMeta[cleanTarget]
		if cleanTarget == "" || !hasMeta ||
			!tmux.IsIdeSessionMeta(cleanTarget, tMeta.ideSess, tMeta.ideSock, tMeta.ideWin) {
			abortAfterUndock("")
			return
		}

		busyLabel := cleanTarget + " · (in other switcher)"
		if tMeta.aiPane != "" {
			if pi, exists := panesByID[tMeta.aiPane]; exists && constants.IsSwitcherSessionName(pi.Sess) {
				if pi.Sess != swSess {
					abortAfterUndock(busyLabel)
				} else {
					abortAfterUndock("")
				}
				return
			}
		}

		targetPane, healedAI := SelectDockableAIPane(cleanTarget, tMeta.aiPane, panesByID, sessPanes)
		tInfo, hasTInfo := panesByID[targetPane]
		if targetPane == "" || !hasTInfo {
			abortAfterUndock("")
			return
		}
		if tInfo.Sess != cleanTarget {
			if constants.IsSwitcherSessionName(tInfo.Sess) {
				abortAfterUndock(busyLabel)
			} else {
				abortAfterUndock("")
			}
			return
		}
		if tInfo.DockedBy != "" && tInfo.DockedBy != swSess {
			if _, exists := sessMeta[tInfo.DockedBy]; exists {
				abortAfterUndock(busyLabel)
				return
			}
		}

		wasZoomed := tInfo.WinZoomed == "1"
		zoomedPane := ""
		if wasZoomed {
			zoomedPane = winActivePane[tInfo.WinID]
			if zoomedPane == "" {
				zoomedPane = targetPane
			}
		}
		tCopy := paneCopyByID[targetPane]
		newCopyPos := ""
		if tCopy.inMode == "1" {
			if n, err := strconv.Atoi(tCopy.pos); err == nil && n > 0 {
				newCopyPos = tCopy.pos
			}
		}
		newEdView := ""
		if wasZoomed && zoomedPane != "" && zoomedPane != targetPane {
			newEdView = saveZoomedEditorView(tMeta.ideSock)
		}

		if _, hasSlot := panesByID[slotPane]; slotPane == "" || !hasSlot {
			if len(inlineUndockCmds) > 0 {
				abortAfterUndock("")
				inlineUndockCmds = nil
			}
			if _, hasFzf := panesByID[fzfPane]; fzfPane == "" || !hasFzf {
				return
			}
			if swZoom == "1" && swWin != "" {
				tc.Runner.Run("resize-pane", "-Z", "-t", swWin)
				swZoom = "0"
			}
			slotPane = spawnReplacementSlotPane(tc, swSess, fzfPane)
			if slotPane == "" {
				return
			}
		}

		aiCLI := tMeta.aiCLI
		if aiCLI == "" {
			aiCLI = tc.GetIdeVar(cleanTarget, "@ide_ai_cli", "IDE_AI_CLI")
		}
		if aiCLI == "" {
			aiCLI = "AI"
		}
		label := cleanTarget + " · " + aiCLI
		cmds := append([]string{}, inlineUndockCmds...)
		if swZoom == "1" && swWin != "" {
			cmds = append(cmds, "resize-pane", "-Z", "-t", swWin, ";")
		}
		cmds = append(cmds, BuildDockSwapCmds(SwapSpec{
			SwSess: swSess, SlotPane: slotPane, TargetSess: cleanTarget, TargetPane: targetPane,
			Label: label, WasZoomed: wasZoomed, ZoomedPane: zoomedPane, HealedAI: healedAI,
			CopyPos: newCopyPos, EdView: newEdView,
		})...)
		if _, rc := tc.Runner.Run(cmds...); rc == 0 {
			finishPrevRestores()
			if newCopyPos != "" {
				restoreCopyScrollPos(tc, targetPane, newCopyPos)
			}
			ok = true
		}
	})
	return ok
}

// SwitcherOwnerAlive returns true if the outer `ide switch` owner PID for swSess is alive.
func SwitcherOwnerAlive(tc *tmux.Client, swSess string) bool {
	if !constants.IsSwitcherSessionName(swSess) {
		return false
	}
	rawPID := strings.TrimSpace(tc.Out("show-options", "-qv", "-t", "="+swSess+":", "@ide_sw_owner_pid"))
	pid, err := strconv.Atoi(rawPID)
	if err != nil || pid <= 0 {
		return false
	}
	err = syscall.Kill(pid, 0)
	return err == nil || err == syscall.EPERM
}

// CloseSwitcherOpts parameterizes CloseSwitcherSession.
type CloseSwitcherOpts struct {
	Action      string
	Target      string
	Pressed     string
	ResFileHint string
	Agent       string
	Layout      string
}

// CloseSwitcherSession undocks swSess, persists optional result, and detaches popup clients.
func CloseSwitcherSession(tc *tmux.Client, swSess string, opts CloseSwitcherOpts) {
	if !constants.IsSwitcherSessionName(swSess) {
		return
	}
	resFile := opts.ResFileHint
	if resFile == "" {
		resFile = strings.TrimSpace(tc.Out("show-options", "-qv", "-t", "="+swSess+":", "@ide_sw_result_file"))
	}
	if opts.Action != "" && resFile != "" {
		_ = constants.WriteSwitcherResult(resFile, constants.SwitcherResult{
			Action: opts.Action, Target: opts.Target, Pressed: opts.Pressed, Agent: opts.Agent, Layout: opts.Layout,
		})
	}
	if tc.SessionExists(swSess) {
		tc.Runner.Run(
			"set-option", "-q", "-t", "="+swSess+":", "@ide_sw_done", "1",
			";",
			"set-hook", "-uw", "-t", "="+swSess+":", "pane-focus-in",
			";",
			"set-hook", "-uw", "-t", "="+swSess+":", "window-layout-changed",
		)
	}
	UndockSwitcherSession(tc, swSess)
	if tc.SessionExists(swSess) {
		for _, cl := range strings.Split(tc.Out("list-clients", "-t", "="+swSess, "-F", "#{client_name}"), "\n") {
			if cls := strings.TrimSpace(cl); cls != "" {
				tc.Runner.Run("detach-client", "-t", cls)
			}
		}
		if !SwitcherOwnerAlive(tc, swSess) {
			CleanupSwitcherSession(tc, swSess)
		}
	}
}

// CleanupSwitcherSession idempotently undocks any embedded IDE pane and destroys swSess.
func CleanupSwitcherSession(tc *tmux.Client, swSess string) {
	if !constants.IsSwitcherSessionName(swSess) {
		return
	}
	WithSwitcherLock(swSess, "", func(_ *[]os.Signal) {
		snapOut, rc := tc.Runner.Run(
			"display-message", "-p", "-t", "="+swSess+":",
			strings.Join([]string{
				"SW", "#{@ide_switcher}", "#{@ide_sw_slot_pane}", "#{@ide_sw_docked_pane}",
				"#{@ide_sw_docked_sess}", "#{@ide_sw_was_zoomed}", "#{@ide_sw_zoomed_pane}",
				"#{window_id}", "#{window_zoomed_flag}", "#{@ide_sw_copy_pos}", "#{@ide_sw_ed_view}",
			}, constants.TmuxSep),
			";",
			"list-panes", "-a", "-F",
			strings.Join([]string{
				"PANE", "#{pane_id}", "#{session_name}", "#{window_id}",
				"#{window_zoomed_flag}", "#{@ide_owner_sess}", "#{pane_in_mode}", "#{scroll_position}",
			}, constants.TmuxSep),
		)
		if rc != 0 || snapOut == "" {
			return
		}
		swPfx := "SW" + constants.TmuxSep
		panePfx := "PANE" + constants.TmuxSep
		type pInfo struct{ sess, win, zoom, owner string }
		type pCopy struct{ inMode, pos string }
		var swParts []string
		paneMap := make(map[string]pInfo)
		paneCopy := make(map[string]pCopy)
		allSess := make(map[string]bool)
		type owned struct{ pid, owner string }
		var swOwned []owned

		for _, ln := range strings.Split(snapOut, "\n") {
			ln = strings.TrimRight(ln, "\r")
			if strings.HasPrefix(ln, swPfx) {
				swParts = splitPad(ln[len(swPfx):], constants.TmuxSep, 10)
				for i := range swParts {
					swParts[i] = strings.TrimSpace(swParts[i])
				}
			} else if strings.HasPrefix(ln, panePfx) {
				pc := splitPad(ln[len(panePfx):], constants.TmuxSep, 7)
				pid := strings.TrimSpace(pc[0])
				if pid == "" {
					continue
				}
				psess, pwin := strings.TrimSpace(pc[1]), strings.TrimSpace(pc[2])
				pzoom, powner := strings.TrimSpace(pc[3]), strings.TrimSpace(pc[4])
				paneMap[pid] = pInfo{psess, pwin, pzoom, powner}
				paneCopy[pid] = pCopy{strings.TrimSpace(pc[5]), strings.TrimSpace(pc[6])}
				allSess[psess] = true
				if psess == swSess && powner != "" {
					swOwned = append(swOwned, owned{pid, powner})
				}
			}
		}

		unhookCmds := []string{
			"set-hook", "-u", "-t", "=" + swSess + ":", "client-attached", ";",
			"set-hook", "-u", "-t", "=" + swSess + ":", "client-detached", ";",
			"set-hook", "-uw", "-t", "=" + swSess + ":", "pane-focus-in", ";",
			"set-hook", "-uw", "-t", "=" + swSess + ":", "window-layout-changed",
		}
		fastHandled := false
		if len(swParts) >= 10 && swParts[0] == "1" {
			slotPane, dockedPane, dockedSess, wasZoomed, zoomedPane :=
				swParts[1], swParts[2], swParts[3], swParts[4], swParts[5]
			swWin, swZoom, savedCopyPos, savedEdView :=
				swParts[6], swParts[7], swParts[8], swParts[9]
			if dockedPane == "" && len(swOwned) == 0 {
				cmds := append(append([]string{}, unhookCmds...), ";")
				if swZoom == "1" && swWin != "" {
					cmds = append(cmds, "resize-pane", "-Z", "-t", swWin, ";")
				}
				cmds = append(cmds, "kill-session", "-t", "="+swSess)
				if _, r := tc.Runner.Run(cmds...); r == 0 {
					fastHandled = true
				}
			} else if dockedPane != "" && slotPane != "" {
				dLoc, hasD := paneMap[dockedPane]
				sLoc, hasS := paneMap[slotPane]
				extraOwned := false
				for _, o := range swOwned {
					if o.pid != dockedPane {
						extraOwned = true
						break
					}
				}
				if hasD && hasS && dLoc.sess == swSess && sLoc.sess != swSess && !extraOwned {
					cp := paneCopy[dockedPane]
					effCopy := ""
					if cp.inMode == "1" {
						if n, err := strconv.Atoi(cp.pos); err == nil && n > 0 {
							effCopy = cp.pos
						} else {
							effCopy = savedCopyPos
						}
					}
					cmds := append(append([]string{}, unhookCmds...), ";")
					if swZoom == "1" && swWin != "" {
						cmds = append(cmds, "resize-pane", "-Z", "-t", swWin, ";")
					}
					cmds = append(cmds,
						"swap-pane", "-d", "-s", dockedPane, "-t", slotPane, ";",
						"set-option", "-p", "-q", "-u", "-t", dockedPane, "@ide_sw_docked_by", ";",
					)
					if dockedSess != "" && allSess[dockedSess] {
						cmds = append(cmds, "set-option", "-q", "-u", "-t", "="+dockedSess+":", "@ide_docked_in", ";")
					}
					restoreEd := false
					if wasZoomed == "1" {
						if zp, ok := paneMap[zoomedPane]; ok && (zoomedPane == dockedPane || zp.win == sLoc.win) {
							cmds = append(cmds, "resize-pane", "-Z", "-t", zoomedPane, ";")
							restoreEd = zoomedPane != dockedPane && dockedSess != "" && savedEdView != ""
						}
					}
					cmds = append(cmds, "kill-session", "-t", "="+swSess)
					if _, r := tc.Runner.Run(cmds...); r == 0 {
						fastHandled = true
						if effCopy != "" {
							restoreCopyScrollPos(tc, dockedPane, effCopy)
						}
						if restoreEd {
							restoreZoomedEditorView(tc, dockedSess, savedEdView, "")
						}
					}
				}
			}
		}

		if !fastHandled && tc.SessionExists(swSess) {
			tc.Runner.Run(unhookCmds...)
			undockSwitcherLocked(tc, swSess)
			pOut := tc.Out(
				"list-panes", "-s", "-t", "="+swSess+":", "-F",
				"#{pane_id}"+constants.TmuxSep+"#{@ide_owner_sess}",
			)
			for _, ln := range strings.Split(pOut, "\n") {
				if pid, ownerS, ok := strings.Cut(ln, constants.TmuxSep); ok {
					ownerS = strings.TrimSpace(ownerS)
					if pid != "" && ownerS != "" && tc.SessionExists(ownerS) {
						tc.Runner.Run(
							"set-option", "-p", "-q", "-u", "-t", pid, "@ide_sw_docked_by", ";",
							"set-option", "-q", "-u", "-t", "="+ownerS+":", "@ide_docked_in", ";",
							"join-pane", "-d", "-s", pid, "-t", "="+ownerS+":",
						)
					}
				}
			}
			zwOut := tc.Out("list-windows", "-t", "="+swSess, "-F", "#{?window_zoomed_flag,#{window_id},}")
			for _, zwin := range strings.Split(zwOut, "\n") {
				if zw := strings.TrimSpace(zwin); zw != "" {
					tc.Runner.Run("resize-pane", "-Z", "-t", zw)
				}
			}
			tc.Runner.Run("kill-session", "-t", "="+swSess)
		}
	})
}

// UndockSessionIfDocked undocks sess if its AI pane is currently docked inside a switcher session.
func UndockSessionIfDocked(tc *tmux.Client, sess, dockedInHint string) {
	if sess == "" {
		return
	}
	swSess := strings.TrimSpace(dockedInHint)
	if swSess == "" {
		swSess = strings.TrimSpace(tc.Out("show-options", "-qv", "-t", "="+sess+":", "@ide_docked_in"))
	}
	if swSess != "" && constants.IsSwitcherSessionName(swSess) {
		UndockSwitcherSession(tc, swSess)
		tc.Runner.Run("set-option", "-q", "-u", "-t", "="+sess+":", "@ide_docked_in")
	}
}

// SwitchOrAttachSession switches the active tmux client (or execs attach-session outside tmux) to targetSess.
func SwitchOrAttachSession(tc *tmux.Client, targetSess, originSess, sockPath string) int {
	if targetSess == "" || !tc.SessionExists(targetSess) {
		return 1
	}
	tc.Runner.Run("set-option", "-q", "-u", "-t", "="+targetSess+":", "@ide_quit_err")
	if os.Getenv("TMUX") != "" || os.Getenv("IDE_CLIENT") != "" {
		if ideClient := tc.ResolveActiveClient(originSess); ideClient != "" {
			clSess := strings.TrimSpace(tc.Out("display-message", "-p", "-c", ideClient, "#{session_name}"))
			if constants.IsSwitcherSessionName(clSess) {
				_, outerCl, swRF := tc.ResolveSwitcherContext(clSess)
				CloseSwitcherSession(tc, clSess, CloseSwitcherOpts{
					Action: "switch", Target: targetSess, ResFileHint: swRF,
				})
				if swRF == "" && outerCl != "" {
					if _, rc := tc.Runner.Run("switch-client", "-c", outerCl, "-t", "="+targetSess); rc == 0 {
						tc.NotifySessionEditorImages(targetSess)
					}
				}
				return 0
			}
			if _, rc := tc.Runner.Run("switch-client", "-c", ideClient, "-t", "="+targetSess); rc == 0 {
				tc.NotifySessionEditorImages(targetSess)
				return 0
			}
		}
		if os.Getenv("TMUX") != "" {
			curClSess := strings.TrimSpace(tc.Out("display-message", "-p", "#{session_name}"))
			if constants.IsSwitcherSessionName(curClSess) {
				_, outerCl2, swRF2 := tc.ResolveSwitcherContext(curClSess)
				CloseSwitcherSession(tc, curClSess, CloseSwitcherOpts{
					Action: "switch", Target: targetSess, ResFileHint: swRF2,
				})
				if swRF2 == "" && outerCl2 != "" {
					if _, rc := tc.Runner.Run("switch-client", "-c", outerCl2, "-t", "="+targetSess); rc == 0 {
						tc.NotifySessionEditorImages(targetSess)
					}
				}
				return 0
			}
			if _, rc := tc.Runner.Run("switch-client", "-t", "="+targetSess); rc == 0 {
				tc.NotifySessionEditorImages(targetSess)
			}
			return 0
		}
	}
	stIn, errIn := os.Stdin.Stat()
	stOut, errOut := os.Stdout.Stat()
	isTTY := errIn == nil && errOut == nil && stIn.Mode()&os.ModeCharDevice != 0 && stOut.Mode()&os.ModeCharDevice != 0
	if os.Getenv("IDE_NO_ATTACH") == "1" || !isTTY {
		return 0
	}
	tmuxBin := constants.WhichExecutable("tmux")
	if tmuxBin == "" {
		return 1
	}
	argv := []string{"tmux"}
	if sockPath != "" {
		argv = append(argv, "-S", sockPath)
	}
	argv = append(argv, "attach-session", "-t", "="+targetSess)
	_ = syscall.Exec(tmuxBin, argv, os.Environ())
	return 0
}

func splitPad(s, sep string, n int) []string {
	parts := strings.Split(s, sep)
	for len(parts) < n {
		parts = append(parts, "")
	}
	return parts[:n]
}
