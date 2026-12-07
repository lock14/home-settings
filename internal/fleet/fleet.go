// Package fleet implements the 5-tier urgency-sorted IDE session classifier,
// goroutine-parallel VCS/hook enrichment, and tabular/JSON/plain fleet output.
package fleet

import (
	"fmt"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/lock14/home-settings/internal/constants"
	"github.com/lock14/home-settings/internal/proc"
	"github.com/lock14/home-settings/internal/tmux"
	"github.com/lock14/home-settings/internal/vcs"
)

// SessionFmtFields defines the 19 tmux session format fields queried by fleet snapshots.
var SessionFmtFields = []string{
	"#{session_name}",
	"#{session_activity}",
	"#{session_last_attached}",
	"#{session_attached}",
	"#{@ide_session}",
	"#{@ide_socket}",
	"#{@ide_main_win}",
	"#{@ide_ai_pane}",
	"#{@ide_editor_pane}",
	"#{@ide_ai_cli}",
	"#{@ide_workdir}",
	"#{@ide_initial_root}",
	"#{@ide_ai_state}",
	"#{@ide_ai_attn}",
	"#{@ide_ai_attn_ts}",
	"#{@ide_ai_state_ts}",
	"#{@ide_ai_parked}",
	"#{@ide_ai_msg}",
	"#{@ide_quit_err}",
}

// PaneFmtFields defines the 13 tmux pane format fields queried by fleet snapshots.
var PaneFmtFields = []string{
	"#{session_name}",
	"#{window_id}",
	"#{window_name}",
	"#{pane_id}",
	"#{pane_pid}",
	"#{pane_active}",
	"#{window_active}",
	"#{window_zoomed_flag}",
	"#{@ide_role}",
	"#{pane_current_path}",
	"#{pane_current_command}",
	"#{window_activity}",
	"#{@ide_sw_placeholder}",
}

var (
	sessionFmtFields = SessionFmtFields
	paneFmtFields    = PaneFmtFields
)

// RawSession holds parsed tmux session metadata.
type RawSession struct {
	Sess         string
	Activity     string
	LastAttached string
	Attached     string
	IdeSess      string
	IdeSock      string
	IdeWin       string
	AIPane       string
	EdPane       string
	AICLI        string
	Workdir      string
	InitRoot     string
	AIState      string
	AIAttn       string
	AIAttnTS     string
	AIStateTS    string
	AIParked     string
	AIMsg        string
	QuitErr      string
}

// PaneRow holds parsed tmux pane metadata.
type PaneRow struct {
	Sess        string
	WinID       string
	WinName     string
	PaneID      string
	PanePID     string
	PaneActive  string
	WinActive   string
	WinZoomed   string
	Role        string
	Path        string
	Cmd         string
	WinActivity string
	SwPlacehold string
}

// Entry represents a classified IDE session ready for JSON, plain, or TUI display.
type Entry struct {
	Sess           string   `json:"session"`
	AICLI          string   `json:"agent"`
	State          string   `json:"state"`
	StateLabel     string   `json:"state_label"`
	StateTS        float64  `json:"state_ts"`
	NeedsAttn      bool     `json:"needs_attention"`
	AttnTS         float64  `json:"attention_ts"`
	AIMsg          string   `json:"message"`
	Workdir        string   `json:"workdir"`
	GitBranch      string   `json:"git_branch"`
	GitDirty       bool     `json:"git_dirty"`
	GitDetail      string   `json:"git_detail"`
	GitPRURL       string   `json:"git_pr_url"`
	WorktreeRoot   string   `json:"worktree_root"`
	WorktreePeers  []string `json:"worktree_peers"`
	ActiveRole     string   `json:"active_role"`
	Attached       bool     `json:"attached"`
	IsCurrent      bool     `json:"is_current"`
	QuitErr        string   `json:"quit_error"`
	InitRoot       string   `json:"-"`
	ShortPath      string   `json:"-"`
	IdeSock        string   `json:"-"`
	PreviewPane    string   `json:"-"`
	Activity       int64    `json:"-"`
	LastAttached   int64    `json:"-"`
	WindowActivity int64    `json:"-"`
}

// FormatElapsedAge formats elapsed seconds as compact Xs, Xm, Xh, or Xd.
func FormatElapsedAge(stateTS, now float64) string {
	if stateTS <= 0 {
		return ""
	}
	delta := int64(now - stateTS)
	if delta < 0 {
		delta = 0
	}
	switch {
	case delta < 60:
		return fmt.Sprintf("%ds", delta)
	case delta < 3600:
		return fmt.Sprintf("%dm", delta/60)
	case delta < 86400:
		return fmt.Sprintf("%dh", delta/3600)
	default:
		return fmt.Sprintf("%dd", delta/86400)
	}
}

// FormatAttnSummary formats @ide_attn_summary ("<oldest>" or "<oldest> +<N>").
func FormatAttnSummary(entries []Entry) string {
	type attnItem struct {
		tier int
		ts   float64
		sess string
	}
	var items []attnItem
	for _, e := range entries {
		if !e.NeedsAttn {
			continue
		}
		tier := 1
		if e.State == "ATTN" {
			tier = 0
		}
		items = append(items, attnItem{tier: tier, ts: e.AttnTS, sess: e.Sess})
	}
	if len(items) == 0 {
		return ""
	}
	sort.Slice(items, func(i, j int) bool {
		if items[i].tier != items[j].tier {
			return items[i].tier < items[j].tier
		}
		if items[i].ts != items[j].ts {
			return items[i].ts < items[j].ts
		}
		return items[i].sess < items[j].sess
	})
	if len(items) == 1 {
		return items[0].sess
	}
	return fmt.Sprintf("%s +%d", items[0].sess, len(items)-1)
}

// QuerySnapshot fetches sessions and panes in one tmux IPC round-trip.
func QuerySnapshot(tc *tmux.Client) ([]RawSession, []PaneRow, bool) {
	sessFmt := "SESS" + constants.TmuxSep + strings.Join(sessionFmtFields, constants.TmuxSep)
	paneFmt := "PANE" + constants.TmuxSep + strings.Join(paneFmtFields, constants.TmuxSep)
	out, rc := tc.Runner.Run("list-sessions", "-F", sessFmt, ";", "list-panes", "-a", "-F", paneFmt)
	if rc != 0 {
		return nil, nil, false
	}
	if out == "" {
		return nil, nil, true
	}
	sessPfx := "SESS" + constants.TmuxSep
	panePfx := "PANE" + constants.TmuxSep
	var sessions []RawSession
	var panes []PaneRow
	for _, ln := range strings.Split(out, "\n") {
		ln = strings.TrimRight(ln, "\r")
		if strings.HasPrefix(ln, sessPfx) {
			cols := padCols(strings.Split(ln[len(sessPfx):], constants.TmuxSep), 19)
			if !tmux.IsIdeSessionMeta(cols[0], cols[4], cols[5], cols[6]) {
				continue
			}
			aiCLI := cols[9]
			if aiCLI == "" {
				aiCLI = "agy"
			}
			wd := cols[10]
			if wd == "" {
				wd = cols[11]
			}
			initRoot := cols[11]
			if initRoot == "" {
				initRoot = cols[10]
			}
			sessions = append(sessions, RawSession{
				Sess: cols[0], Activity: cols[1], LastAttached: cols[2], Attached: cols[3],
				IdeSess: cols[4], IdeSock: cols[5], IdeWin: cols[6], AIPane: cols[7], EdPane: cols[8],
				AICLI: aiCLI, Workdir: wd, InitRoot: initRoot, AIState: cols[12], AIAttn: cols[13],
				AIAttnTS: cols[14], AIStateTS: cols[15], AIParked: cols[16], AIMsg: cols[17], QuitErr: cols[18],
			})
		} else if strings.HasPrefix(ln, panePfx) {
			cols := padCols(strings.Split(ln[len(panePfx):], constants.TmuxSep), 13)
			panes = append(panes, PaneRow{
				Sess: cols[0], WinID: cols[1], WinName: cols[2], PaneID: cols[3],
				PanePID: cols[4], PaneActive: cols[5], WinActive: cols[6], WinZoomed: cols[7],
				Role: cols[8], Path: cols[9], Cmd: cols[10], WinActivity: cols[11], SwPlacehold: cols[12],
			})
		}
	}
	return sessions, panes, true
}

// ParseRawSessionCols validates and parses a 19-column tmux session format row.
func ParseRawSessionCols(cols []string) (RawSession, bool) {
	c := padCols(cols, 19)
	if !tmux.IsIdeSessionMeta(c[0], c[4], c[5], c[6]) {
		return RawSession{}, false
	}
	return parseRawSession(c), true
}

// ParsePaneRowCols parses a 13-column tmux pane format row.
func ParsePaneRowCols(cols []string) PaneRow {
	c := padCols(cols, 13)
	return PaneRow{
		Sess: c[0], WinID: c[1], WinName: c[2], PaneID: c[3],
		PanePID: c[4], PaneActive: c[5], WinActive: c[6], WinZoomed: c[7],
		Role: c[8], Path: c[9], Cmd: c[10], WinActivity: c[11], SwPlacehold: c[12],
	}
}

// ListIdeSessionsWithServerStatus returns active IDE session names and whether the tmux server responded.
func ListIdeSessionsWithServerStatus(tc *tmux.Client) ([]string, bool) {
	out, rc := tc.Runner.Run("list-sessions", "-F", strings.Join([]string{
		"#{session_name}", "#{@ide_session}", "#{@ide_socket}", "#{@ide_main_win}",
	}, constants.TmuxSep))
	if rc != 0 {
		return nil, false
	}
	var names []string
	for _, ln := range strings.Split(out, "\n") {
		if !strings.Contains(ln, constants.TmuxSep) {
			continue
		}
		c := padCols(strings.Split(ln, constants.TmuxSep), 4)
		if tmux.IsIdeSessionMeta(c[0], c[1], c[2], c[3]) {
			names = append(names, c[0])
		}
	}
	return names, true
}

// ClassifyOpts parameterizes ClassifyWithOpts.
type ClassifyOpts struct {
	IncludeGit        bool
	CurSess           string
	GitOnlySess       string
	RawSessions       []RawSession
	PaneRows          []PaneRow
	HasSnapshot       bool
	FocusedSessions   map[string]bool
	NowTS             float64
	AlivePIDsOverride map[int]bool
}

// Classify queries tmux and classifies all active IDE sessions in 5-tier urgency order.
func Classify(tc *tmux.Client, includeGit bool, curSess string) []Entry {
	return ClassifyWithOpts(tc, ClassifyOpts{IncludeGit: includeGit, CurSess: curSess})
}

// ClassifyWithOpts classifies IDE sessions using optional pre-fetched snapshots,
// single-session Git scoping (GitOnlySess), and pre-queried FocusedSessions.
func ClassifyWithOpts(tc *tmux.Client, opts ClassifyOpts) []Entry {
	rawSessions := opts.RawSessions
	panes := opts.PaneRows
	if !opts.HasSnapshot && rawSessions == nil {
		var up bool
		rawSessions, panes, up = QuerySnapshot(tc)
		if !up || len(rawSessions) == 0 {
			return []Entry{}
		}
	}
	if len(rawSessions) == 0 {
		return []Entry{}
	}
	nowTS := opts.NowTS
	if nowTS <= 0 {
		nowTS = float64(time.Now().Unix())
	}
	return classifyInternal(
		tc, rawSessions, panes, opts.IncludeGit, opts.CurSess,
		opts.GitOnlySess, opts.FocusedSessions, nowTS, opts.AlivePIDsOverride,
	)
}

// PopulateGit populates git_*, WorktreeRoot, and WorktreePeers across entries in place concurrently.
func PopulateGit(entries []Entry) {
	if len(entries) == 0 {
		return
	}
	wdToIdxs := make(map[string][]int)
	var uniqueWDs []string
	for i := range entries {
		wd := entries[i].Workdir
		if _, seen := wdToIdxs[wd]; !seen {
			uniqueWDs = append(uniqueWDs, wd)
		}
		wdToIdxs[wd] = append(wdToIdxs[wd], i)
	}
	gitByWD := make(map[string]vcs.SummaryResult, len(uniqueWDs))
	if len(uniqueWDs) == 1 {
		gitByWD[uniqueWDs[0]] = vcs.Summary(uniqueWDs[0])
	} else {
		var mu sync.Mutex
		var wg sync.WaitGroup
		sem := make(chan struct{}, 8)
		for _, wd := range uniqueWDs {
			wg.Add(1)
			go func(dir string) {
				defer wg.Done()
				sem <- struct{}{}
				res := vcs.Summary(dir)
				<-sem
				mu.Lock()
				gitByWD[dir] = res
				mu.Unlock()
			}(wd)
		}
		wg.Wait()
	}
	byWT := make(map[string][]int)
	for wd, idxs := range wdToIdxs {
		gRes := gitByWD[wd]
		wtReal := gRes.WorktreeRoot
		if wtReal != "" {
			if rp, err := filepath.EvalSymlinks(wtReal); err == nil {
				wtReal = rp
			}
		}
		for _, i := range idxs {
			entries[i].GitBranch = gRes.BranchBadge
			entries[i].GitDirty = gRes.Dirty
			entries[i].GitDetail = gRes.Detail
			entries[i].GitPRURL = gRes.PRURL
			entries[i].WorktreeRoot = wtReal
			entries[i].WorktreePeers = []string{}
			if wtReal != "" {
				byWT[wtReal] = append(byWT[wtReal], i)
			}
		}
	}
	for _, idxs := range byWT {
		if len(idxs) < 2 {
			continue
		}
		hasWorking := false
		for _, i := range idxs {
			if entries[i].State == "WORKING" {
				hasWorking = true
				break
			}
		}
		if !hasWorking {
			continue
		}
		for _, i := range idxs {
			peers := make([]string, 0, len(idxs)-1)
			for _, j := range idxs {
				if i != j {
					peers = append(peers, entries[j].Sess)
				}
			}
			entries[i].WorktreePeers = peers
		}
	}
}

// BuildAIStateOptionCmds builds chained tmux set-option args for the 5 @ide_ai_* lifecycle options.
func BuildAIStateOptionCmds(sess, state, attn, attnTS, stateTS, msg string) []string {
	target := "=" + sess + ":"
	if attn == "" {
		attn = "0"
	}
	return []string{
		"set-option", "-q", "-t", target, "@ide_ai_state", state,
		";",
		"set-option", "-q", "-t", target, "@ide_ai_attn", attn,
		";",
		"set-option", "-q", "-t", target, "@ide_ai_attn_ts", attnTS,
		";",
		"set-option", "-q", "-t", target, "@ide_ai_state_ts", stateTS,
		";",
		"set-option", "-q", "-t", target, "@ide_ai_msg", msg,
	}
}

// ClassifyFromSnapshot classifies pre-fetched session and pane snapshots (unit-testable).
func ClassifyFromSnapshot(
	tc *tmux.Client,
	rawSessions []RawSession,
	panes []PaneRow,
	includeGit bool,
	curSess string,
	nowTS float64,
	alivePIDsOverride map[int]bool,
) []Entry {
	return classifyInternal(tc, rawSessions, panes, includeGit, curSess, "", nil, nowTS, alivePIDsOverride)
}

func classifyInternal(
	tc *tmux.Client,
	rawSessions []RawSession,
	panes []PaneRow,
	includeGit bool,
	curSess string,
	gitOnlySess string,
	focusedSessions map[string]bool,
	nowTS float64,
	alivePIDsOverride map[int]bool,
) []Entry {
	panesBySess := make(map[string][]PaneRow)
	panesByID := make(map[string]PaneRow)
	for _, p := range panes {
		panesBySess[p.Sess] = append(panesBySess[p.Sess], p)
		if p.PaneID != "" {
			panesByID[p.PaneID] = p
		}
	}

	previewPane := make(map[string]string, len(rawSessions))
	activeRole := make(map[string]string, len(rawSessions))
	fallbackDir := make(map[string]string, len(rawSessions))
	aiPID := make(map[string]int, len(rawSessions))
	aiCmd := make(map[string]string, len(rawSessions))
	edPID := make(map[string]int, len(rawSessions))
	edCmd := make(map[string]string, len(rawSessions))
	winAct := make(map[string]int64, len(rawSessions))
	aiWinFocused := make(map[string]bool, len(rawSessions))
	aiSwFocused := make(map[string]string, len(rawSessions))
	pidSet := make(map[int]bool)

	for _, item := range rawSessions {
		sess := item.Sess
		spanes := panesBySess[sess]
		var aiPIDStr, aiCmdStr, edPIDStr, edCmdStr, visAI, actVis, firstVis, role, fbDir string
		var maxWin int64
		var winFocused bool
		for _, p := range spanes {
			if item.AIPane != "" && p.PaneID == item.AIPane && aiPIDStr == "" {
				aiPIDStr, aiCmdStr = p.PanePID, p.Cmd
			}
			if item.EdPane != "" && p.PaneID == item.EdPane && edPIDStr == "" {
				edPIDStr, edCmdStr = p.PanePID, p.Cmd
			}
			if ts, err := strconv.ParseInt(p.WinActivity, 10, 64); err == nil && ts > maxWin {
				maxWin = ts
			}
			if strings.HasPrefix(p.WinName, "_ide_park_") {
				continue
			}
			if p.SwPlacehold == "1" {
				if p.WinActive == "1" && p.PaneActive == "1" {
					role = "ai"
				}
				continue
			}
			if firstVis == "" {
				firstVis = p.PaneID
			}
			if fbDir == "" && p.Path != "" {
				fbDir = p.Path
			}
			if p.WinActive == "1" && p.PaneActive == "1" {
				actVis = p.PaneID
				if p.Role != "" {
					role = p.Role
				} else {
					role = "shell"
				}
				if (item.IdeWin == "" || p.WinID == item.IdeWin) &&
					(p.PaneID == item.AIPane || p.Role == "ai") &&
					!(p.WinZoomed == "1" && p.Role != "ai") {
					winFocused = true
				}
			}
			if item.AIPane != "" && p.PaneID == item.AIPane {
				visAI = p.PaneID
			}
		}
		if item.AIPane != "" && aiPIDStr == "" {
			if dp, ok := panesByID[item.AIPane]; ok && constants.IsSwitcherSessionName(dp.Sess) {
				aiPIDStr, aiCmdStr = dp.PanePID, dp.Cmd
				if fbDir == "" && dp.Path != "" {
					fbDir = dp.Path
				}
				if item.AIParked != "1" {
					visAI = item.AIPane
				}
				if dp.WinActive == "1" && dp.PaneActive == "1" && !(dp.WinZoomed == "1" && dp.Role != "ai") {
					aiSwFocused[sess] = dp.Sess
				}
			}
		}
		if aiPIDStr == "" {
			for _, p := range spanes {
				if p.Role == "ai" {
					aiPIDStr, aiCmdStr = p.PanePID, p.Cmd
					break
				}
			}
		}
		if edPIDStr == "" {
			for _, p := range spanes {
				if p.Role == "editor" {
					edPIDStr, edCmdStr = p.PanePID, p.Cmd
					break
				}
			}
		}
		if visAI == "" {
			for _, p := range spanes {
				if !strings.HasPrefix(p.WinName, "_ide_park_") && p.Role == "ai" {
					visAI = p.PaneID
					break
				}
			}
		}
		previewPane[sess] = firstNonEmpty(visAI, actVis, firstVis)
		activeRole[sess] = firstNonEmpty(role, "ai")
		fallbackDir[sess] = fbDir
		winAct[sess] = maxWin
		aiWinFocused[sess] = winFocused
		if n, err := strconv.Atoi(strings.TrimSpace(aiPIDStr)); err == nil && n > 0 {
			aiPID[sess] = n
			aiCmd[sess] = strings.TrimSpace(aiCmdStr)
			pidSet[n] = true
		}
		if n, err := strconv.Atoi(strings.TrimSpace(edPIDStr)); err == nil && n > 0 {
			edPID[sess] = n
			edCmd[sess] = strings.TrimSpace(edCmdStr)
			pidSet[n] = true
		}
	}

	alivePIDs := alivePIDsOverride
	if alivePIDs == nil {
		alivePIDs = proc.PIDsWithChildren(pidSet)
	}

	gitBySess := make(map[string]vcs.SummaryResult)
	if includeGit {
		wdToSessions := make(map[string][]string)
		var uniqueWDs []string
		for _, item := range rawSessions {
			wd := firstNonEmpty(item.Workdir, fallbackDir[item.Sess])
			if gitOnlySess == "" || item.Sess == gitOnlySess {
				if _, seen := wdToSessions[wd]; !seen {
					uniqueWDs = append(uniqueWDs, wd)
				}
				wdToSessions[wd] = append(wdToSessions[wd], item.Sess)
			} else {
				gd := vcs.LocateGitDirs(wd)
				gitBySess[item.Sess] = vcs.SummaryResult{BranchBadge: "-", Detail: "-", WorktreeRoot: gd.WorktreeRoot}
			}
		}
		if len(uniqueWDs) == 1 {
			res0 := vcs.Summary(uniqueWDs[0])
			for _, sn := range wdToSessions[uniqueWDs[0]] {
				gitBySess[sn] = res0
			}
		} else if len(uniqueWDs) > 1 {
			var mu sync.Mutex
			var wg sync.WaitGroup
			sem := make(chan struct{}, 16)
			for _, wd := range uniqueWDs {
				wg.Add(1)
				go func(dir string) {
					defer wg.Done()
					sem <- struct{}{}
					res := vcs.Summary(dir)
					<-sem
					mu.Lock()
					for _, sn := range wdToSessions[dir] {
						gitBySess[sn] = res
					}
					mu.Unlock()
				}(wd)
			}
			wg.Wait()
		}
	}

	hasFocusedClient := func(targetS string) bool {
		if focusedSessions != nil {
			return focusedSessions[targetS]
		}
		return tc != nil && tc.SessionHasFocusedClient(targetS)
	}

	var staleCleanupCmds []string
	appendCleanup := func(cmds ...string) {
		if len(staleCleanupCmds) > 0 {
			staleCleanupCmds = append(staleCleanupCmds, ";")
		}
		staleCleanupCmds = append(staleCleanupCmds, cmds...)
	}

	entries := make([]Entry, 0, len(rawSessions))
	for _, item := range rawSessions {
		sess := item.Sess
		wd := firstNonEmpty(item.Workdir, fallbackDir[sess])
		gRes := vcs.SummaryResult{BranchBadge: "-", Detail: "-"}
		if includeGit {
			if r, ok := gitBySess[sess]; ok {
				gRes = r
			}
		}
		sessAct, _ := strconv.ParseInt(item.Activity, 10, 64)
		lastAtt, _ := strconv.ParseInt(item.LastAttached, 10, 64)
		wAct := winAct[sess]
		actTS := maxInt64(sessAct, maxInt64(lastAtt, wAct))

		aPID := aiPID[sess]
		hasChild := aPID > 0 && (alivePIDs[aPID] || !proc.IsBareShellCmd(aiCmd[sess]))
		rawState := strings.ToLower(strings.TrimSpace(item.AIState))
		rawAttn := strings.TrimSpace(item.AIAttn)
		rawAttnTS := strings.TrimSpace(item.AIAttnTS)
		rawStateTS := strings.TrimSpace(item.AIStateTS)
		aiMsg := strings.TrimSpace(item.AIMsg)
		quitErr := strings.TrimSpace(item.QuitErr)
		ideSock := strings.TrimSpace(item.IdeSock)
		if quitErr != "" {
			ePID := edPID[sess]
			edAlive := ePID > 0 && (alivePIDs[ePID] || !proc.IsBareShellCmd(edCmd[sess]))
			if !(ideSock != "" && constants.IsLiveSocket(ideSock)) && !edAlive {
				appendCleanup("set-option", "-q", "-u", "-t", "="+sess+":", "@ide_quit_err")
				quitErr = ""
			}
		}

		var state, stateLabel string
		var needsAttn bool
		var attnTS, stateTS float64

		if !hasChild {
			state = "SHELL"
			stateLabel = "SHELL"
			aiMsg = ""
			if rawState != "" || (rawAttn != "" && rawAttn != "0") ||
				rawAttnTS != "" || rawStateTS != "" || strings.TrimSpace(item.AIMsg) != "" {
				appendCleanup(BuildAIStateOptionCmds(sess, "", "0", "", "", "")...)
			}
		} else {
			if rawState == "done" && rawAttn == "1" {
				directFocused := item.Attached != "" && item.Attached != "0" &&
					item.AIParked != "1" && aiWinFocused[sess] && hasFocusedClient(sess)
				focused := directFocused || (aiSwFocused[sess] != "" && hasFocusedClient(aiSwFocused[sess]))
				if focused {
					rawState = "idle"
					rawAttn = "0"
					rawAttnTS = ""
					rawStateTS = strconv.FormatInt(int64(nowTS), 10)
					aiMsg = ""
					appendCleanup(BuildAIStateOptionCmds(sess, "idle", "0", "", rawStateTS, "")...)
				}
			}
			needsAttn = rawAttn == "1"
			if needsAttn {
				attnTS = parseTS(rawAttnTS, float64(actTS))
			}
			switch {
			case rawState == "approval" || (needsAttn && rawState != "done"):
				state = "ATTN"
			case rawState == "quota":
				state = "QUOTA"
			case rawState == "running":
				state = "WORKING"
			case rawState == "done":
				state = "DONE"
			case rawState == "idle":
				state = "IDLE"
			default:
				state = "-"
			}
			stateTS = parseTS(rawStateTS, 0)
			if stateTS <= 0 && (state == "ATTN" || state == "DONE") && rawAttnTS != "" {
				stateTS = parseTS(rawAttnTS, 0)
			}
			hasTimedState := state == "ATTN" || state == "QUOTA" ||
				state == "WORKING" || state == "DONE" || state == "IDLE"
			if hasTimedState && stateTS > 0 {
				stateLabel = state + " " + FormatElapsedAge(stateTS, nowTS)
			} else {
				stateLabel = state
			}
		}

		wtReal := gRes.WorktreeRoot
		if wtReal != "" {
			if rp, err := filepath.EvalSymlinks(wtReal); err == nil {
				wtReal = rp
			}
		}
		entries = append(entries, Entry{
			Sess:           sess,
			AICLI:          firstNonEmpty(item.AICLI, "agy"),
			State:          state,
			StateLabel:     stateLabel,
			StateTS:        stateTS,
			NeedsAttn:      needsAttn,
			AttnTS:         attnTS,
			AIMsg:          aiMsg,
			QuitErr:        quitErr,
			IdeSock:        ideSock,
			Workdir:        wd,
			InitRoot:       item.InitRoot,
			ShortPath:      constants.ShortenHome(wd),
			GitBranch:      gRes.BranchBadge,
			GitDirty:       gRes.Dirty,
			GitDetail:      gRes.Detail,
			GitPRURL:       gRes.PRURL,
			WorktreeRoot:   wtReal,
			WorktreePeers:  []string{},
			PreviewPane:    previewPane[sess],
			ActiveRole:     activeRole[sess],
			Attached:       item.Attached != "" && item.Attached != "0",
			Activity:       actTS,
			LastAttached:   lastAtt,
			WindowActivity: wAct,
			IsCurrent:      sess == curSess,
		})
	}

	sort.SliceStable(entries, func(i, j int) bool {
		return compareEntries(entries[i], entries[j]) < 0
	})

	if includeGit {
		byWT := make(map[string][]int)
		for idx, e := range entries {
			if e.WorktreeRoot != "" {
				byWT[e.WorktreeRoot] = append(byWT[e.WorktreeRoot], idx)
			}
		}
		for _, idxs := range byWT {
			if len(idxs) < 2 {
				continue
			}
			hasWorking := false
			for _, i := range idxs {
				if entries[i].State == "WORKING" {
					hasWorking = true
					break
				}
			}
			if !hasWorking {
				continue
			}
			for _, i := range idxs {
				peers := make([]string, 0, len(idxs)-1)
				for _, j := range idxs {
					if i != j {
						peers = append(peers, entries[j].Sess)
					}
				}
				entries[i].WorktreePeers = peers
			}
		}
	}

	if len(staleCleanupCmds) > 0 && tc != nil {
		activeCnt := 0
		for _, e := range entries {
			if e.State == "WORKING" {
				activeCnt++
			}
		}
		appendCleanup(
			"set-option", "-gq", "@ide_fleet_count", strconv.Itoa(len(entries)),
			";",
			"set-option", "-gq", "@ide_fleet_active", strconv.Itoa(activeCnt),
			";",
			"set-option", "-gq", "@ide_attn_summary", FormatAttnSummary(entries),
			";",
			"refresh-client", "-S",
		)
		tc.Runner.Run(staleCleanupCmds...)
	}

	return entries
}
