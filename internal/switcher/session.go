package switcher

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/lock14/home-settings/internal/constants"
	"github.com/lock14/home-settings/internal/dock"
	"github.com/lock14/home-settings/internal/fleet"
	"github.com/lock14/home-settings/internal/keymap"
	"github.com/lock14/home-settings/internal/keys"
	"github.com/lock14/home-settings/internal/layout"
	"github.com/lock14/home-settings/internal/preview"
	"github.com/lock14/home-settings/internal/theme"
	"github.com/lock14/home-settings/internal/tmux"
)

func fifoReaderAlive(wfd int) bool {
	w := preview.NewPipeHangupWatcher(wfd, false)
	defer w.Close()
	return !w.IsClosed()
}

// RunSwitcherOpts parameterizes RunInteractiveSwitcherSession.
type RunSwitcherOpts struct {
	OriginSess    string
	CurSess       string
	IdeSelf       string
	FzfBin        string
	ForwardAICLI  bool
	Snap          *OuterSwitcherSnapshot
	ClientName    string
	LayoutMode    string
	AICLI         string
	AICLIFromFlag bool
}

// RunInteractiveSwitcherSession spawns the two-pane ai-sw-* switcher session and attaches.
// Returns (exitCode, handled).
func RunInteractiveSwitcherSession(tc *tmux.Client, o RunSwitcherOpts) (int, bool) {
	loaded := o.Snap.TmuxConfLoaded
	loadedVer := o.Snap.TmuxConfVer
	tc.EnsureServerTmuxConf(tmux.EnsureConfOpts{
		AlreadyLoaded: &loaded,
		LoadedVer:     &loadedVer,
	})
	hexMap, esc := theme.LoadActivePalette()
	fzfEnv := theme.BuildFzfEnv(hexMap, func() string {
		if constants.WhichExecutable("tmux") == "" {
			return ""
		}
		return tc.Out("show-environment", "-g", "FZF_DEFAULT_OPTS")
	})
	supportsModernBinds := FzfSupportsResizeBind(o.FzfBin, nil)

	entries := fleet.ClassifyWithOpts(tc, fleet.ClassifyOpts{
		IncludeGit:      false,
		CurSess:         o.CurSess,
		RawSessions:     o.Snap.RawIdeSessions,
		PaneRows:        o.Snap.PaneRows,
		HasSnapshot:     true,
		FocusedSessions: o.Snap.FocusedSessions,
	})
	if len(entries) == 0 {
		return 0, false
	}

	sockPath := o.Snap.SockPath
	popWArg, popHArg := "90%", "85%"
	var swCols, swRows int
	if o.ClientName != "" {
		if o.Snap.ClientW > 0 && o.Snap.ClientH > 0 {
			popW := int(float64(o.Snap.ClientW) * 0.90)
			if minW := min(82, o.Snap.ClientW); popW < minW {
				popW = minW
			}
			if popW > o.Snap.ClientW {
				popW = o.Snap.ClientW
			}
			popH := int(float64(o.Snap.ClientH) * 0.85)
			if minH := min(22, o.Snap.ClientH); popH < minH {
				popH = minH
			}
			if popH > o.Snap.ClientH {
				popH = o.Snap.ClientH
			}
			swCols = max(20, popW-2)
			swRows = max(10, popH-2)
			popWArg = strconv.Itoa(popW)
			popHArg = strconv.Itoa(popH)
		} else {
			swCols = 142 // int(160*0.90) - 2
			swRows = 38  // int(48*0.85) - 2
		}
	} else {
		tw, th := keys.TerminalSize()
		if tw <= 0 {
			tw = 160
		}
		if th <= 0 {
			th = 48
		}
		swCols = max(40, tw)
		swRows = max(16, th)
	}
	if swCols < SideBySideMinCols {
		return 0, false
	}

	rtDir := "/tmp"
	if rtRaw := strings.TrimSpace(os.Getenv("XDG_RUNTIME_DIR")); rtRaw != "" {
		if st, err := os.Stat(rtRaw); err == nil && st.IsDir() {
			rtDir = rtRaw
		}
	}
	swTmpDir, err := os.MkdirTemp(rtDir, fmt.Sprintf("ide-sw-res-%d-", os.Getpid()))
	if err != nil {
		return 0, false
	}
	resFile := filepath.Join(swTmpDir, "result.json")
	inFile := filepath.Join(swTmpDir, "rows.tsv")
	outFile := filepath.Join(swTmpDir, "fzf.out")
	rcFile := filepath.Join(swTmpDir, "fzf.rc")
	seedFile := filepath.Join(swTmpDir, "seed.ans")
	seedMetaFile := seedFile + ".meta.json"
	loadedFile := filepath.Join(swTmpDir, "rows.loaded")
	runSh := filepath.Join(swTmpDir, "run_fzf.sh")

	swSess := fmt.Sprintf("ai-sw-%d-%d", os.Getpid(), time.Now().UnixMilli()%1000000)

	initialEntry := &entries[0]
	initialTop := initialEntry.Sess
	var initMeta *fleet.RawSession
	for i := range o.Snap.RawIdeSessions {
		if o.Snap.RawIdeSessions[i].Sess == initialTop {
			initMeta = &o.Snap.RawIdeSessions[i]
			break
		}
	}
	targetPane := ""
	healedAI := false
	initLabel := ""
	if initMeta != nil {
		recAI0 := initMeta.AIPane
		busyInitLabel := ""
		if recAI0 != "" {
			if info, ok := o.Snap.PaneDockMap[recAI0]; ok &&
				constants.IsSwitcherSessionName(info.Sess) && info.Sess != swSess {
				busyInitLabel = initialTop + " · (in other switcher)"
			}
		}
		targetPane, healedAI = dock.SelectDockableAIPane(initialTop, recAI0, o.Snap.PaneDockMap, o.Snap.SessPanes)
		initAICLI := constants.FirstNonEmpty(initMeta.AICLI, "AI")
		if busyInitLabel != "" {
			initLabel = busyInitLabel
		} else {
			initLabel = fleet.FormatSwitcherPaneLabel(initialTop, initAICLI, initialEntry.State)
		}
	}

	seededSess := ""
	if initialTop != "" && initialEntry.QuitErr == "" {
		seededSess = initialTop
	}
	leftPaneW := max(36, swCols-int(float64(swCols)*0.56)-1)
	seedFileArg := ""
	if seededSess != "" {
		seedFileArg = seedFile
	}
	fzfArgs := BuildSessionsFzfArgs(SessionsFzfOpts{
		FzfBin:              o.FzfBin,
		IdeSelf:             o.IdeSelf,
		CurSess:             o.CurSess,
		HexMap:              hexMap,
		SupportsModernBinds: supportsModernBinds,
		SwSess:              swSess,
		PaneH:               max(1, swRows-1),
		PaneW:               leftPaneW,
		SeedSess:            seededSess,
		SeedFile:            seedFileArg,
		SwTmpDir:            swTmpDir,
	})

	envFlags := []string{
		"-e", "IDE_IN_POPUP=1",
		"-e", "IDE_SWITCHER_SESSION=" + swSess,
		"-e", "IDE_SWITCHER_RESULT=" + resFile,
		"-e", fmt.Sprintf("IDE_SESSIONS_PANE_W=%d", leftPaneW),
	}
	if o.ClientName != "" {
		envFlags = append(envFlags, "-e", "IDE_CLIENT="+o.ClientName)
	}
	fwdVars := append([]string{"HOME", "PATH", "XDG_RUNTIME_DIR", "TMUX_TMPDIR"}, popupForwardEnvVars...)
	if o.ForwardAICLI {
		fwdVars = append(fwdVars, "IDE_AI_CLI")
	}
	for _, k := range fwdVars {
		if v := os.Getenv(k); v != "" {
			envFlags = append(envFlags, "-e", k+"="+v)
		}
	}

	selfQ := constants.ShellQuote(o.IdeSelf)
	swQ := constants.ShellQuote(swSess)
	altNParts := []string{selfQ, "switch"}
	if o.LayoutMode == "2pane" {
		altNParts = append(altNParts, "--2pane")
	}
	if o.AICLIFromFlag && o.AICLI != "" {
		altNParts = append(altNParts, "--agent", constants.ShellQuote(o.AICLI))
	}
	if o.CurSess != "" {
		altNParts = append(altNParts, constants.ShellQuote(o.CurSess))
	}
	altNCmd := strings.Join(altNParts, " ")
	quotedFzf := make([]string, len(fzfArgs))
	for i, a := range fzfArgs {
		quotedFzf[i] = constants.ShellQuote(a)
	}
	fzfCmdStr := strings.Join(quotedFzf, " ")
	fzfDefOptsQ := constants.ShellQuote(fzfEnv["FZF_DEFAULT_OPTS"])
	inQ := constants.ShellQuote(inFile)
	outQ := constants.ShellQuote(outFile)
	rcQ := constants.ShellQuote(rcFile)
	seedRmQ := fmt.Sprintf(
		"%s %s %s",
		constants.ShellQuote(seedFile),
		constants.ShellQuote(seedFile+".1"),
		constants.ShellQuote(seedMetaFile),
	)

	nf := constants.UseNerdFonts()
	swIco, aiIco := "", ""
	if nf {
		swIco, aiIco = " ", "󰚩 "
	}
	ptr := "▸"
	if keymap.IsASCIIUI() {
		ptr = ">"
	}
	sActH, sInactH, liveFullH, liveShortH, prevFullH := keymap.SwitcherPaneBorderHints(keymap.UIHintSep())
	aiShortH := "(" + strings.TrimPrefix(strings.SplitN(sActH, ":", 2)[0], "(") + ")"
	borderFmt := fmt.Sprintf(
		"#{?#{==:#{@ide_sw_role},list},"+
			"#{?#{==:#{@ide_sw_mode},new},"+
			"#[fg=%s#,nobold]%s %s#[fg=%s#,nobold]"+
			"#{?#{!=:#{@ide_sw_new_title},},#{@ide_sw_new_title},New Workspace}"+
			"#{?#{&&:#{e|>=:#{pane_width},48},#{!=:#{@ide_sw_hint},}}, #[fg=%s#,nobold]#{@ide_sw_hint} , },"+
			"#{?pane_active,#[fg=%s#,nobold]%s %s#[fg=%s#,nobold]Sessions "+
			"#[fg=%s#,nobold]#{?#{e|>=:#{pane_width},44},%s ,},"+
			"#[fg=%s#,nobold]  %sSessions #{?#{e|>=:#{pane_width},40},%s ,}}},"+
			"#{?pane_active,#[fg=%s#,nobold]%s %s#[fg=%s#,nobold]"+
			"#{?#{!=:#{@ide_sw_label},},#{@ide_sw_label},AI} #[fg=%s#,nobold][LIVE] "+
			"#[fg=%s#,nobold]#{?#{e|>=:#{pane_width},64},%s ,%s },"+
			"#[fg=%s#,nobold]  %s#{?#{!=:#{@ide_sw_label},},#{@ide_sw_label},(no session)} "+
			"#[fg=%s#,nobold][PREVIEW] #{?#{e|>=:#{pane_width},64},%s ,%s }}}",
		hexMap["BLUE"], ptr, swIco, hexMap["BASE1"], hexMap["BASE01"],
		hexMap["BLUE"], ptr, swIco, hexMap["BASE1"], hexMap["BASE01"], sActH,
		hexMap["BASE01"], swIco, sInactH,
		hexMap["CYAN"], ptr, aiIco, hexMap["BASE1"], hexMap["GREEN"], hexMap["BASE01"], liveFullH, liveShortH,
		hexMap["BASE0"], aiIco, hexMap["BASE01"], prevFullH, aiShortH,
	)

	cancelCh := make(chan struct{})
	var cancelOnce sync.Once
	cancelAll := func() { cancelOnce.Do(func() { close(cancelCh) }) }
	isCancelled := func() bool {
		select {
		case <-cancelCh:
			return true
		default:
			return false
		}
	}

	dockDecidedCh := make(chan struct{})
	var dockOnce sync.Once
	signalDockDecided := func() { dockOnce.Do(func() { close(dockDecidedCh) }) }

	var seedMu sync.Mutex
	seedAllowed := seededSess != ""
	var feederWG sync.WaitGroup
	var cleanupOnce sync.Once

	writeSeedArtifacts := func() {
		seedMu.Lock()
		allowed := seedAllowed
		seedMu.Unlock()
		if seededSess == "" || !allowed {
			return
		}
		seedLines := preview.FormatSessionPreviewHeader(
			*initialEntry, esc,
			initialEntry.GitBranch, initialEntry.GitDirty, initialEntry.GitDetail,
			"", initialEntry.WorktreePeers,
		)
		wtRoots := make(map[string]string, len(entries))
		peerWDs := make(map[string]string, len(entries))
		for _, e := range entries {
			wtRoots[e.Sess] = e.WorktreeRoot
			peerWDs[e.Sess] = e.Workdir
		}
		metaPayload, err := json.Marshal(map[string]any{
			"state":         initialEntry.State,
			"workdir":       initialEntry.Workdir,
			"git_branch":    initialEntry.GitBranch,
			"git_dirty":     initialEntry.GitDirty,
			"git_detail":    initialEntry.GitDetail,
			"wt_roots":      wtRoots,
			"peer_workdirs": peerWDs,
		})
		if err == nil {
			tmpMeta := seedMetaFile + ".tmp"
			if os.WriteFile(tmpMeta, metaPayload, 0o600) == nil {
				_ = os.Rename(tmpMeta, seedMetaFile)
			}
		}
		tmpSeed := seedFile + ".tmp"
		if os.WriteFile(tmpSeed, []byte(strings.Join(seedLines, "\n")+"\n"), 0o600) == nil {
			_ = os.Rename(tmpSeed, seedFile)
		}
	}

	feedFifoRows := func() {
		defer feederWG.Done()
		gitDone := make(chan struct{})
		go func() {
			defer close(gitDone)
			fleet.PopulateGit(entries)
		}()

		deadline := time.Now().Add(5 * time.Second)
		wfd := -1
		for !isCancelled() && time.Now().Before(deadline) {
			fd, oerr := syscall.Open(inFile, syscall.O_WRONLY|syscall.O_NONBLOCK|syscall.O_CLOEXEC, 0)
			if oerr == nil {
				wfd = fd
				break
			}
			if errors.Is(oerr, syscall.ENXIO) {
				time.Sleep(3 * time.Millisecond)
				continue
			}
			return
		}
		if wfd < 0 {
			return
		}
		completedFeed := false
		defer func() {
			_ = syscall.Close(wfd)
			if completedFeed {
				if f, cerr := os.OpenFile(loadedFile, os.O_CREATE|os.O_WRONLY, 0o600); cerr == nil {
					_ = f.Close()
				}
			}
		}()

		select {
		case <-gitDone:
		case <-cancelCh:
			return
		}
		select {
		case <-dockDecidedCh:
		case <-cancelCh:
			return
		case <-time.After(1 * time.Second):
		}
		if isCancelled() || !fifoReaderAlive(wfd) {
			return
		}
		writeSeedArtifacts()
		rowsList := preview.FormatFleetSessionsLines(entries, esc, leftPaneW)
		var payload []byte
		if len(rowsList) > 0 {
			payload = []byte(strings.Join(rowsList, "\n") + "\n")
		}
		sent := 0
		for sent < len(payload) && !isCancelled() {
			n, werr := syscall.Write(wfd, payload[sent:])
			if n > 0 {
				sent += n
				continue
			}
			if errors.Is(werr, syscall.EAGAIN) || errors.Is(werr, syscall.EWOULDBLOCK) {
				time.Sleep(5 * time.Millisecond)
				continue
			}
			break
		}
		completedFeed = sent == len(payload) && !isCancelled()
	}

	cleanupSwState := func() {
		cleanupOnce.Do(func() {
			cancelAll()
			doneWait := make(chan struct{})
			go func() {
				feederWG.Wait()
				close(doneWait)
			}()
			select {
			case <-doneWait:
			case <-time.After(600 * time.Millisecond):
			}
			dock.CleanupSwitcherSession(tc, swSess)
			_ = os.RemoveAll(swTmpDir)
		})
	}
	sigCh := make(chan os.Signal, 4)
	signal.Notify(sigCh, syscall.SIGTERM, syscall.SIGINT, syscall.SIGHUP)
	var pendingSig os.Signal
	consumeSig := func() os.Signal {
		if pendingSig != nil {
			return pendingSig
		}
		select {
		case s := <-sigCh:
			pendingSig = s
		default:
		}
		return pendingSig
	}
	defer func() {
		consumeSig()
		cleanupSwState()
		signal.Stop(sigCh)
		if sig, ok := pendingSig.(syscall.Signal); ok {
			_ = syscall.Kill(os.Getpid(), sig)
		}
	}()

	useFifo := syscall.Mkfifo(inFile, 0o600) == nil
	if useFifo {
		feederWG.Add(1)
		go feedFifoRows()
	} else {
		fleet.PopulateGit(entries)
		writeSeedArtifacts()
		initialRows := preview.FormatFleetSessionsLines(entries, esc, leftPaneW)
		if len(initialRows) == 0 {
			return 0, false
		}
		if os.WriteFile(inFile, []byte(strings.Join(initialRows, "\n")+"\n"), 0o600) != nil {
			return 0, false
		}
		_ = os.WriteFile(loadedFile, nil, 0o600)
	}

	scriptBody := fmt.Sprintf(
		"#!/bin/sh\n"+
			"export FZF_DEFAULT_OPTS=%s\n"+
			"SHELL=/bin/sh %s < %s > %s\n"+
			"rc=$?\n"+
			"first_ln=\"\"\n"+
			"sec_ln=\"\"\n"+
			"{ IFS= read -r first_ln || true; IFS= read -r sec_ln || true; } < %s\n"+
			"if [ \"$rc\" -le 1 ] && [ \"$first_ln\" = \"%s\" ]; then\n"+
			"  rm -f %s 2>/dev/null || true\n"+
			"  IDE_SW_START_ALT_N=1 exec %s\n"+
			"elif [ \"$rc\" -le 1 ] && [ \"$first_ln\" = \"%s\" ]; then\n"+
			"  rm -f %s 2>/dev/null || true\n"+
			"  IDE_SW_START_ALT_O=1 exec %s\n"+
			"elif [ \"$rc\" -le 1 ] && [ \"$first_ln\" = \"%s\" ]; then\n"+
			"  rm -f %s 2>/dev/null || true\n"+
			"  sel_s=\"${sec_ln%%\t*}\"\n"+
			"  if [ -n \"$sel_s\" ]; then\n"+
			"    IDE_SW_START_ALT_R=\"$sel_s\" exec %s\n"+
			"  fi\n"+
			"  exec %s\n"+
			"fi\n"+
			"printf '%%s\\n' \"$rc\" > %s\n"+
			"tmux set-option -q -t \"=%s:\" @ide_sw_done 1 \\; detach-client -s \"=%s\" >/dev/null 2>&1 || true\n"+
			"printf '\\033[?25l'\n"+
			"trap \"exit 0\" INT TERM HUP\n"+
			"exec sleep 60\n",
		fzfDefOptsQ, fzfCmdStr, inQ, outQ, outQ,
		keymap.DirPickerFlipNewKey, seedRmQ, altNCmd,
		keymap.CreateWSFlipOpenKey, seedRmQ, altNCmd,
		keymap.AgentModalKey, seedRmQ, altNCmd, altNCmd,
		rcQ, swSess, swSess,
	)
	if os.WriteFile(runSh, []byte(scriptBody), 0o700) != nil {
		return 0, false
	}

	focusCond := "#{&&:#{!=:#{@ide_sw_done},1},#{&&:#{!=:#{@ide_sw_mode},new}," +
		"#{||:#{!=:#{pane_id},#{@ide_sw_fzf_pane}},#{==:#{@ide_sw_visited_ai},1},#{!=:#{@ide_sw_docked_pane},}}}}"
	deadDockCond := "#{&&:#{!=:#{@ide_sw_done},1},#{&&:#{!=:#{@ide_sw_mode},new}," +
		"#{&&:#{!=:#{@ide_sw_docked_pane},},#{==:#{window_panes},1}}}}"
	focusSh := strings.ReplaceAll(fmt.Sprintf("%s _internal switcher-op focus %s || true", selfQ, swQ), "#", "##")
	focusRun := "run-shell -b " + tmuxDquote(focusSh)
	focusHook := fmt.Sprintf("if-shell -F %s %s", tmuxDquote(focusCond), tmuxDquote(focusRun))
	deadDockHook := fmt.Sprintf("if-shell -F %s %s", tmuxDquote(deadDockCond), tmuxDquote(focusRun))
	cleanupSh := strings.ReplaceAll(fmt.Sprintf(
		"sleep 0.15; tmux has-session -t %s 2>/dev/null && exec %s _internal switcher-op cleanup %s || true",
		constants.ShellQuote("="+swSess), selfQ, swQ,
	), "#", "##")
	cleanupHook := "run-shell -b " + tmuxDquote(cleanupSh)

	slotTTY, slotW, slotH := "", 0, 0
	initOK := false
	func() {
		defer signalDockDecided()
		lockSig := dock.WithSwitcherLockDefer(swSess, sockPath, func(hasSignal func() bool) {
			if hasSignal() || consumeSig() != nil {
				return
			}
			borderStyle := fmt.Sprintf("fg=%s,bg=%s", hexMap["BASE01"], hexMap["BASE03"])
			initCmd := []string{
				"new-session", "-d", "-P", "-F", "#{pane_id}::#{window_id}",
				"-s", swSess, "-n", "sessions", "-x", strconv.Itoa(swCols), "-y", strconv.Itoa(swRows),
			}
			initCmd = append(initCmd, envFlags...)
			initCmd = append(initCmd,
				"/bin/sh "+constants.ShellQuote(runSh), ";",
				"set-option", "-q", "-t", "="+swSess+":", "status", "off", ";",
				"set-option", "-w", "-t", "="+swSess+":sessions", "automatic-rename", "off", ";",
				"set-option", "-w", "-t", "="+swSess+":sessions", "allow-rename", "off", ";",
				"set-option", "-w", "-t", "="+swSess+":sessions", "pane-border-status", "top", ";",
				"set-option", "-w", "-t", "="+swSess+":sessions", "pane-border-style", borderStyle, ";",
				"set-option", "-w", "-t", "="+swSess+":sessions", "pane-active-border-style", borderStyle, ";",
				"set-option", "-w", "-t", "="+swSess+":sessions", "pane-border-format", borderFmt, ";",
				"split-window", "-d", "-h", "-P", "-F", "#{pane_id}::#{pane_tty}::#{pane_width}::#{pane_height}",
				"-t", "="+swSess+":sessions", "-l", "56%", dock.SwitcherPlaceholderCmd(), ";",
				"set-option", "-q", "-t", "="+swSess+":", "@ide_switcher", "1", ";",
				"set-option", "-q", "-t", "="+swSess+":", "@ide_sw_owner_pid", strconv.Itoa(os.Getpid()), ";",
				"set-option", "-q", "-t", "="+swSess+":", "@ide_sw_client", o.ClientName, ";",
				"set-option", "-q", "-t", "="+swSess+":", "@ide_sw_origin",
				constants.FirstNonEmpty(o.OriginSess, o.CurSess), ";",
				"set-option", "-q", "-t", "="+swSess+":", "@ide_sw_result_file", resFile, ";",
				"set-option", "-q", "-t", "="+swSess+":", "@ide_sw_mode", "sessions", ";",
				"set-option", "-q", "-t", "="+swSess+":", "@ide_sw_visited_ai", "0", ";",
				"set-hook", "-t", "="+swSess+":", "client-attached",
				"if-shell -F '#{==:#{@ide_sw_done},1}' 'detach-client'", ";",
				"set-hook", "-t", "="+swSess+":", "client-detached", cleanupHook,
			)
			initOut := tc.Out(initCmd...)
			var initLines []string
			for _, ln := range strings.Split(initOut, "\n") {
				if s := strings.TrimSpace(ln); s != "" {
					initLines = append(initLines, s)
				}
			}
			if len(initLines) < 2 {
				seedMu.Lock()
				seedAllowed = false
				seedMu.Unlock()
				return
			}
			fzfPane, swWin, _ := strings.Cut(initLines[0], "::")
			fzfPane, swWin = strings.TrimSpace(fzfPane), strings.TrimSpace(swWin)
			slotParts := constants.SplitPadTrim(initLines[1], "::", 4)
			slotPane := slotParts[0]
			slotTTY = slotParts[1]
			slotW, _ = strconv.Atoi(slotParts[2])
			slotH, _ = strconv.Atoi(slotParts[3])
			if fzfPane == "" || swWin == "" || slotPane == "" {
				seedMu.Lock()
				seedAllowed = false
				seedMu.Unlock()
				return
			}

			wireCmds := []string{
				"set-option", "-p", "-q", "-t", fzfPane, "@ide_sw_role", "list", ";",
				"set-option", "-p", "-q", "-t", slotPane, "@ide_sw_placeholder", "1", ";",
				"set-option", "-q", "-t", "=" + swSess + ":", "@ide_sw_fzf_pane", fzfPane, ";",
				"set-option", "-q", "-t", "=" + swSess + ":", "@ide_sw_slot_pane", slotPane, ";",
				"set-option", "-q", "-t", "=" + swSess + ":", "@ide_sw_selected_sess", initialTop, ";",
				"set-option", "-q", "-t", "=" + swSess + ":", "@ide_sw_label", initLabel, ";",
				"set-hook", "-w", "-t", swWin, "pane-focus-in", focusHook, ";",
				"set-hook", "-w", "-t", swWin, "window-layout-changed", deadDockHook,
			}
			if healedAI && targetPane != "" && initialTop != "" {
				wireCmds = append(wireCmds, ";",
					"set-option", "-q", "-t", "="+initialTop+":", "@ide_ai_pane", targetPane, ";",
					"set-environment", "-t", "="+initialTop, "IDE_AI_PANE", targetPane,
				)
			}
			tc.Runner.Run(wireCmds...)
			initOK = true
		})
		if lockSig != nil && pendingSig == nil {
			pendingSig = lockSig
		}
		if initOK && consumeSig() == nil && slotTTY != "" && slotW > 0 && slotH > 0 {
			initPrevPane := constants.FirstNonEmpty(targetPane, initialEntry.PreviewPane)
			preview.WriteSlotTTYViewport(tc, slotTTY, slotW, slotH, initPrevPane, esc, "")
		}
	}()
	if !initOK || consumeSig() != nil {
		return 0, false
	}

	popRC := 0
	if o.ClientName != "" {
		sockPart := ""
		if sockPath != "" {
			sockPart = "-S " + constants.ShellQuote(sockPath) + " "
		}
		attachSh := fmt.Sprintf("TMUX= exec tmux %sattach-session -t %s", sockPart, constants.ShellQuote("="+swSess))
		attachCmd := "/bin/sh -c " + constants.ShellQuote(attachSh)
		_, popRC = tc.Runner.Run("display-popup", "-c", o.ClientName, "-E", "-w", popWArg, "-h", popHArg, attachCmd)
	} else {
		attArgs := []string{}
		if sockPath != "" {
			attArgs = append(attArgs, "-S", sockPath)
		}
		attArgs = append(attArgs, "attach-session", "-t", "="+swSess)
		cmd := exec.Command("tmux", attArgs...)
		cmd.Stdin = os.Stdin
		cmd.Stdout = os.Stdout
		cmd.Stderr = os.Stderr
		var envClean []string
		for _, kv := range os.Environ() {
			if strings.HasPrefix(kv, "TMUX=") {
				continue
			}
			envClean = append(envClean, kv)
		}
		envClean = append(envClean, "TMUX=")
		cmd.Env = envClean
		if err := cmd.Run(); err != nil {
			var ee *exec.ExitError
			if errors.As(err, &ee) {
				popRC = ee.ExitCode()
			} else {
				popRC = 1
			}
		}
	}

	resObj, hasRes := constants.ReadSwitcherResult(resFile)
	if !hasRes && (popRC == 0 || popRC == 130) {
		if rawRCBytes, rerr := os.ReadFile(rcFile); rerr == nil {
			rawRCStr := strings.TrimSpace(string(rawRCBytes))
			fzfRC := 130
			if v, perr := strconv.Atoi(rawRCStr); perr == nil {
				fzfRC = v
			}
			rawOutBytes, _ := os.ReadFile(outFile)
			if pressedK, selLn, ok := ParseFzfSessionOutput(fzfRC, string(rawOutBytes)); ok {
				pickedS, _, _ := strings.Cut(selLn, "\t")
				pickedS = strings.TrimSpace(pickedS)
				if pickedS != "" {
					resObj = &constants.SwitcherResult{Action: "switch", Target: pickedS, Pressed: pressedK}
				} else {
					resObj = &constants.SwitcherResult{Action: "none"}
				}
			} else {
				resObj = &constants.SwitcherResult{Action: "none"}
			}
			hasRes = true
		}
	}

	cleanupSwState()

	if !hasRes || resObj == nil {
		if popRC == 0 || popRC == 130 {
			return 0, true
		}
		stIn, errIn := os.Stdin.Stat()
		isTTY := errIn == nil && stIn.Mode()&os.ModeCharDevice != 0
		if o.ClientName != "" && !isTTY {
			return popRC, true
		}
		return 0, false
	}

	if resObj.Action == "launch" && resObj.Target != "" {
		effLayout := constants.FirstNonEmpty(resObj.Layout, o.LayoutMode)
		effAgent := constants.FirstNonEmpty(resObj.Agent, o.AICLI)
		effFromFlag := resObj.Agent != "" || o.AICLIFromFlag
		return LaunchPickedWorkspace(
			tc, resObj.Target, o.IdeSelf, constants.FirstNonEmpty(o.OriginSess, o.CurSess),
			effLayout, effAgent, effFromFlag, false, sockPath,
		), true
	}
	if resObj.Action == "switch" && resObj.Target != "" && tc.SessionExists(resObj.Target) {
		if jumpMode := keymap.PaneJumpModeForKey(resObj.Pressed); jumpMode != "" {
			layout.ToggleMainPane(tc, jumpMode, resObj.Target, false, false, os.Stderr)
		}
		if os.Getenv("TMUX") == "" && os.Getenv("IDE_CLIENT") == "" {
			tInfo := tc.Out(
				"display-message", "-p", "-t", "="+resObj.Target+":",
				"#{@ide_role}"+constants.TmuxSep+"#{@ide_ai_parked}",
			)
			tp := constants.SplitPadTrim(tInfo, constants.TmuxSep, 2)
			if tp[0] == "ai" && tp[1] != "1" {
				fleet.AckAISession(tc, []string{resObj.Target}, false, true, true)
			}
		}
		rc := dock.SwitchOrAttachSession(tc, resObj.Target, constants.FirstNonEmpty(o.OriginSess, o.CurSess), sockPath)
		fleet.AckAISession(tc, []string{resObj.Target}, true, false, false)
		return rc, true
	}
	return 0, true
}
