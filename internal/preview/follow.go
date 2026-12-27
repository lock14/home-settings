package preview

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/lock14/home-settings/internal/constants"
	"github.com/lock14/home-settings/internal/dock"
	"github.com/lock14/home-settings/internal/envpath"
	"github.com/lock14/home-settings/internal/fleet"
	"github.com/lock14/home-settings/internal/nvimrpc"
	"github.com/lock14/home-settings/internal/proc"
	"github.com/lock14/home-settings/internal/shellutil"
	"github.com/lock14/home-settings/internal/theme"
	"github.com/lock14/home-settings/internal/tmux"
	"github.com/lock14/home-settings/internal/vcs"
)

func buildSessionPreviewFrame(
	tc *tmux.Client,
	sess string,
	cache *previewCache,
	vcsInterval time.Duration,
	headerOnly bool,
) (string, bool) {
	rawSessions, paneRows, serverUp := fleet.QuerySnapshot(tc)
	if !serverUp {
		return "Session is no longer active.", true
	}
	var sessRaw *fleet.RawSession
	for i := range rawSessions {
		if rawSessions[i].Sess == sess {
			sessRaw = &rawSessions[i]
			break
		}
	}
	if sessRaw == nil {
		hasPane := false
		for _, pr := range paneRows {
			if pr.Sess == sess {
				hasPane = true
				break
			}
		}
		if !hasPane && !tc.SessionExists(sess) {
			return "Session is no longer active.", true
		}
		_, escNonIde := theme.LoadActivePalette()
		return escNonIde["BLUE"] + sess + escNonIde["RESET"], true
	}

	nowMono := time.Now()
	needVCS := cache == nil ||
		cache.lastVCSMono.IsZero() ||
		nowMono.Sub(cache.lastVCSMono) >= vcsInterval ||
		(sessRaw.Workdir != "" && sessRaw.Workdir != cache.workdir)

	entries := fleet.ClassifyWithOpts(tc, fleet.ClassifyOpts{
		IncludeGit:  needVCS,
		CurSess:     "",
		GitOnlySess: sess,
		RawSessions: rawSessions,
		PaneRows:    paneRows,
		HasSnapshot: true,
	})
	var entry *fleet.Entry
	for i := range entries {
		if entries[i].Sess == sess {
			entry = &entries[i]
			break
		}
	}
	_, esc := theme.LoadActivePalette()
	cRst := esc["RESET"]
	if entry == nil {
		if cache != nil {
			cache.lastState = ""
		}
		return esc["BLUE"] + sess + cRst, true
	}
	if cache != nil {
		cache.lastState = entry.State
	}

	var gitBranch, gitDetail string
	var gitDirty bool
	var peers []string
	switch {
	case cache == nil:
		gitBranch = entry.GitBranch
		gitDirty = entry.GitDirty
		gitDetail = entry.GitDetail
		peers = entry.WorktreePeers
	case needVCS:
		cache.workdir = entry.Workdir
		cache.gitBranch = entry.GitBranch
		cache.gitDirty = entry.GitDirty
		cache.gitDetail = entry.GitDetail
		cache.wtRoots = make(map[string]string, len(entries))
		cache.peerWorkdirs = make(map[string]string, len(entries))
		for _, e := range entries {
			cache.wtRoots[e.Sess] = e.WorktreeRoot
			cache.peerWorkdirs[e.Sess] = e.Workdir
		}
		cache.lastVCSMono = nowMono
		gitBranch = cache.gitBranch
		gitDirty = cache.gitDirty
		gitDetail = cache.gitDetail
		peers = entry.WorktreePeers
	default:
		curWD := entry.Workdir
		if curWD != cache.workdir {
			res := vcs.Summary(curWD)
			cache.workdir = curWD
			cache.gitBranch = res.BranchBadge
			cache.gitDirty = res.Dirty
			cache.gitDetail = res.Detail
			wtReal := res.WorktreeRoot
			if wtReal != "" {
				if rp, err := filepath.EvalSymlinks(wtReal); err == nil {
					wtReal = rp
				}
			}
			cache.wtRoots[sess] = wtReal
			cache.peerWorkdirs[sess] = curWD
			cache.lastVCSMono = nowMono
		}
		gitBranch = cache.gitBranch
		gitDirty = cache.gitDirty
		gitDetail = cache.gitDetail
		if myWT := cache.wtRoots[sess]; myWT != "" {
			for _, pe := range entries {
				if _, ok := cache.wtRoots[pe.Sess]; !ok || cache.peerWorkdirs[pe.Sess] != pe.Workdir {
					gd := vcs.LocateGitDirs(pe.Workdir)
					pWT := gd.WorktreeRoot
					if pWT != "" {
						if rp, err := filepath.EvalSymlinks(pWT); err == nil {
							pWT = rp
						}
					}
					cache.wtRoots[pe.Sess] = pWT
					cache.peerWorkdirs[pe.Sess] = pe.Workdir
				}
			}
			var sameWT []fleet.Entry
			hasWorking := false
			for _, pe := range entries {
				if cache.wtRoots[pe.Sess] == myWT {
					sameWT = append(sameWT, pe)
					if pe.State == "WORKING" {
						hasWorking = true
					}
				}
			}
			if len(sameWT) >= 2 && hasWorking {
				for _, pe := range sameWT {
					if pe.Sess != sess {
						peers = append(peers, pe.Sess)
					}
				}
			}
		}
	}

	quitErr := entry.QuitErr
	ideSock := entry.IdeSock
	if quitErr != "" {
		shouldCheckQuit := cache == nil ||
			quitErr != cache.lastRawQuitErr ||
			nowMono.Sub(cache.lastQuitMono) >= vcsInterval
		if shouldCheckQuit {
			if cache != nil {
				cache.lastRawQuitErr = quitErr
				cache.lastQuitMono = nowMono
			}
			if nvimrpc.ResolveNvimBin() != "" {
				ideSock = nvimrpc.EnsureSessionEditorSocket(tc, sess, ideSock, "")
				if ideSock != "" && envpath.IsLiveSocket(ideSock) && nvimrpc.ModifiedBufCount(ideSock) == 0 {
					tc.Runner.Run("set-option", "-q", "-u", "-t", "="+sess+":", "@ide_quit_err")
					quitErr = ""
					if cache != nil {
						cache.lastRawQuitErr = ""
					}
				}
			}
		}
	} else if cache != nil {
		cache.lastRawQuitErr = ""
	}

	outLines := FormatSessionPreviewHeader(*entry, esc, gitBranch, gitDirty, gitDetail, quitErr, peers)
	if headerOnly {
		return strings.Join(outLines, "\n"), false
	}

	previewCols, _ := strconv.Atoi(strings.TrimSpace(os.Getenv("FZF_PREVIEW_COLUMNS")))
	previewLines, _ := strconv.Atoi(strings.TrimSpace(os.Getenv("FZF_PREVIEW_LINES")))
	if previewCols < 0 {
		previewCols = 0
	}
	if previewLines < 0 {
		previewLines = 0
	}

	ruleW := 56
	if previewCols > 0 && previewCols < ruleW {
		ruleW = previewCols
	}
	outLines = append(outLines, esc["BASE01"]+strings.Repeat("─", ruleW)+cRst)

	capStart := "-40"
	if previewLines > 0 {
		n := previewLines + 20
		if n < 40 {
			n = 40
		}
		capStart = "-" + strconv.Itoa(n)
	}
	if entry.PreviewPane != "" {
		if rawCap, rc := tc.Runner.Run("capture-pane", "-e", "-p", "-S", capStart, "-t", entry.PreviewPane); rc == 0 {
			var capRawLines []string
			if rawCap != "" {
				for _, ln := range strings.Split(strings.TrimRight(rawCap, "\n"), "\n") {
					capRawLines = append(capRawLines, strings.TrimRight(ln, "\r"))
				}
			}
			tail := SelectPreviewTail(capRawLines, outLines, previewLines, previewCols, -1)
			if len(tail) > 0 {
				outLines = append(outLines, strings.Join(tail, "\n")+cRst)
			} else {
				outLines = append(outLines, esc["BASE01"]+"(Viewport is empty)"+cRst)
			}
			return strings.Join(outLines, "\n"), false
		}
	}
	outLines = append(outLines, esc["BASE01"]+"(No active pane in session)"+cRst)
	return strings.Join(outLines, "\n"), false
}

// WriteSlotTTYViewport captures previewPane and writes a deduplicated ANSI frame directly into slotTTY.
func WriteSlotTTYViewport(
	tc *tmux.Client,
	slotTTY string,
	slotW, slotH int,
	previewPane string,
	esc map[string]string,
	lastPayload string,
) string {
	if slotTTY == "" || slotW <= 0 || slotH <= 0 {
		return lastPayload
	}
	cRst := esc["RESET"]
	capN := slotH + 20
	if capN < 40 {
		capN = 40
	}
	capStart := "-" + strconv.Itoa(capN)
	var body string
	if previewPane != "" {
		if rawCap, rc := tc.Runner.Run("capture-pane", "-e", "-p", "-S", capStart, "-t", previewPane); rc == 0 {
			var capRawLines []string
			if rawCap != "" {
				for _, ln := range strings.Split(strings.TrimRight(rawCap, "\n"), "\n") {
					capRawLines = append(capRawLines, strings.TrimRight(ln, "\r"))
				}
			}
			tail := SelectPreviewTail(capRawLines, nil, slotH, slotW, 0)
			if len(tail) > 0 {
				body = strings.Join(tail, "\r\n") + cRst
			} else {
				body = esc["BASE01"] + "(Viewport is empty)" + cRst
			}
		} else {
			body = esc["BASE01"] + "(No active pane in session)" + cRst
		}
	} else {
		body = esc["BASE01"] + "(No active pane in session)" + cRst
	}
	if body == lastPayload {
		return lastPayload
	}
	payload := []byte("\x1b[?25l\x1b[H\x1b[2J" + body)
	fd, err := syscall.Open(slotTTY, syscall.O_WRONLY|syscall.O_NOCTTY|syscall.O_NONBLOCK|syscall.O_CLOEXEC, 0)
	if err != nil {
		return lastPayload
	}
	defer func() { _ = syscall.Close(fd) }()
	const maxEagainRetries = 10
	eagainRetries := 0
	for sent := 0; sent < len(payload); {
		n, werr := syscall.Write(fd, payload[sent:])
		if n > 0 {
			sent += n
			eagainRetries = 0
			continue
		}
		if errors.Is(werr, syscall.EAGAIN) || errors.Is(werr, syscall.EWOULDBLOCK) {
			eagainRetries++
			if eagainRetries > maxEagainRetries {
				return lastPayload
			}
			waitFDWritable(fd, 30*time.Millisecond)
			continue
		}
		return lastPayload
	}
	return body
}

// SyncSwitcherSlotPreview syncs @ide_sw_selected_sess/@ide_sw_label and streams read-only ANSI viewport into slotPane.
func SyncSwitcherSlotPreview(
	tc *tmux.Client,
	swSess, sess string,
	esc map[string]string,
	lastSlotPayload string,
) (bool, string) {
	if swSess == "" || !constants.IsSwitcherSessionName(swSess) {
		return false, lastSlotPayload
	}
	snapOut, rc := tc.Runner.Run(
		"display-message", "-p", "-t", "="+swSess+":",
		strings.Join([]string{
			"SW", "#{@ide_switcher}", "#{@ide_sw_mode}", "#{@ide_sw_docked_pane}",
			"#{@ide_sw_docked_sess}", "#{@ide_sw_slot_pane}", "#{@ide_sw_selected_sess}", "#{@ide_sw_label}",
		}, constants.TmuxSep),
		";",
		"display-message", "-p", "-t", "="+sess+":",
		strings.Join([]string{
			"SESS", "#{session_name}", "#{@ide_ai_pane}", "#{@ide_ai_cli}",
			"#{@ide_ai_parked}", "#{@ide_ai_state}", "#{@ide_ai_attn}",
		}, constants.TmuxSep),
		";",
		"list-panes", "-a", "-F",
		strings.Join([]string{
			"PANE", "#{pane_id}", "#{session_name}", "#{window_id}", "#{pane_active}",
			"#{window_zoomed_flag}", "#{@ide_role}", "#{@ide_sw_docked_by}", "#{@ide_sw_placeholder}",
			"#{pane_tty}", "#{pane_width}", "#{pane_height}", "#{window_name}", "#{pane_current_command}",
		}, constants.TmuxSep),
	)
	if rc != 0 || snapOut == "" {
		return false, lastSlotPayload
	}

	swPfx := "SW" + constants.TmuxSep
	sessPfx := "SESS" + constants.TmuxSep
	panePfx := "PANE" + constants.TmuxSep
	var swParts, sessParts []string
	panesByID := make(map[string]dock.PaneInfo)
	paneCmdByID := make(map[string]string)
	sessPanes := make(map[string][]dock.SessPaneBrief)
	type slotGeom struct {
		tty string
		w   int
		h   int
		ph  string
	}
	slotGeoms := make(map[string]slotGeom)
	firstVisPane, activeVisPane := "", ""

	for _, ln := range strings.Split(snapOut, "\n") {
		ln = strings.TrimRight(ln, "\r")
		switch {
		case strings.HasPrefix(ln, swPfx):
			swParts = shellutil.SplitPadTrim(ln[len(swPfx):], constants.TmuxSep, 7)
		case strings.HasPrefix(ln, sessPfx):
			sessParts = shellutil.SplitPadTrim(ln[len(sessPfx):], constants.TmuxSep, 6)
		case strings.HasPrefix(ln, panePfx):
			pc := shellutil.SplitPadTrim(ln[len(panePfx):], constants.TmuxSep, 13)
			pid := pc[0]
			if pid == "" {
				continue
			}
			panesByID[pid] = dock.PaneInfo{
				Sess: pc[1], WinID: pc[2], PaneActive: pc[3], WinZoomed: pc[4],
				Role: pc[5], DockedBy: pc[6], Placeholder: pc[7],
			}
			paneCmdByID[pid] = pc[12]
			sessPanes[pc[1]] = append(
				sessPanes[pc[1]],
				dock.SessPaneBrief{PaneID: pid, Role: pc[5], Placeholder: pc[7]},
			)
			pw, _ := strconv.Atoi(pc[9])
			ph, _ := strconv.Atoi(pc[10])
			slotGeoms[pid] = slotGeom{tty: pc[8], w: pw, h: ph, ph: pc[7]}
			if pc[1] == sess && pc[7] != "1" && !strings.HasPrefix(pc[11], "_ide_park_") {
				if firstVisPane == "" {
					firstVisPane = pid
				}
				if pc[3] == "1" {
					activeVisPane = pid
				}
			}
		}
	}

	if len(swParts) < 7 || swParts[0] != "1" {
		return false, lastSlotPayload
	}
	swMode, dockedP, dockedS := swParts[1], swParts[2], swParts[3]
	slotP, curSelS, curLabel := swParts[4], swParts[5], swParts[6]
	if swMode == "new" {
		return true, lastSlotPayload
	}

	if dockedP != "" {
		_, dockedExists := panesByID[dockedP]
		if !dockedExists || (dockedS != "" && dockedS != sess) {
			dock.UndockSwitcherSession(tc, swSess)
			slotP = strings.TrimSpace(tc.Out("show-options", "-qv", "-t", "="+swSess+":", "@ide_sw_slot_pane"))
			dockedP, dockedS = "", ""
			lastSlotPayload = ""
		}
	}

	if len(sessParts) < 6 || sessParts[0] != sess {
		return true, lastSlotPayload
	}
	recAI, aiCLIRaw, rawAIState, rawAIAttn := sessParts[1], sessParts[2], sessParts[4], sessParts[5]
	aiCLI := aiCLIRaw
	if aiCLI == "" {
		aiCLI = "agy"
	}
	candAI, healedAI := dock.SelectDockableAIPane(sess, recAI, panesByID, sessPanes)
	busyOther := false
	if recAI != "" {
		if info, ok := panesByID[recAI]; ok && constants.IsSwitcherSessionName(info.Sess) && info.Sess != swSess {
			busyOther = true
		}
	}
	effAIPane := candAI
	if effAIPane == "" {
		if _, ok := paneCmdByID[recAI]; ok {
			effAIPane = recAI
		}
	}
	aiCmd := paneCmdByID[effAIPane]
	stateBadge := fleet.MapRawAIStateBadge(rawAIState, rawAIAttn)
	if stateBadge == "" && effAIPane != "" && proc.IsBareShellCmd(aiCmd) {
		stateBadge = "SHELL"
	}
	label := fleet.FormatSwitcherPaneLabel(sess, aiCLI, stateBadge)
	if busyOther {
		label = sess + " · (in other switcher)"
	}

	var optCmds []string
	appendOpt := func(args ...string) {
		if len(optCmds) > 0 {
			optCmds = append(optCmds, ";")
		}
		optCmds = append(optCmds, args...)
	}
	if healedAI && candAI != "" {
		appendOpt("set-option", "-q", "-t", "="+sess+":", "@ide_ai_pane", candAI)
		appendOpt("set-environment", "-t", "="+sess, "IDE_AI_PANE", candAI)
	}
	if curSelS != sess {
		appendOpt("set-option", "-q", "-t", "="+swSess+":", "@ide_sw_selected_sess", sess)
	}
	if curLabel != label {
		appendOpt("set-option", "-q", "-t", "="+swSess+":", "@ide_sw_label", label)
	}
	if len(optCmds) > 0 {
		tc.Runner.Run(optCmds...)
	}

	if dockedP != "" && dockedS == sess {
		return true, lastSlotPayload
	}
	if slotP == "" {
		return true, lastSlotPayload
	}
	sg, hasSG := slotGeoms[slotP]
	if !hasSG {
		sInfo := tc.Out("display-message", "-p", "-t", slotP,
			strings.Join([]string{
				"#{pane_tty}", "#{pane_width}", "#{pane_height}", "#{@ide_sw_placeholder}",
			}, constants.TmuxSep))
		if !strings.Contains(sInfo, constants.TmuxSep) {
			return true, lastSlotPayload
		}
		sp := shellutil.SplitPadTrim(sInfo, constants.TmuxSep, 4)
		pw, _ := strconv.Atoi(sp[1])
		ph, _ := strconv.Atoi(sp[2])
		sg = slotGeom{tty: sp[0], w: pw, h: ph, ph: sp[3]}
	}
	if sg.ph != "1" || sg.tty == "" || sg.w <= 0 || sg.h <= 0 {
		return true, lastSlotPayload
	}
	if esc == nil {
		_, esc = theme.LoadActivePalette()
	}
	previewPane := candAI
	if previewPane == "" && recAI != "" {
		if info, ok := panesByID[recAI]; ok && (info.Sess == sess || info.Sess == swSess) {
			previewPane = recAI
		}
	}
	if previewPane == "" {
		if activeVisPane != "" {
			previewPane = activeVisPane
		} else {
			previewPane = firstVisPane
		}
	}
	newPayload := WriteSlotTTYViewport(tc, sg.tty, sg.w, sg.h, previewPane, esc, lastSlotPayload)
	return true, newPayload
}

func writeAllFD(fd int, payload string) error {
	data := []byte(payload)
	for sent := 0; sent < len(data); {
		n, err := syscall.Write(fd, data[sent:])
		if n > 0 {
			sent += n
			continue
		}
		if err != nil {
			if errors.Is(err, syscall.EINTR) {
				continue
			}
			return err
		}
		break
	}
	return nil
}

// RenderSessionPreview renders ANSI metadata and viewport preview for targetArg (one-shot or --follow).
func RenderSessionPreview(tc *tmux.Client, targetArg string, follow bool, interval float64, maxFrames int) int {
	swSess := strings.TrimSpace(os.Getenv("IDE_SWITCHER_SESSION"))
	seededPath := strings.TrimSpace(os.Getenv("IDE_PREVIEW_SEEDED"))
	_ = os.Unsetenv("IDE_PREVIEW_SEEDED")
	whileWorkingOnly := strings.TrimSpace(os.Getenv("IDE_PREVIEW_WHILE_WORKING")) == "1"
	_ = os.Unsetenv("IDE_PREVIEW_WHILE_WORKING")

	hasSwName := swSess != "" && constants.IsSwitcherSessionName(swSess)
	sess := strings.TrimSpace(targetArg)
	if sess == "" {
		if hasSwName && tc.SessionExists(swSess) {
			dock.UndockSwitcherSession(tc, swSess)
		}
		_, _ = fmt.Fprintln(os.Stdout, "Session is no longer active.")
		return 0
	}

	inSwitcher := hasSwName
	outFD := int(os.Stdout.Fd())
	if !follow {
		if inSwitcher {
			inSwitcher, _ = SyncSwitcherSlotPreview(tc, swSess, sess, nil, "")
		}
		frame, _ := buildSessionPreviewFrame(tc, sess, nil, 1600*time.Millisecond, inSwitcher)
		_ = writeAllFD(outFD, frame+"\n")
		return 0
	}

	var seededFrame *string
	stepS := ResolvePreviewInterval(interval)
	stepDur := time.Duration(stepS * float64(time.Second))
	vcsSec := stepS * 8.0
	if vcsSec < 0.25 {
		vcsSec = 0.25
	}
	if vcsSec > 2.0 {
		vcsSec = 2.0
	}
	vcsInterval := time.Duration(vcsSec * float64(time.Second))
	cache := newPreviewCache()

	if seededPath != "" {
		seedFresh := false
		if st, err := os.Stat(seededPath); err == nil {
			seedFresh = time.Since(st.ModTime()) <= 1500*time.Millisecond
			if seedFresh {
				if raw, err := os.ReadFile(seededPath); err == nil {
					s := strings.TrimRight(string(raw), "\r\n")
					seededFrame = &s
				}
			}
		}
		_ = os.Remove(seededPath)
		seedBase := strings.TrimSuffix(seededPath, ".1")
		metaPath := seedBase + ".meta.json"
		if st, err := os.Stat(metaPath); err == nil && !st.IsDir() {
			if seedFresh && seededFrame != nil {
				if rawMeta, err := os.ReadFile(metaPath); err == nil {
					var mdata struct {
						State        string            `json:"state"`
						Workdir      string            `json:"workdir"`
						GitBranch    string            `json:"git_branch"`
						GitDirty     bool              `json:"git_dirty"`
						GitDetail    string            `json:"git_detail"`
						WTRoots      map[string]string `json:"wt_roots"`
						PeerWorkdirs map[string]string `json:"peer_workdirs"`
					}
					if json.Unmarshal(rawMeta, &mdata) == nil {
						cache.lastState = mdata.State
						cache.workdir = mdata.Workdir
						if mdata.GitBranch != "" {
							cache.gitBranch = mdata.GitBranch
						}
						cache.gitDirty = mdata.GitDirty
						if mdata.GitDetail != "" {
							cache.gitDetail = mdata.GitDetail
						}
						if mdata.WTRoots != nil {
							cache.wtRoots = mdata.WTRoots
						}
						if mdata.PeerWorkdirs != nil {
							cache.peerWorkdirs = mdata.PeerWorkdirs
						}
						cache.lastVCSMono = time.Now()
					}
				}
			}
			_ = os.Remove(metaPath)
		}
	}

	initialPPID := entryPPID
	if initialPPID <= 1 {
		initialPPID = os.Getppid()
	}

	sigCh := make(chan os.Signal, 2)
	signal.Notify(sigCh, syscall.SIGTERM, syscall.SIGINT, syscall.SIGHUP, syscall.SIGPIPE)
	defer signal.Stop(sigCh)
	stopRequested := false
	checkStop := func() bool {
		if stopRequested {
			return true
		}
		select {
		case <-sigCh:
			stopRequested = true
			return true
		default:
			return false
		}
	}

	watcher := NewPipeHangupWatcher(outFD, true)
	defer watcher.Close()

	previewCancelled := func() bool {
		if checkStop() || watcher.IsClosed() {
			return true
		}
		if initialPPID > 1 && os.Getppid() != initialPPID {
			return true
		}
		return false
	}

	lastSlotPayload := ""
	if inSwitcher && seededFrame == nil && !previewCancelled() {
		inSwitcher, lastSlotPayload = SyncSwitcherSlotPreview(tc, swSess, sess, nil, "")
	}

	clearSeq := "\x1b[2J"
	if st, err := os.Stdout.Stat(); err == nil && st.Mode()&os.ModeCharDevice != 0 {
		clearSeq = "\x1b[H\x1b[2J"
	}

	var lastFrame *string
	emitted := 0
	skipFirstBuild := false
	if seededFrame != nil {
		lastFrame = seededFrame
		emitted = 1
		skipFirstBuild = true
	}

	for !checkStop() && !watcher.closed {
		if initialPPID > 1 && os.Getppid() != initialPPID {
			break
		}
		shouldStop := false
		if skipFirstBuild {
			skipFirstBuild = false
			shouldStop = whileWorkingOnly && cache.lastState != "" && cache.lastState != "WORKING"
		} else {
			if inSwitcher {
				inSwitcher, lastSlotPayload = SyncSwitcherSlotPreview(tc, swSess, sess, nil, lastSlotPayload)
			}
			var frame string
			frame, shouldStop = buildSessionPreviewFrame(tc, sess, cache, vcsInterval, inSwitcher)
			if whileWorkingOnly && cache.lastState != "WORKING" {
				shouldStop = true
			}
			if lastFrame == nil {
				if err := writeAllFD(outFD, frame+"\n"); err != nil {
					break
				}
				fCopy := frame
				lastFrame = &fCopy
				emitted++
			} else if frame != *lastFrame {
				if err := writeAllFD(outFD, clearSeq+frame+"\n"); err != nil {
					break
				}
				fCopy := frame
				lastFrame = &fCopy
				emitted++
			}
		}
		if shouldStop || checkStop() || (maxFrames > 0 && emitted >= maxFrames) {
			break
		}
		deadline := time.Now().Add(stepDur)
		pipeClosed := false
		for !checkStop() {
			rem := time.Until(deadline)
			if rem <= 0 {
				break
			}
			if initialPPID > 1 && os.Getppid() != initialPPID {
				pipeClosed = true
				break
			}
			slice := 50 * time.Millisecond
			if rem < slice {
				slice = rem
			}
			if watcher.WaitClosed(slice) {
				pipeClosed = true
				break
			}
		}
		if pipeClosed {
			break
		}
	}
	return 0
}
