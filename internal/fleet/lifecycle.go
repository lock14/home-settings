package fleet

import (
	"fmt"
	"html"
	"io"
	"os"
	"runtime"
	"strconv"
	"strings"
	"time"

	"github.com/lock14/home-settings/internal/ansi"
	"github.com/lock14/home-settings/internal/constants"
	"github.com/lock14/home-settings/internal/envpath"
	"github.com/lock14/home-settings/internal/hooks"
	"github.com/lock14/home-settings/internal/nvimrpc"
	"github.com/lock14/home-settings/internal/proc"
	"github.com/lock14/home-settings/internal/shellutil"
	"github.com/lock14/home-settings/internal/tmux"
	"github.com/lock14/home-settings/internal/vcs"
)

// MapRawAIStateBadge maps raw @ide_ai_state and @ide_ai_attn to the canonical fleet badge.
func MapRawAIStateBadge(rawState, rawAttn string) string {
	st := strings.ToLower(strings.TrimSpace(rawState))
	attn := strings.TrimSpace(rawAttn)
	switch {
	case st == "approval" || (attn == "1" && st != "done"):
		return "ATTN"
	case st == "quota":
		return "QUOTA"
	case st == "running":
		return "WORKING"
	case st == "done":
		return "DONE"
	case st == "idle":
		return "IDLE"
	default:
		return ""
	}
}

// FormatSwitcherPaneLabel formats the right-pane Alt+w header "<sess> · <ai_cli>[ · <STATE>]".
func FormatSwitcherPaneLabel(sess, aiCLI, state string) string {
	cliLbl := aiCLI
	if cliLbl == "" {
		cliLbl = "AI"
	}
	stLbl := strings.TrimSpace(state)
	if stLbl != "" && stLbl != "-" {
		return fmt.Sprintf("%s · %s · %s", sess, cliLbl, stLbl)
	}
	return fmt.Sprintf("%s · %s", sess, cliLbl)
}

// RefreshTopbar recomputes and publishes @ide_fleet_count, @ide_fleet_active, and @ide_attn_summary.
func RefreshTopbar(tc *tmux.Client, notifySwitchers bool) int {
	var rawSessions []RawSession
	var paneRows []PaneRow
	var swFzfCandidates []string
	type swLabelTarget struct{ swName, swTgt, curLbl string }
	var swLabelTargets []swLabelTarget

	if notifySwitchers {
		sessFields := append(append([]string{"SESS"}, sessionFmtFields...),
			"#{@ide_switcher}",
			"#{@ide_sw_done}",
			"#{@ide_sw_mode}",
			"#{@ide_sw_fzf_pane}",
			"#{@ide_sw_docked_sess}",
			"#{@ide_sw_selected_sess}",
			"#{@ide_sw_label}",
		)
		paneFields := append([]string{"PANE"}, paneFmtFields...)
		out, rc := tc.Runner.Run(
			"list-sessions", "-F", strings.Join(sessFields, constants.TmuxSep),
			";",
			"list-panes", "-a", "-F", strings.Join(paneFields, constants.TmuxSep),
		)
		if rc != 0 {
			return 0
		}
		sessPfx := "SESS" + constants.TmuxSep
		panePfx := "PANE" + constants.TmuxSep
		var swPanesRaw []string
		for _, ln := range strings.Split(out, "\n") {
			ln = strings.TrimRight(ln, "\r")
			if strings.HasPrefix(ln, sessPfx) {
				cols := padCols(strings.Split(ln[len(sessPfx):], constants.TmuxSep), 26)
				if tmux.IsIdeSessionMeta(cols[0], cols[4], cols[5], cols[6]) {
					rawSessions = append(rawSessions, parseRawSession(cols[:19]))
				} else if strings.TrimSpace(cols[19]) == "1" &&
					strings.TrimSpace(cols[20]) != "1" &&
					strings.TrimSpace(cols[21]) != "new" {
					if fp := strings.TrimSpace(cols[22]); fp != "" {
						swPanesRaw = append(swPanesRaw, fp)
					}
					swName := strings.TrimSpace(cols[0])
					swTgt := shellutil.FirstNonEmpty(strings.TrimSpace(cols[23]), strings.TrimSpace(cols[24]))
					swCurLbl := strings.TrimSpace(cols[25])
					if swName != "" && swTgt != "" {
						swLabelTargets = append(swLabelTargets, swLabelTarget{swName, swTgt, swCurLbl})
					}
				}
			} else if strings.HasPrefix(ln, panePfx) {
				cols := padCols(strings.Split(ln[len(panePfx):], constants.TmuxSep), 13)
				paneRows = append(paneRows, PaneRow{
					Sess: cols[0], WinID: cols[1], WinName: cols[2], PaneID: cols[3],
					PanePID: cols[4], PaneActive: cols[5], WinActive: cols[6], WinZoomed: cols[7],
					Role: cols[8], Path: cols[9], Cmd: cols[10], WinActivity: cols[11], SwPlacehold: cols[12],
				})
			}
		}
		if len(swPanesRaw) > 0 {
			livePaneIDs := make(map[string]bool, len(paneRows))
			for _, pr := range paneRows {
				if pr.PaneID != "" {
					livePaneIDs[pr.PaneID] = true
				}
			}
			for _, fp := range swPanesRaw {
				if livePaneIDs[fp] {
					swFzfCandidates = append(swFzfCandidates, fp)
				}
			}
		}
	} else {
		var up bool
		rawSessions, paneRows, up = QuerySnapshot(tc)
		if !up {
			return 0
		}
	}

	var entries []Entry
	if len(rawSessions) > 0 {
		entries = ClassifyFromSnapshot(tc, rawSessions, paneRows, false, "", float64(time.Now().Unix()), nil)
	}
	activeCount := 0
	for _, e := range entries {
		if e.State == "WORKING" {
			activeCount++
		}
	}
	cmds := []string{
		"set-option", "-gq", "@ide_fleet_count", strconv.Itoa(len(entries)),
		";",
		"set-option", "-gq", "@ide_fleet_active", strconv.Itoa(activeCount),
		";",
		"set-option", "-gq", "@ide_attn_summary", FormatAttnSummary(entries),
		";",
		"refresh-client", "-S",
	}
	if len(swLabelTargets) > 0 && len(entries) > 0 {
		bySess := make(map[string]Entry, len(entries))
		for _, e := range entries {
			bySess[e.Sess] = e
		}
		for _, t := range swLabelTargets {
			if strings.Contains(t.curLbl, "in other switcher") {
				continue
			}
			ent, ok := bySess[t.swTgt]
			if !ok {
				continue
			}
			nextLbl := FormatSwitcherPaneLabel(t.swTgt, ent.AICLI, ent.State)
			if nextLbl != t.curLbl {
				cmds = append(cmds, ";", "set-option", "-q", "-t", "="+t.swName+":", "@ide_sw_label", nextLbl)
			}
		}
	}
	for _, fp := range swFzfCandidates {
		cmds = append(cmds, ";", "send-keys", "-t", fp, "F12")
	}
	tc.Runner.Run(cmds...)
	return 0
}

func parseRawSession(cols []string) RawSession {
	aiCLI := shellutil.FirstNonEmpty(cols[9], "agy")
	wd := shellutil.FirstNonEmpty(cols[10], cols[11])
	initRoot := shellutil.FirstNonEmpty(cols[11], cols[10])
	return RawSession{
		Sess: cols[0], Activity: cols[1], LastAttached: cols[2], Attached: cols[3],
		IdeSess: cols[4], IdeSock: cols[5], IdeWin: cols[6], AIPane: cols[7], EdPane: cols[8],
		AICLI: aiCLI, Workdir: wd, InitRoot: initRoot, AIState: cols[12], AIAttn: cols[13],
		AIAttnTS: cols[14], AIStateTS: cols[15], AIParked: cols[16], AIMsg: cols[17], QuitErr: cols[18],
	}
}

// SessionAIView holds a single-query visibility, focus, and lifecycle snapshot for a session.
type SessionAIView struct {
	Exists    bool
	IsIde     bool
	AIVisible bool
	AIFocused bool
	AIPane    string
	IdeSock   string
	AIState   string
	AIAttn    string
	AIAttnTS  string
	AIStateTS string
	AICLI     string
	Workdir   string
	AIMsg     string
}

// InspectSessionAIView snapshots AI visibility, focus, and @ide_ai_* state in one tmux query.
func InspectSessionAIView(tc *tmux.Client, sess string, needFocus bool) SessionAIView {
	empty := SessionAIView{AICLI: "agy"}
	if sess == "" {
		return empty
	}
	fmtStr := strings.Join([]string{
		"#{session_name}", "#{session_attached}", "#{@ide_session}", "#{@ide_socket}",
		"#{window_id}", "#{window_name}", "#{window_active}", "#{window_zoomed_flag}",
		"#{pane_active}", "#{@ide_role}", "#{@ide_main_win}", "#{@ide_ai_pane}",
		"#{@ide_ai_parked}", "#{@ide_ai_state}", "#{@ide_ai_attn}", "#{@ide_ai_attn_ts}",
		"#{@ide_ai_state_ts}", "#{@ide_ai_cli}", "#{@ide_workdir}", "#{@ide_initial_root}",
		"#{@ide_ai_msg}", "#{@ide_docked_in}",
	}, constants.TmuxSep)
	out, rc := tc.Runner.Run("display-message", "-p", "-t", "="+sess+":", fmtStr)
	if rc != 0 {
		return empty
	}
	raw := strings.TrimRight(out, "\r\n")
	if !strings.Contains(raw, constants.TmuxSep) {
		return empty
	}
	p := padCols(strings.Split(raw, constants.TmuxSep), 22)
	sessName := strings.TrimSpace(p[0])
	sessAttached := strings.TrimSpace(p[1])
	ideSess := strings.TrimSpace(p[2])
	ideSock := strings.TrimSpace(p[3])
	winID := strings.TrimSpace(p[4])
	wname := strings.TrimSpace(p[5])
	winActive := strings.TrimSpace(p[6])
	zoomed := strings.TrimSpace(p[7])
	paneActive := strings.TrimSpace(p[8])
	prole := strings.TrimSpace(p[9])
	mainWin := strings.TrimSpace(p[10])
	aiPane := strings.TrimSpace(p[11])
	aiParked := strings.TrimSpace(p[12])
	aiState := strings.TrimSpace(p[13])
	aiAttn := strings.TrimSpace(p[14])
	aiAttnTS := strings.TrimSpace(p[15])
	aiStateTS := strings.TrimSpace(p[16])
	aiCLI := shellutil.FirstNonEmpty(strings.TrimSpace(p[17]), "agy")
	workdir := strings.TrimRight(p[18], "\r\n")
	initRoot := strings.TrimRight(p[19], "\r\n")
	aiMsg := strings.TrimSpace(p[20])
	dockedIn := strings.TrimSpace(p[21])

	sessExists := sessName == sess
	isIde := sessExists && tmux.IsIdeSessionMeta(sessName, ideSess, ideSock, mainWin)
	geomVisible := isIde &&
		sessAttached != "" && sessAttached != "0" &&
		winActive == "1" &&
		!strings.HasPrefix(wname, "_ide_park_") &&
		(mainWin == "" || winID == mainWin) &&
		aiParked != "1" &&
		!(zoomed == "1" && prole != "ai") &&
		!constants.IsSwitcherSessionName(dockedIn)
	hasFocus := needFocus && geomVisible && tc.SessionHasFocusedClient(sess)
	aiVisible := hasFocus && geomVisible
	aiFocused := aiVisible && paneActive == "1" && prole == "ai"

	if isIde && constants.IsSwitcherSessionName(dockedIn) {
		swRaw := tc.Out("display-message", "-p", "-t", "="+dockedIn+":",
			strings.Join([]string{
				"#{session_attached}", "#{window_active}", "#{window_zoomed_flag}",
				"#{pane_active}", "#{pane_id}", "#{@ide_sw_docked_pane}", "#{@ide_sw_docked_sess}",
			}, constants.TmuxSep))
		if strings.Contains(swRaw, constants.TmuxSep) {
			sw := padCols(strings.Split(swRaw, constants.TmuxSep), 7)
			swAtt, swWact, swZoom, swPact, swPID, swDP, swDS :=
				strings.TrimSpace(sw[0]), strings.TrimSpace(sw[1]), strings.TrimSpace(sw[2]),
				strings.TrimSpace(sw[3]), strings.TrimSpace(sw[4]), strings.TrimSpace(sw[5]), strings.TrimSpace(sw[6])
			swGeom := swDS == sess && swDP != "" && swAtt != "" && swAtt != "0" &&
				swWact == "1" && !(swZoom == "1" && swPID != swDP)
			if swGeom {
				swFoc := needFocus && tc.SessionHasFocusedClient(dockedIn)
				aiVisible = aiVisible || swFoc
				aiFocused = aiFocused || (swFoc && swPact == "1" && swPID == swDP)
			}
		}
	}

	return SessionAIView{
		Exists:    sessExists,
		IsIde:     isIde,
		AIVisible: aiVisible,
		AIFocused: aiFocused,
		AIPane:    aiPane,
		IdeSock:   ideSock,
		AIState:   strings.ToLower(aiState),
		AIAttn:    aiAttn,
		AIAttnTS:  aiAttnTS,
		AIStateTS: aiStateTS,
		AICLI:     aiCLI,
		Workdir:   shellutil.FirstNonEmpty(workdir, initRoot),
		AIMsg:     aiMsg,
	}
}

func resolveIdeNotifyPolicy(tc *tmux.Client, sess string) string {
	raw := ""
	if v, ok := os.LookupEnv("IDE_NOTIFY"); ok && (strings.TrimSpace(v) != "" || os.Getenv("TMUX") == "") {
		raw = v
	} else {
		seenInSess := false
		if sess != "" {
			sessLine := strings.TrimSpace(tc.Out("show-environment", "-t", "="+sess, "IDE_NOTIFY"))
			if sessLine == "-IDE_NOTIFY" {
				seenInSess = true
				raw = ""
			} else if strings.HasPrefix(sessLine, "IDE_NOTIFY=") {
				seenInSess = true
				raw = sessLine[len("IDE_NOTIFY="):]
			}
		}
		if !seenInSess {
			globLine := strings.TrimSpace(tc.Out("show-environment", "-g", "IDE_NOTIFY"))
			if strings.HasPrefix(globLine, "IDE_NOTIFY=") {
				raw = globLine[len("IDE_NOTIFY="):]
			}
		}
	}
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "1", "true", "on", "yes", "unfocused":
		return "unfocused"
	case "always":
		return "always"
	default:
		return "off"
	}
}

func escapeTerminalNotifier(text string) string {
	if len(text) > 0 && strings.ContainsRune(`[({<"\`, rune(text[0])) {
		return `\` + text
	}
	return text
}

func dispatchAgentNotification(tc *tmux.Client, state, sess, message string, aiVisible bool, aiCLI, workdir string) {
	effCLI := shellutil.FirstNonEmpty(aiCLI, tc.GetIdeVar(sess, "@ide_ai_cli", "IDE_AI_CLI"), "agy")
	effWorkdir := shellutil.FirstNonEmpty(
		workdir,
		tc.GetIdeVar(sess, "@ide_workdir", "IDE_WORKDIR"),
		tc.GetIdeVar(sess, "@ide_initial_root", "IDE_INITIAL_ROOT"),
	)
	title := fmt.Sprintf("IDE [%s] · Turn complete", sess)
	if state == "approval" {
		title = fmt.Sprintf("IDE [%s] · Approval needed", sess)
	}
	cleanMsg := ""
	if message != "" {
		cleanMsg = ansi.SanitizeAgentMsg(message, 200)
	}
	body := cleanMsg
	if body == "" {
		if state == "approval" {
			body = fmt.Sprintf("%s is waiting for input in %s", effCLI, sess)
		} else {
			body = fmt.Sprintf("%s finished turn in %s", effCLI, sess)
		}
	}

	if rules := hooks.RulesWithFn("ide_notify"); rules != "" {
		tmux.SpawnDetached([]string{
			"bash", "-c",
			`. "$1" && declare -F ide_notify >/dev/null && ide_notify "$2" "$3" "$4" "$5" "$6" "$7"`,
			"ide", rules, state, sess, effCLI, effWorkdir, title, body,
		}, nil)
	}

	policy := resolveIdeNotifyPolicy(tc, sess)
	if policy == "off" || tc.IsSSHSession(sess) {
		return
	}
	if policy == "unfocused" && aiVisible {
		return
	}

	syncID := "ide-" + sess
	if runtime.GOOS == "darwin" {
		tnBin := envpath.WhichExecutable("terminal-notifier")
		osaBin := envpath.WhichExecutable("osascript")
		tnTitle := escapeTerminalNotifier(title)
		tnBody := escapeTerminalNotifier(body)
		osaScript := "on run argv\ndisplay notification (item 2 of argv) with title (item 1 of argv)\nend run"
		switch {
		case tnBin != "" && osaBin != "":
			tmux.SpawnDetached([]string{
				"sh", "-c",
				`"$1" -title "$2" -message "$3" -group "$4" || "$5" -e "$6" -- "$7" "$8"`,
				"ide-notify", tnBin, tnTitle, tnBody, syncID, osaBin, osaScript, title, body,
			}, nil)
		case tnBin != "":
			tmux.SpawnDetached([]string{tnBin, "-title", tnTitle, "-message", tnBody, "-group", syncID}, nil)
		case osaBin != "":
			tmux.SpawnDetached([]string{osaBin, "-e", osaScript, "--", title, body}, nil)
		}
		return
	}

	tc.DiscoverDisplayEnv(sess, false)
	if os.Getenv("DBUS_SESSION_BUS_ADDRESS") == "" && os.Getenv("DISPLAY") == "" && os.Getenv("WAYLAND_DISPLAY") == "" {
		return
	}
	escBody := html.EscapeString(body)
	escBody = strings.ReplaceAll(escBody, "&#34;", `"`)
	escBody = strings.ReplaceAll(escBody, "&#39;", `'`)
	escBody = strings.ReplaceAll(escBody, "&quot;", `"`)
	busctlBin := envpath.WhichExecutable("busctl")
	nsendBin := envpath.WhichExecutable("notify-send")
	envCopy := os.Environ()
	switch {
	case busctlBin != "" && nsendBin != "":
		tmux.SpawnDetached([]string{
			"sh", "-c",
			`"$1" --user --auto-start=no -- call org.freedesktop.Notifications /org/freedesktop/Notifications ` +
				`org.freedesktop.Notifications Notify 'susssasa{sv}i' ide 0 "" "$2" "$3" 0 2 urgency y 1 ` +
				`x-canonical-private-synchronous s "$4" -1 || ` +
				`"$5" -a ide -u normal -h "string:x-canonical-private-synchronous:$4" -- "$2" "$3"`,
			"ide-notify", busctlBin, title, escBody, syncID, nsendBin,
		}, envCopy)
	case busctlBin != "":
		tmux.SpawnDetached([]string{
			busctlBin, "--user", "--auto-start=no", "--", "call",
			"org.freedesktop.Notifications", "/org/freedesktop/Notifications", "org.freedesktop.Notifications",
			"Notify", "susssasa{sv}i", "ide", "0", "", title, escBody, "0", "2",
			"urgency", "y", "1", "x-canonical-private-synchronous", "s", syncID, "-1",
		}, envCopy)
	case nsendBin != "":
		tmux.SpawnDetached([]string{
			nsendBin, "-a", "ide", "-u", "normal",
			"-h", "string:x-canonical-private-synchronous:" + syncID,
			"--", title, escBody,
		}, envCopy)
	}
}

// SetAgentState transitions deterministic AI lifecycle state (running, approval, quota, done, idle).
func SetAgentState(
	tc *tmux.Client, rawState, targetArg, message string, jsonArgs []string, stdinRaw string, stderr io.Writer,
) int {
	state := strings.ToLower(strings.TrimSpace(rawState))
	switch state {
	case "running", "approval", "quota", "done", "idle":
	default:
		_, _ = fmt.Fprintf(
			stderr,
			"Error: Invalid 'ide state' value '%s'. Expected: running, approval, quota, done, or idle.\n",
			rawState,
		)
		return 1
	}

	ev := ParseHookEvent(stdinRaw, jsonArgs)
	if ev.NotifType == "idle_prompt" || ev.IsChild {
		return 0
	}
	if IsNonForegroundConversation(ev.ConversationID, ev.AppDataDir) {
		return 0
	}
	if state == "done" {
		switch {
		case ev.IsQuotaError:
			state = "quota"
		case ev.FullyIdle != nil && !*ev.FullyIdle:
			state = "running"
		case ev.NotifType == "user_canceled":
			state = "idle"
		}
	}

	var sess string
	if targetArg != "" {
		sess = tc.ResolveTargetSession(targetArg)
		if sess == "" {
			_, _ = fmt.Fprintf(stderr, "Error: %s\n", tmux.MissingSessionMsg(targetArg))
			return 1
		}
	} else {
		if os.Getenv("TMUX") == "" {
			return 0
		}
		sess = tc.CurrentIdeSession()
		if sess == "" {
			return 0
		}
	}

	view := InspectSessionAIView(tc, sess, state == "approval" || state == "done")
	if !view.Exists || !view.IsIde {
		if targetArg != "" {
			_, _ = fmt.Fprintf(stderr, "Error: %s\n", tmux.MissingSessionMsg(shellutil.FirstNonEmpty(sess, targetArg)))
			return 1
		}
		return 0
	}
	if targetArg == "" && ev.HasPayload {
		callerPane := strings.TrimSpace(os.Getenv("TMUX_PANE"))
		aiPane := strings.TrimSpace(view.AIPane)
		if callerPane != "" && aiPane != "" && callerPane != aiPane {
			return 0
		}
	}

	prevState := view.AIState
	rawPrevAttn := view.AIAttn
	prevAttn := "0"
	if rawPrevAttn == "1" {
		prevAttn = "1"
	}
	curTS := view.AIAttnTS
	curStateTS := view.AIStateTS
	prevMsg := view.AIMsg

	now := float64(time.Now().UnixNano()) / 1e9
	stateTSVal := strconv.FormatInt(int64(now), 10)
	if prevState == state && curStateTS != "" {
		stateTSVal = curStateTS
	}

	rawMsg := strings.TrimSpace(message)
	if rawMsg == "" {
		rawMsg = ev.Msg
	}
	cleanMsg := ansi.SanitizeAgentMsg(rawMsg, 160)
	msgVal := ""
	if state == "approval" || state == "quota" || state == "done" {
		if cleanMsg != "" {
			msgVal = cleanMsg
		} else if prevState == state {
			msgVal = prevMsg
		}
	}

	nextAttn := "0"
	attnTSVal := ""
	if state == "approval" || state == "done" {
		if !view.AIFocused {
			nextAttn = "1"
			if prevAttn == "1" && curTS != "" {
				attnTSVal = curTS
			} else {
				attnTSVal = fmt.Sprintf("%.6f", now)
			}
		}
	}

	unchanged := prevState == state && rawPrevAttn == nextAttn &&
		curTS == attnTSVal && curStateTS == stateTSVal && prevMsg == msgVal
	if !unchanged {
		tc.Runner.Run(BuildAIStateOptionCmds(sess, state, nextAttn, attnTSVal, stateTSVal, msgVal)...)
	}

	RefreshTopbar(tc, true)
	if state == "running" && prevState != "running" {
		vcs.SnapshotJJ(view.Workdir)
	} else if state == "done" {
		vcs.SnapshotJJ(view.Workdir)
		nvimrpc.RefreshSessionEditorOnAIDone(tc, sess, view.Workdir, view.IdeSock)
		vcs.MarkGitPRCacheStale(view.Workdir)
	}
	if nextAttn == "1" && (state == "approval" || state == "done") && (prevState != state || prevAttn != "1") {
		dispatchAgentNotification(tc, state, sess, rawMsg, view.AIVisible, view.AICLI, view.Workdir)
	}
	return 0
}

// AckAISession acknowledges AI attention on one or more sessions (done -> idle; approval muted).
func AckAISession(tc *tmux.Client, targets []string, fromHook, refreshAlways, enteringAI bool) int {
	var resolved []string
	seen := make(map[string]bool)
	for _, t := range targets {
		if t == "" {
			continue
		}
		if cand := tc.ResolveTargetSession(t); cand != "" && !seen[cand] {
			seen[cand] = true
			resolved = append(resolved, cand)
		}
	}
	if len(resolved) == 0 && len(targets) == 0 && os.Getenv("TMUX") != "" {
		if cur := tc.CurrentIdeSession(); cur != "" {
			resolved = append(resolved, cur)
		}
	}

	shouldRefresh := refreshAlways
	var batchCmds []string
	appendBatch := func(cmds ...string) {
		if len(batchCmds) > 0 {
			batchCmds = append(batchCmds, ";")
		}
		batchCmds = append(batchCmds, cmds...)
	}
	nowS := strconv.FormatInt(time.Now().Unix(), 10)
	needFocus := fromHook && !enteringAI

	for _, sess := range resolved {
		if sess == "" {
			continue
		}
		view := InspectSessionAIView(tc, sess, needFocus)
		if !view.Exists || !view.IsIde {
			continue
		}
		aiPaneID := shellutil.FirstNonEmpty(view.AIPane, tc.ResolveRolePane(sess, "ai", "@ide_ai_pane", "IDE_AI_PANE"))
		if view.AIState != "" || (view.AIAttn != "" && view.AIAttn != "0") || view.AIMsg != "" {
			aiAlive := false
			if aiPaneID != "" {
				pInfo := tc.Out("display-message", "-p", "-t", aiPaneID,
					strings.Join([]string{"#{pane_id}", "#{pane_pid}", "#{pane_current_command}"}, constants.TmuxSep))
				if strings.Contains(pInfo, constants.TmuxSep) {
					parts := padCols(strings.Split(pInfo, constants.TmuxSep), 3)
					if parts[0] == aiPaneID {
						aiAlive = proc.PaneHasChildProcs(parts[1], parts[2])
					}
				}
			}
			if !aiAlive {
				appendBatch(BuildAIStateOptionCmds(sess, "", "0", "", "", "")...)
				shouldRefresh = true
				continue
			}
		}

		canAck := !fromHook || view.AIFocused || enteringAI
		if canAck && ((view.AIAttn != "" && view.AIAttn != "0") || view.AIState == "done") {
			nextState := view.AIState
			nextMsg := view.AIMsg
			if view.AIState == "done" {
				nextState = "idle"
				nextMsg = ""
			}
			nextStateTS := ""
			if nextState == view.AIState && view.AIStateTS != "" {
				nextStateTS = view.AIStateTS
			} else if nextState != "" {
				nextStateTS = nowS
			}
			appendBatch(BuildAIStateOptionCmds(sess, nextState, "0", "", nextStateTS, nextMsg)...)
			shouldRefresh = true
		}
	}

	if len(batchCmds) > 0 {
		tc.Runner.Run(batchCmds...)
	}
	if shouldRefresh {
		RefreshTopbar(tc, true)
	}
	return 0
}

// OpenSessionPR opens the cached or .git/config PR/MR URL for targetArg in browser or OSC 52.
func OpenSessionPR(tc *tmux.Client, targetArg string, stderr io.Writer) int {
	var sess string
	if targetArg != "" {
		sess = tc.ResolveTargetSession(targetArg)
	} else if os.Getenv("TMUX") != "" {
		sess = tc.CurrentIdeSession()
	}
	if sess == "" || !tc.SessionExists(sess) || !tc.CheckIsIdeSession(sess) {
		_, _ = fmt.Fprintf(stderr, "Error: %s\n", tmux.MissingSessionMsg(shellutil.FirstNonEmpty(sess, targetArg)))
		return 1
	}
	workdir := shellutil.FirstNonEmpty(
		tc.GetIdeVar(sess, "@ide_workdir", "IDE_WORKDIR"),
		tc.GetIdeVar(sess, "@ide_initial_root", "IDE_INITIAL_ROOT"),
		strings.TrimSpace(tc.Out("display-message", "-p", "-t", "="+sess+":", "#{pane_current_path}")),
	)
	sum := vcs.Summary(workdir)
	prURL := shellutil.SanitizeHTTPURL(sum.PRURL)
	if prURL == "" {
		msg := fmt.Sprintf("No cached PR/MR URL for session '%s'.", sess)
		if os.Getenv("TMUX") != "" || os.Getenv("IDE_CLIENT") != "" {
			if cl := tc.ResolveActiveClient(""); cl != "" {
				tc.Runner.Run("display-message", "-c", cl, "-d", "2500", msg)
			} else {
				tc.Runner.Run("display-message", "-d", "2500", "-t", "="+sess+":", msg)
			}
		} else {
			_, _ = fmt.Fprintln(stderr, msg)
		}
		return 1
	}
	tc.DiscoverDisplayEnv(sess, false)
	if tc.OpenBrowserURL(prURL, sess) {
		return 0
	}
	return 1
}
