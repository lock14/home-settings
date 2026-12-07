// Package layout manages single-window IDE pane geometry, _ide_park_<role>
// parking, directional swapping, focus toggles, refresh, and workspace lifecycle.
package layout

import (
	"fmt"
	"io"
	"regexp"
	"strconv"
	"strings"

	"github.com/lock14/home-settings/internal/constants"
	"github.com/lock14/home-settings/internal/dock"
	"github.com/lock14/home-settings/internal/keymap"
	"github.com/lock14/home-settings/internal/nvimrpc"
	"github.com/lock14/home-settings/internal/tmux"
)

// OnUndockPreview is an optional callback registered by the switcher/preview layer
// to repaint the placeholder preview after undocking from a switcher pane.
var OnUndockPreview func(tc *tmux.Client, swSess, targetSess string)

var tmuxStyleTagRe = regexp.MustCompile(`#\[[^\]]*\]`)

func sessionEnvFlags(session, aiCLI, nvimSocket, initRoot, editorPane, ideNotify string) []string {
	flags := []string{
		"-e", "IDE_SESSION=" + session,
		"-e", "IDE_AI_CLI=" + aiCLI,
		"-e", "NVIM_IDE_SOCKET=" + nvimSocket,
	}
	if editorPane != "" {
		flags = append(flags, "-e", "NVIM_IDE_PANE="+editorPane)
	}
	flags = append(flags,
		"-e", "IDE_INITIAL_ROOT="+initRoot,
		"-e", "FORCE_HYPERLINK=1",
	)
	if ideNotify != "" {
		flags = append(flags, "-e", "IDE_NOTIFY="+ideNotify)
	}
	return flags
}

// FocusPanePreservingZoom focuses targetPane in win, recording @ide_last_pane and keeping zoom active.
func FocusPanePreservingZoom(
	tc *tmux.Client,
	win, targetPane, curPaneHint, wasZoomedHint string,
	hasHints bool,
	preCmds []string,
) {
	curPane, wasZoomed := curPaneHint, wasZoomedHint
	if !hasHints {
		info := tc.Out("display-message", "-p", "-t", win, "#{pane_id}\t#{window_zoomed_flag}")
		if cp, wz, ok := strings.Cut(info, "\t"); ok {
			curPane, wasZoomed = cp, wz
		} else {
			curPane, wasZoomed = info, "0"
		}
	}
	var cmd []string
	if len(preCmds) > 0 {
		cmd = append(cmd, preCmds...)
		cmd = append(cmd, ";")
	}
	if curPane != "" && curPane != targetPane {
		cmd = append(cmd, "set-option", "-w", "-t", win, "@ide_last_pane", curPane, ";")
	}
	cmd = append(cmd, "select-window", "-t", win, ";", "select-pane", "-t", targetPane)
	tc.Runner.Run(cmd...)
	if wasZoomed == "1" && tc.Out("display-message", "-p", "-t", win, "#{window_zoomed_flag}") == "0" {
		tc.Runner.Run("resize-pane", "-Z", "-t", targetPane)
	}
}

// ClampDim clamps a restored width or height within [max(4, total/10), total - max(4, total/10)].
func ClampDim(valStr string, total, fallback int) int {
	minV := total / 10
	if minV < 4 {
		minV = 4
	}
	maxV := total - minV
	if maxV < minV {
		maxV = minV
	}
	val, err := strconv.Atoi(strings.TrimSpace(valStr))
	if err != nil || val <= 0 {
		val = fallback
	}
	if val < minV {
		return minV
	}
	if val > maxV {
		return maxV
	}
	return val
}

// PaneForRole maps role token (ai, editor, term) to its pane ID.
func PaneForRole(role, aiPane, editorPane, termPane string) string {
	switch role {
	case "ai":
		return aiPane
	case "editor":
		return editorPane
	case "term":
		return termPane
	default:
		return ""
	}
}

// ResolveLayoutRoles returns (barRole, barBefore, leftRole, rightRole) for sess.
func ResolveLayoutRoles(tc *tmux.Client, sess string) (string, string, string, string) {
	raw := tc.Out("display-message", "-p", "-t", "="+sess+":",
		"#{@ide_editor_before}\t#{@ide_term_before}\t#{@ide_bar_role}\t"+
			"#{@ide_bar_before}\t#{@ide_left_role}\t#{@ide_right_role}")
	var parts []string
	if strings.Contains(raw, "\t") {
		parts = strings.Split(raw, "\t")
	}
	partAt := func(idx int) string {
		if idx < len(parts) {
			return parts[idx]
		}
		return ""
	}
	edBefore := firstNonEmpty(partAt(0), tc.GetIdeVar(sess, "@ide_editor_before", "IDE_EDITOR_BEFORE"))
	termBefore := firstNonEmpty(partAt(1), tc.GetIdeVar(sess, "@ide_term_before", "IDE_TERM_BEFORE"))
	barRole := firstNonEmpty(partAt(2), tc.GetIdeVar(sess, "@ide_bar_role", "IDE_BAR_ROLE"), "term")
	barBefore := firstNonEmpty(partAt(3), tc.GetIdeVar(sess, "@ide_bar_before", "IDE_BAR_BEFORE"), termBefore, "0")
	leftRole := firstNonEmpty(partAt(4), tc.GetIdeVar(sess, "@ide_left_role", "IDE_LEFT_ROLE"))
	rightRole := firstNonEmpty(partAt(5), tc.GetIdeVar(sess, "@ide_right_role", "IDE_RIGHT_ROLE"))

	if leftRole == "" || rightRole == "" || leftRole == rightRole || leftRole == barRole || rightRole == barRole {
		switch barRole {
		case "term":
			if edBefore == "1" {
				leftRole, rightRole = "editor", "ai"
			} else {
				leftRole, rightRole = "ai", "editor"
			}
		case "ai":
			if edBefore == "1" {
				leftRole, rightRole = "editor", "term"
			} else {
				leftRole, rightRole = "term", "editor"
			}
		case "editor":
			leftRole, rightRole = "ai", "term"
		}
	}
	return barRole, barBefore, leftRole, rightRole
}

// RecordMainGeometry snapshots custom pane widths, heights, and swapped positions.
func RecordMainGeometry(tc *tmux.Client, sess, mainWin, aiPane, editorPane, termPane string, paneLines []string) {
	if paneLines == nil {
		out := tc.Out(
			"list-panes", "-t", mainWin, "-F",
			"#{pane_id}\t#{pane_left}\t#{pane_top}\t#{pane_width}\t#{pane_height}",
		)
		if out != "" {
			paneLines = strings.Split(out, "\n")
		}
	}
	type rect struct{ left, top, w, h int }
	coords := make(map[string]rect)
	for _, ln := range paneLines {
		p := strings.Split(ln, "\t")
		if len(p) != 5 {
			continue
		}
		l, e1 := strconv.Atoi(p[1])
		t, e2 := strconv.Atoi(p[2])
		w, e3 := strconv.Atoi(p[3])
		h, e4 := strconv.Atoi(p[4])
		if e1 == nil && e2 == nil && e3 == nil && e4 == nil {
			coords[p[0]] = rect{l, t, w, h}
		}
	}

	aiR, aiIn := coords[aiPane]
	edR, edIn := coords[editorPane]
	tmR, tmIn := coords[termPane]

	var updates []tmux.IdeVarPair
	addUpd := func(opt, env, val string) {
		updates = append(updates, tmux.IdeVarPair{Opt: opt, Env: env, Val: val})
	}

	if aiIn && edIn && tmIn {
		var barRole, pairA, pairB string
		var paLeft, paTop, paW, pbW, barTop, barH int
		switch {
		case aiR.top == edR.top && tmR.top != aiR.top:
			pairA, paLeft, paTop, paW = "ai", aiR.left, aiR.top, aiR.w
			pairB, pbW = "editor", edR.w
			barRole, barTop, barH = "term", tmR.top, tmR.h
		case edR.top == tmR.top && aiR.top != edR.top:
			pairA, paLeft, paTop, paW = "editor", edR.left, edR.top, edR.w
			pairB, pbW = "term", tmR.w
			barRole, barTop, barH = "ai", aiR.top, aiR.h
		case aiR.top == tmR.top && edR.top != aiR.top:
			pairA, paLeft, paTop, paW = "ai", aiR.left, aiR.top, aiR.w
			pairB, pbW = "term", tmR.w
			barRole, barTop, barH = "editor", edR.top, edR.h
		}
		if barRole != "" {
			var pbLeft int
			switch pairB {
			case "editor":
				pbLeft = edR.left
			case "term":
				pbLeft = tmR.left
			}
			leftRole, leftW, rightRole, rightW := pairA, paW, pairB, pbW
			if paLeft > pbLeft {
				leftRole, leftW, rightRole, rightW = pairB, pbW, pairA, paW
			}
			barBefore := "0"
			if barTop < paTop {
				barBefore = "1"
			}
			addUpd("@ide_bar_role", "IDE_BAR_ROLE", barRole)
			addUpd("@ide_bar_before", "IDE_BAR_BEFORE", barBefore)
			addUpd("@ide_term_before", "IDE_TERM_BEFORE", barBefore)
			if barH > 0 {
				addUpd("@ide_bar_height", "IDE_BAR_HEIGHT", strconv.Itoa(barH))
				addUpd("@ide_term_height", "IDE_TERM_HEIGHT", strconv.Itoa(barH))
			}
			addUpd("@ide_left_role", "IDE_LEFT_ROLE", leftRole)
			addUpd("@ide_right_role", "IDE_RIGHT_ROLE", rightRole)
			if leftW > 0 {
				addUpd("@ide_left_width", "IDE_LEFT_WIDTH", strconv.Itoa(leftW))
			}
			if rightW > 0 {
				addUpd("@ide_right_width", "IDE_RIGHT_WIDTH", strconv.Itoa(rightW))
			}
			if barRole == "term" {
				if edR.w > 0 {
					addUpd("@ide_editor_width", "IDE_EDITOR_WIDTH", strconv.Itoa(edR.w))
				}
				if aiR.w > 0 {
					addUpd("@ide_ai_width", "IDE_AI_WIDTH", strconv.Itoa(aiR.w))
				}
			} else if leftRole == "editor" || rightRole == "editor" {
				if edR.w > 0 {
					addUpd("@ide_editor_width", "IDE_EDITOR_WIDTH", strconv.Itoa(edR.w))
				}
			} else if leftRole == "ai" || rightRole == "ai" {
				if aiR.w > 0 {
					addUpd("@ide_ai_width", "IDE_AI_WIDTH", strconv.Itoa(aiR.w))
				}
			}
			edBefore := "0"
			if leftRole == "editor" {
				edBefore = "1"
			}
			addUpd("@ide_editor_before", "IDE_EDITOR_BEFORE", edBefore)
			swapped := "1"
			if barRole == "term" && barBefore == "0" && leftRole == "ai" {
				swapped = "0"
			}
			addUpd("@ide_swapped", "IDE_SWAPPED", swapped)
			tc.SetIdeVars(sess, updates)
			return
		}
	}

	var r1, r2, r3 string
	var p1, p2 rect
	switch {
	case aiIn && edIn && !tmIn:
		r1, p1, r2, p2, r3 = "ai", aiR, "editor", edR, "term"
	case aiIn && tmIn && !edIn:
		r1, p1, r2, p2, r3 = "ai", aiR, "term", tmR, "editor"
	case edIn && tmIn && !aiIn:
		r1, p1, r2, p2, r3 = "editor", edR, "term", tmR, "ai"
	}
	if r1 != "" && r2 != "" {
		if p1.top == p2.top {
			leftRole, leftW, rightRole, rightW := r1, p1.w, r2, p2.w
			if p1.left > p2.left {
				leftRole, leftW, rightRole, rightW = r2, p2.w, r1, p1.w
			}
			addUpd("@ide_bar_role", "IDE_BAR_ROLE", r3)
			addUpd("@ide_left_role", "IDE_LEFT_ROLE", leftRole)
			addUpd("@ide_right_role", "IDE_RIGHT_ROLE", rightRole)
			if leftW > 0 {
				addUpd("@ide_left_width", "IDE_LEFT_WIDTH", strconv.Itoa(leftW))
			}
			if rightW > 0 {
				addUpd("@ide_right_width", "IDE_RIGHT_WIDTH", strconv.Itoa(rightW))
			}
			if r3 == "term" {
				if edR.w > 0 {
					addUpd("@ide_editor_width", "IDE_EDITOR_WIDTH", strconv.Itoa(edR.w))
				}
				if aiR.w > 0 {
					addUpd("@ide_ai_width", "IDE_AI_WIDTH", strconv.Itoa(aiR.w))
				}
			}
			if leftRole == "editor" {
				addUpd("@ide_editor_before", "IDE_EDITOR_BEFORE", "1")
				addUpd("@ide_swapped", "IDE_SWAPPED", "1")
			} else {
				addUpd("@ide_editor_before", "IDE_EDITOR_BEFORE", "0")
				if r3 == "term" {
					addUpd("@ide_swapped", "IDE_SWAPPED", "0")
				}
			}
		} else {
			barRole, _, _, _ := ResolveLayoutRoles(tc, sess)
			barH := 0
			barBefore := "0"
			switch {
			case r1 == barRole:
				barH = p1.h
				if p1.top < p2.top {
					barBefore = "1"
				}
			case r2 == barRole:
				barH = p2.h
				if p2.top < p1.top {
					barBefore = "1"
				}
			default:
				addUpd("@ide_bar_role", "IDE_BAR_ROLE", r2)
				barH = p2.h
				if p2.top < p1.top {
					barBefore = "1"
				}
			}
			addUpd("@ide_bar_before", "IDE_BAR_BEFORE", barBefore)
			addUpd("@ide_term_before", "IDE_TERM_BEFORE", barBefore)
			if barH > 0 {
				addUpd("@ide_bar_height", "IDE_BAR_HEIGHT", strconv.Itoa(barH))
				addUpd("@ide_term_height", "IDE_TERM_HEIGHT", strconv.Itoa(barH))
			}
		}
		tc.SetIdeVars(sess, updates)
	}
}

// UnparkRolePane rejoins a parked _ide_park_<role> pane into mainWin, restoring saved geometry.
func UnparkRolePane(tc *tmux.Client, sess, role, mainWin, aiPane, editorPane, termPane, sock string) {
	targetPane := PaneForRole(role, aiPane, editorPane, termPane)
	if !tc.PaneIsParked(targetPane, mainWin) {
		return
	}
	winInfo := tc.Out(
		"display-message", "-p", "-t", mainWin,
		"#{window_zoomed_flag}\t#{window_width}\t#{window_height}",
	)
	parts := strings.Split(winInfo, "\t")
	if len(parts) > 0 && parts[0] == "1" {
		tc.Runner.Run("resize-pane", "-Z", "-t", mainWin)
	}
	winW, winH := 160, 48
	if len(parts) > 1 {
		if v, err := strconv.Atoi(parts[1]); err == nil && v >= 20 {
			winW = v
		}
	}
	if len(parts) > 2 {
		if v, err := strconv.Atoi(parts[2]); err == nil && v >= 10 {
			winH = v
		}
	}

	barRole, barBefore, leftRole, rightRole := ResolveLayoutRoles(tc, sess)
	var visPanes []string
	for _, p := range strings.Split(tc.Out("list-panes", "-t", mainWin, "-F", "#{pane_id}"), "\n") {
		if p != "" {
			visPanes = append(visPanes, p)
		}
	}
	actInWin := strings.TrimSpace(tc.Out("display-message", "-p", "-t", mainWin, "#{pane_id}"))
	firstPane := actInWin
	if len(visPanes) > 0 {
		firstPane = visPanes[0]
	}

	if role == barRole {
		savedH := firstNonEmpty(
			tc.GetIdeVar(sess, "@ide_bar_height", "IDE_BAR_HEIGHT"),
			tc.GetIdeVar(sess, "@ide_term_height", "IDE_TERM_HEIGHT"),
		)
		barH := ClampDim(savedH, winH, winH/4)
		if firstPane != "" {
			if barBefore == "1" {
				tc.Runner.Run(
					"join-pane", "-d", "-f", "-b", "-v", "-l", strconv.Itoa(barH),
					"-s", targetPane, "-t", firstPane,
				)
			} else {
				tc.Runner.Run(
					"join-pane", "-d", "-f", "-v", "-l", strconv.Itoa(barH),
					"-s", targetPane, "-t", firstPane,
				)
			}
		}
	} else {
		siblingRole, joinBefore := leftRole, false
		if role == leftRole {
			siblingRole, joinBefore = rightRole, true
		}
		siblingPane := PaneForRole(siblingRole, aiPane, editorPane, termPane)
		barPane := PaneForRole(barRole, aiPane, editorPane, termPane)
		var nonBarVis []string
		for _, p := range visPanes {
			if p != barPane {
				nonBarVis = append(nonBarVis, p)
			}
		}
		horizTarget := ""
		if tc.PaneInWin(siblingPane, mainWin) {
			horizTarget = siblingPane
		} else if len(nonBarVis) > 0 {
			horizTarget = nonBarVis[0]
			for _, p := range nonBarVis {
				if p == actInWin {
					horizTarget = actInWin
					break
				}
			}
		}
		if horizTarget != "" {
			var savedW string
			if joinBefore {
				savedW = tc.GetIdeVar(sess, "@ide_left_width", "IDE_LEFT_WIDTH")
			} else {
				savedW = tc.GetIdeVar(sess, "@ide_right_width", "IDE_RIGHT_WIDTH")
			}
			if savedW == "" {
				if role == "editor" {
					savedW = tc.GetIdeVar(sess, "@ide_editor_width", "IDE_EDITOR_WIDTH")
				} else if role == "ai" {
					savedW = tc.GetIdeVar(sess, "@ide_ai_width", "IDE_AI_WIDTH")
				}
			}
			targetW := ClampDim(savedW, winW, winW/2)
			if joinBefore {
				tc.Runner.Run(
					"join-pane", "-d", "-b", "-h", "-l", strconv.Itoa(targetW),
					"-s", targetPane, "-t", horizTarget,
				)
			} else {
				tc.Runner.Run(
					"join-pane", "-d", "-h", "-l", strconv.Itoa(targetW),
					"-s", targetPane, "-t", horizTarget,
				)
			}
		} else if firstPane != "" {
			savedBH := firstNonEmpty(
				tc.GetIdeVar(sess, "@ide_bar_height", "IDE_BAR_HEIGHT"),
				tc.GetIdeVar(sess, "@ide_term_height", "IDE_TERM_HEIGHT"),
			)
			barH := ClampDim(savedBH, winH, winH/4)
			pairH := ClampDim(strconv.Itoa(winH-barH), winH, (winH*3)/4)
			if barBefore == "1" {
				tc.Runner.Run(
					"join-pane", "-d", "-f", "-v", "-l", strconv.Itoa(pairH),
					"-s", targetPane, "-t", firstPane,
				)
			} else {
				tc.Runner.Run(
					"join-pane", "-d", "-f", "-b", "-v", "-l", strconv.Itoa(pairH),
					"-s", targetPane, "-t", firstPane,
				)
			}
		}
	}

	if pv, ok := constants.RoleParkVars[role]; ok {
		tc.SetIdeVar(sess, pv[0], pv[1], "0")
	}
	if role == "editor" && sock != "" {
		sock = nvimrpc.EnsureSessionEditorSocket(tc, sess, sock, editorPane)
		nvimrpc.RecoverAndChecktime(sock, firstNonEmpty(
			tc.GetIdeVar(sess, "@ide_workdir", "IDE_WORKDIR"),
			tc.GetIdeVar(sess, "@ide_initial_root", "IDE_INITIAL_ROOT"),
		), "")
	}
}

// HealSplitForRole recreates a killed role pane in its canonical split position inside mainWin.
func HealSplitForRole(
	tc *tmux.Client,
	sess, role, mainWin, aiPane, editorPane, termPane, curDir string,
	extraArgs []string,
) string {
	hasFH := false
	for _, a := range extraArgs {
		if a == "FORCE_HYPERLINK=1" {
			hasFH = true
			break
		}
	}
	if !hasFH {
		extraArgs = append(append([]string{}, extraArgs...), "-e", "FORCE_HYPERLINK=1")
	}
	barRole, barBefore, leftRole, rightRole := ResolveLayoutRoles(tc, sess)
	if role == barRole {
		args := []string{"split-window"}
		if barBefore == "1" {
			args = append(args, "-b")
		}
		args = append(args, "-f", "-v", "-P", "-F", "#{pane_id}", "-t", mainWin, "-l", "25%", "-c", curDir)
		args = append(args, extraArgs...)
		return tc.Out(args...)
	}
	siblingRole, joinBefore := leftRole, false
	if role == leftRole {
		siblingRole, joinBefore = rightRole, true
	}
	siblingPane := PaneForRole(siblingRole, aiPane, editorPane, termPane)
	if tc.PaneInWin(siblingPane, mainWin) {
		args := []string{"split-window"}
		if joinBefore {
			args = append(args, "-b")
		}
		args = append(args, "-h", "-P", "-F", "#{pane_id}", "-t", siblingPane, "-l", "50%", "-c", curDir)
		args = append(args, extraArgs...)
		return tc.Out(args...)
	}
	args := []string{"split-window"}
	if barBefore != "1" {
		args = append(args, "-b")
	}
	args = append(args, "-f", "-v", "-P", "-F", "#{pane_id}", "-t", mainWin, "-l", "75%", "-c", curDir)
	args = append(args, extraArgs...)
	return tc.Out(args...)
}

// ParkRolePane parks role non-destructively into _ide_park_<role>, refusing to hide the last visible pane.
func ParkRolePane(tc *tmux.Client, sess, role, mainWin, aiPane, editorPane, termPane, sock string) {
	targetPane := PaneForRole(role, aiPane, editorPane, termPane)
	if !tc.PaneInWin(targetPane, mainWin) {
		return
	}
	var visPanes []string
	for _, p := range strings.Split(tc.Out("list-panes", "-t", mainWin, "-F", "#{pane_id}"), "\n") {
		if p != "" {
			visPanes = append(visPanes, p)
		}
	}
	if len(visPanes) <= 1 {
		tc.Runner.Run("display-message", "-d", "2500", "-t", "="+sess+":", "Cannot hide the last visible IDE pane")
		return
	}
	if tc.Out("display-message", "-p", "-t", mainWin, "#{window_zoomed_flag}") == "1" {
		tc.Runner.Run("resize-pane", "-Z", "-t", mainWin)
	}
	RecordMainGeometry(tc, sess, mainWin, aiPane, editorPane, termPane, nil)

	activePane := tc.Out("display-message", "-p", "-t", mainWin, "#{pane_id}")
	lastPane := tc.Out("show-options", "-wqv", "-t", mainWin, "@ide_last_pane")
	fallbackPane := ""
	if activePane == targetPane {
		if lastPane != "" && lastPane != targetPane && tc.PaneInWin(lastPane, mainWin) {
			fallbackPane = lastPane
		} else {
			var cands []string
			switch role {
			case "term":
				cands = []string{editorPane, aiPane}
			case "editor":
				cands = []string{aiPane, termPane}
			case "ai":
				cands = []string{editorPane, termPane}
			}
			for _, c := range cands {
				if tc.PaneInWin(c, mainWin) {
					fallbackPane = c
					break
				}
			}
			if fallbackPane == "" {
				for _, vp := range visPanes {
					if vp != "" && vp != targetPane {
						fallbackPane = vp
						break
					}
				}
			}
		}
	}

	tc.Runner.Run("break-pane", "-d", "-s", targetPane, "-n", "_ide_park_"+role)
	if pv, ok := constants.RoleParkVars[role]; ok {
		tc.SetIdeVar(sess, pv[0], pv[1], "1")
	}
	parkWin := tc.Out("display-message", "-p", "-t", targetPane, "#{window_id}")
	if parkWin != "" && parkWin != mainWin {
		tc.Runner.Run(
			"set-option", "-w", "-t", parkWin, "automatic-rename", "off", ";",
			"set-option", "-w", "-t", parkWin, "allow-rename", "off",
		)
	}
	if fallbackPane != "" && tc.PaneInWin(fallbackPane, mainWin) {
		tc.Runner.Run("select-window", "-t", mainWin, ";", "select-pane", "-t", fallbackPane)
		if fallbackPane == editorPane && sock != "" {
			sock = nvimrpc.EnsureSessionEditorSocket(tc, sess, sock, editorPane)
			nvimrpc.RecoverAndChecktime(sock, firstNonEmpty(
				tc.GetIdeVar(sess, "@ide_workdir", "IDE_WORKDIR"),
				tc.GetIdeVar(sess, "@ide_initial_root", "IDE_INITIAL_ROOT"),
			), "")
		}
	}
}

// SwapIdePane directionally swaps the active pane with its neighbor (left|down|up|right).
func SwapIdePane(tc *tmux.Client, rawDir, targetArg string, stderr io.Writer) int {
	dirMap := map[string]string{
		"left": "-L", "l": "-L", "-l": "-L",
		"down": "-D", "d": "-D", "-d": "-D",
		"up": "-U", "u": "-U", "-u": "-U",
		"right": "-R", "r": "-R", "-r": "-R",
	}
	dirFlag, ok := dirMap[strings.ToLower(rawDir)]
	if !ok {
		_, _ = fmt.Fprintf(stderr, "Error: Invalid swap direction '%s'. Expected: left, down, up, or right.\n", rawDir)
		return 1
	}
	if constants.IsSwitcherSessionName(targetArg) {
		return 0
	}
	sess := tc.ResolveTargetSession(targetArg)
	if sess == "" {
		_, _ = fmt.Fprintf(stderr, "Error: %s\n", tmux.MissingSessionMsg(sess))
		return 1
	}

	querySnap := func() (string, int) {
		return tc.Runner.Run(
			"display-message", "-p", "-t", "="+sess+":",
			strings.Join([]string{
				"OPTS", "#{@ide_editor_pane}", "#{@ide_ai_pane}", "#{@ide_term_pane}",
				"#{@ide_main_win}", "#{@ide_layout_mode}", "#{@ide_docked_in}",
			}, constants.TmuxSep),
			";",
			"list-panes", "-s", "-t", "="+sess+":", "-F",
			strings.Join([]string{
				"PANE", "#{pane_id}", "#{window_id}", "#{window_name}",
				"#{@ide_role}", "#{pane_active}", "#{window_zoomed_flag}",
			}, constants.TmuxSep),
		)
	}
	snapOut, rc := querySnap()
	if rc != 0 || snapOut == "" {
		_, _ = fmt.Fprintf(stderr, "Error: %s\n", tmux.MissingSessionMsg(sess))
		return 1
	}

	type swapPane struct{ wid, wname, role, act, zoom string }
	var editorPane, aiPane, termPane, mainWin, layoutMode, dockedIn string
	panesByID := make(map[string]swapPane)
	optsPfx := "OPTS" + constants.TmuxSep
	panePfx := "PANE" + constants.TmuxSep

	parseSnap := func(raw string) {
		panesByID = make(map[string]swapPane)
		for _, ln := range strings.Split(raw, "\n") {
			ln = strings.TrimRight(ln, "\r")
			if strings.HasPrefix(ln, optsPfx) {
				op := splitPad(ln[len(optsPfx):], constants.TmuxSep, 6)
				editorPane, aiPane, termPane, mainWin, layoutMode, dockedIn = op[0], op[1], op[2], op[3], op[4], op[5]
			} else if strings.HasPrefix(ln, panePfx) {
				pp := strings.Split(ln[len(panePfx):], constants.TmuxSep)
				if len(pp) >= 6 {
					panesByID[pp[0]] = swapPane{pp[1], pp[2], pp[3], pp[4], pp[5]}
				}
			}
		}
	}
	parseSnap(snapOut)
	if constants.IsSwitcherSessionName(strings.TrimSpace(dockedIn)) {
		dock.UndockSessionIfDocked(tc, sess, strings.TrimSpace(dockedIn))
		if out2, rc2 := querySnap(); rc2 == 0 && out2 != "" {
			parseSnap(out2)
		}
	}

	resolveSwapRole := func(curP, role, optName, envName string, checkEnv bool) string {
		if curP != "" {
			if _, exists := panesByID[curP]; exists {
				return curP
			}
		}
		for pid, p := range panesByID {
			if p.role == role {
				tc.SetIdeVar(sess, optName, envName, pid)
				return pid
			}
		}
		if checkEnv {
			envLine := tc.Out("show-environment", "-t", "="+sess, envName)
			pfx := envName + "="
			if strings.HasPrefix(envLine, pfx) {
				fb := envLine[len(pfx):]
				if _, exists := panesByID[fb]; fb != "" && exists {
					return fb
				}
			}
		}
		return ""
	}
	editorPane = resolveSwapRole(editorPane, "editor", "@ide_editor_pane", "NVIM_IDE_PANE", true)
	aiPane = resolveSwapRole(aiPane, "ai", "@ide_ai_pane", "IDE_AI_PANE", true)
	termPane = resolveSwapRole(
		termPane, "term", "@ide_term_pane", "IDE_TERM_PANE",
		firstNonEmpty(layoutMode, "3pane") != "2pane",
	)

	mainWinValid := false
	if mainWin != "" {
		for _, p := range panesByID {
			if p.wid == mainWin && !strings.HasPrefix(p.wname, "_ide_park_") {
				mainWinValid = true
				break
			}
		}
	}
	if !mainWinValid {
		mainWin = tc.ResolveMainWin(sess, editorPane, aiPane, termPane)
	}
	if mainWin == "" {
		return 1
	}

	srcPane := ""
	wasZoomed := false
	for pid, p := range panesByID {
		if p.wid == mainWin {
			if p.zoom == "1" {
				wasZoomed = true
			}
			if p.act == "1" && srcPane == "" {
				srcPane = pid
			}
		}
	}
	if srcPane == "" {
		srcPane = tc.Out("display-message", "-p", "-t", mainWin, "#{pane_id}")
	}
	if srcPane == "" {
		return 0
	}

	var probeCmd []string
	if wasZoomed {
		probeCmd = append(probeCmd, "resize-pane", "-Z", "-t", mainWin, ";")
	}
	probeCmd = append(
		probeCmd,
		"select-pane", "-t", srcPane, dirFlag, ";",
		"display-message", "-p", "-t", mainWin, "#{pane_id}",
	)
	dstPane := strings.TrimSpace(tc.Out(probeCmd...))
	if dstPane != "" && dstPane != srcPane {
		geomOut := tc.Out(
			"swap-pane", "-s", srcPane, "-t", dstPane, ";",
			"select-pane", "-t", srcPane, ";",
			"list-panes", "-t", mainWin, "-F", "#{pane_id}\t#{pane_left}\t#{pane_top}\t#{pane_width}\t#{pane_height}",
		)
		var geomLines []string
		if geomOut != "" {
			geomLines = strings.Split(geomOut, "\n")
		}
		RecordMainGeometry(tc, sess, mainWin, aiPane, editorPane, termPane, geomLines)
	}
	return 0
}

// StatusClick handles fallback column-bounded top-bar clicks for tmux < 3.4.
func StatusClick(tc *tmux.Client, xStr, targetArg string, stderr io.Writer) int {
	x, err := strconv.Atoi(strings.TrimSpace(xStr))
	if err != nil {
		return 0
	}
	sess := tc.ResolveTargetSession(targetArg)
	if sess == "" || !tc.SessionExists(sess) {
		return 0
	}
	info := tc.Out("display-message", "-p", "-t", "="+sess+":", strings.Join([]string{
		"#{@ide_role}", "#{@ide_ai_cli}", "#{window_zoomed_flag}", "#{T:status-left}",
		"#{window_name}", "#{client_width}", "#{@ide_ai_parked}", "#{@ide_ed_parked}", "#{@ide_term_parked}",
	}, constants.TmuxSep))
	p := splitPad(info, constants.TmuxSep, 9)
	role := p[0]
	aiCLI := firstNonEmpty(p[1], "AI")
	zoomed := p[2] == "1"
	statusLeftRaw := p[3]
	winName := p[4]
	cwVal, _ := strconv.Atoi(strings.TrimSpace(p[5]))
	aiParked := strings.TrimSpace(p[6]) == "1"
	edParked := strings.TrimSpace(p[7]) == "1"
	termParked := strings.TrimSpace(p[8]) == "1"
	if winName != "" && winName != "ide" {
		return 0
	}

	leftLen := constants.VisibleWidth(sess) + 6
	if statusLeftRaw != "" {
		plainLeft := strings.ReplaceAll(tmuxStyleTagRe.ReplaceAllString(statusLeftRaw, ""), "#S", sess)
		leftLen = constants.VisibleWidth(plainLeft)
	}
	if leftLen > 48 {
		leftLen = 48
	}
	rel := x - leftLen
	if rel < 0 {
		return 0
	}

	compactTabs := cwVal > 0 && cwVal < 95
	aiSfx, edSfx, termSfx, zoomW := keymap.TopbarTabSuffixWidths(compactTabs, role, aiParked, edParked, termParked)

	rolePad := func(want string) int {
		if role == want {
			return 2
		}
		return 0
	}
	aiW := 1 + rolePad("ai") + 2 + constants.VisibleWidth(aiCLI) + aiSfx
	edW := rolePad("editor") + 8 + edSfx
	termW := rolePad("term") + 7 + termSfx

	edStart := aiW + 3
	edEnd := edStart + edW
	termStart := edEnd + 3
	termEnd := termStart + termW
	zoomStart := termEnd + 2
	zoomEnd := zoomStart + zoomW

	switch {
	case rel >= 0 && rel < aiW:
		return ToggleMainPane(tc, "ai", sess, false, true, stderr)
	case rel >= edStart && rel < edEnd:
		return ToggleMainPane(tc, "editor", sess, false, true, stderr)
	case rel >= termStart && rel < termEnd:
		return ToggleMainPane(tc, "term", sess, false, true, stderr)
	case zoomed && rel >= zoomStart && rel < zoomEnd:
		tc.Runner.Run("resize-pane", "-Z", "-t", "="+sess+":")
	}
	return 0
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
