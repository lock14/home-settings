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

	"github.com/lock14/home-settings/internal/ansi"
	"github.com/lock14/home-settings/internal/constants"
	"github.com/lock14/home-settings/internal/dock"
	"github.com/lock14/home-settings/internal/envpath"
	"github.com/lock14/home-settings/internal/fleet"
	"github.com/lock14/home-settings/internal/keymap"
	"github.com/lock14/home-settings/internal/layout"
	"github.com/lock14/home-settings/internal/preview"
	"github.com/lock14/home-settings/internal/shellutil"
	"github.com/lock14/home-settings/internal/theme"
	"github.com/lock14/home-settings/internal/tmux"
	"github.com/lock14/home-settings/internal/tty"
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

type switcherSession struct {
	tc           *tmux.Client
	o            RunSwitcherOpts
	entries      []fleet.Entry
	hexMap       map[string]string
	esc          map[string]string
	fzfEnv       map[string]string
	sockPath     string
	popWArg      string
	popHArg      string
	swCols       int
	swRows       int
	leftPaneW    int
	swTmpDir     string
	resFile      string
	inFile       string
	outFile      string
	rcFile       string
	seedFile     string
	seedMetaFile string
	loadedFile   string
	runSh        string
	swSess       string
	initialEntry *fleet.Entry
	initialTop   string
	targetPane   string
	healedAI     bool
	initLabel    string
	seededSess   string
	borderFmt    string

	cancelCh      chan struct{}
	cancelOnce    sync.Once
	dockDecidedCh chan struct{}
	dockOnce      sync.Once
	seedMu        sync.Mutex
	seedAllowed   bool
	feederWG      sync.WaitGroup
	cleanupOnce   sync.Once
	sigCh         chan os.Signal
	pendingSig    os.Signal
}

func computeSwitcherGeometry(o RunSwitcherOpts) (popWArg, popHArg string, swCols, swRows int, ok bool) {
	popWArg, popHArg = "90%", "85%"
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
		tw, th := tty.TerminalSize()
		if tw <= 0 {
			tw = 160
		}
		if th <= 0 {
			th = 48
		}
		swCols = max(40, tw)
		swRows = max(16, th)
	}
	return popWArg, popHArg, swCols, swRows, swCols >= SideBySideMinCols
}

func resolveInitialTarget(
	o RunSwitcherOpts, entries []fleet.Entry, swSess string,
) (initialEntry *fleet.Entry, targetPane string, healedAI bool, initLabel string) {
	initialEntry = &entries[0]
	initialTop := initialEntry.Sess
	var initMeta *fleet.RawSession
	for i := range o.Snap.RawIdeSessions {
		if o.Snap.RawIdeSessions[i].Sess == initialTop {
			initMeta = &o.Snap.RawIdeSessions[i]
			break
		}
	}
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
		initAICLI := shellutil.FirstNonEmpty(initMeta.AICLI, "AI")
		if busyInitLabel != "" {
			initLabel = busyInitLabel
		} else {
			initLabel = fleet.FormatSwitcherPaneLabel(initialTop, initAICLI, initialEntry.State)
		}
	}
	return initialEntry, targetPane, healedAI, initLabel
}

func buildSwitcherBorderFormat(hexMap map[string]string) string {
	swIco, aiIco := "", ""
	if ansi.UseNerdFonts() {
		swIco, aiIco = " ", "󰚩 "
	}
	ptr := "▸"
	if keymap.IsASCIIUI() {
		ptr = ">"
	}
	sActH, sInactH, liveFullH, liveShortH, prevFullH := keymap.SwitcherPaneBorderHints(keymap.UIHintSep())
	aiShortH := "(" + strings.TrimPrefix(strings.SplitN(sActH, ":", 2)[0], "(") + ")"
	return fmt.Sprintf(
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
}

func (s *switcherSession) cancelAll()         { s.cancelOnce.Do(func() { close(s.cancelCh) }) }
func (s *switcherSession) signalDockDecided() { s.dockOnce.Do(func() { close(s.dockDecidedCh) }) }

func (s *switcherSession) isCancelled() bool {
	select {
	case <-s.cancelCh:
		return true
	default:
		return false
	}
}

func (s *switcherSession) consumeSig() os.Signal {
	if s.pendingSig != nil {
		return s.pendingSig
	}
	select {
	case sig := <-s.sigCh:
		s.pendingSig = sig
	default:
	}
	return s.pendingSig
}

func (s *switcherSession) buildEnvFlags() []string {
	envFlags := []string{
		"-e", "IDE_IN_POPUP=1",
		"-e", "IDE_SWITCHER_SESSION=" + s.swSess,
		"-e", "IDE_SWITCHER_RESULT=" + s.resFile,
		"-e", fmt.Sprintf("IDE_SESSIONS_PANE_W=%d", s.leftPaneW),
	}
	if s.o.ClientName != "" {
		envFlags = append(envFlags, "-e", "IDE_CLIENT="+s.o.ClientName)
	}
	fwdVars := append([]string{"HOME", "PATH", "XDG_RUNTIME_DIR", "TMUX_TMPDIR"}, popupForwardEnvVars...)
	if s.o.ForwardAICLI {
		fwdVars = append(fwdVars, "IDE_AI_CLI")
	}
	for _, k := range fwdVars {
		if v := os.Getenv(k); v != "" {
			envFlags = append(envFlags, "-e", k+"="+v)
		}
	}
	return envFlags
}

func (s *switcherSession) writeRunnerScript(fzfArgs []string) error {
	selfQ := shellutil.ShellQuote(s.o.IdeSelf)
	altNParts := []string{selfQ, "switch"}
	if s.o.LayoutMode == "2pane" {
		altNParts = append(altNParts, "--2pane")
	}
	if s.o.AICLIFromFlag && s.o.AICLI != "" {
		altNParts = append(altNParts, "--agent", shellutil.ShellQuote(s.o.AICLI))
	}
	if s.o.CurSess != "" {
		altNParts = append(altNParts, shellutil.ShellQuote(s.o.CurSess))
	}
	altNCmd := strings.Join(altNParts, " ")
	quotedFzf := make([]string, len(fzfArgs))
	for i, a := range fzfArgs {
		quotedFzf[i] = shellutil.ShellQuote(a)
	}
	seedRmQ := fmt.Sprintf(
		"%s %s %s",
		shellutil.ShellQuote(s.seedFile),
		shellutil.ShellQuote(s.seedFile+".1"),
		shellutil.ShellQuote(s.seedMetaFile),
	)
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
		shellutil.ShellQuote(s.fzfEnv["FZF_DEFAULT_OPTS"]),
		strings.Join(quotedFzf, " "),
		shellutil.ShellQuote(s.inFile),
		shellutil.ShellQuote(s.outFile),
		shellutil.ShellQuote(s.outFile),
		keymap.DirPickerFlipNewKey, seedRmQ, altNCmd,
		keymap.CreateWSFlipOpenKey, seedRmQ, altNCmd,
		keymap.AgentModalKey, seedRmQ, altNCmd, altNCmd,
		shellutil.ShellQuote(s.rcFile), s.swSess, s.swSess,
	)
	return os.WriteFile(s.runSh, []byte(scriptBody), 0o700)
}

func (s *switcherSession) writeSeedArtifacts() {
	s.seedMu.Lock()
	allowed := s.seedAllowed
	s.seedMu.Unlock()
	if s.seededSess == "" || !allowed {
		return
	}
	seedLines := preview.FormatSessionPreviewHeader(
		*s.initialEntry, s.esc,
		s.initialEntry.GitBranch, s.initialEntry.GitDirty, s.initialEntry.GitDetail,
		"", s.initialEntry.WorktreePeers,
	)
	wtRoots := make(map[string]string, len(s.entries))
	peerWDs := make(map[string]string, len(s.entries))
	for _, e := range s.entries {
		wtRoots[e.Sess] = e.WorktreeRoot
		peerWDs[e.Sess] = e.Workdir
	}
	metaPayload, err := json.Marshal(map[string]any{
		"state":         s.initialEntry.State,
		"workdir":       s.initialEntry.Workdir,
		"git_branch":    s.initialEntry.GitBranch,
		"git_dirty":     s.initialEntry.GitDirty,
		"git_detail":    s.initialEntry.GitDetail,
		"wt_roots":      wtRoots,
		"peer_workdirs": peerWDs,
	})
	if err == nil {
		tmpMeta := s.seedMetaFile + ".tmp"
		if os.WriteFile(tmpMeta, metaPayload, 0o600) == nil {
			_ = os.Rename(tmpMeta, s.seedMetaFile)
		}
	}
	tmpSeed := s.seedFile + ".tmp"
	if os.WriteFile(tmpSeed, []byte(strings.Join(seedLines, "\n")+"\n"), 0o600) == nil {
		_ = os.Rename(tmpSeed, s.seedFile)
	}
}

func (s *switcherSession) feedFifoRows() {
	defer s.feederWG.Done()
	gitDone := make(chan struct{})
	go func() {
		defer close(gitDone)
		fleet.PopulateGit(s.entries)
	}()

	deadline := time.Now().Add(5 * time.Second)
	wfd := -1
	for !s.isCancelled() && time.Now().Before(deadline) {
		fd, oerr := syscall.Open(s.inFile, syscall.O_WRONLY|syscall.O_NONBLOCK|syscall.O_CLOEXEC, 0)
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
			if f, cerr := os.OpenFile(s.loadedFile, os.O_CREATE|os.O_WRONLY, 0o600); cerr == nil {
				_ = f.Close()
			}
		}
	}()

	select {
	case <-gitDone:
	case <-s.cancelCh:
		return
	}
	select {
	case <-s.dockDecidedCh:
	case <-s.cancelCh:
		return
	case <-time.After(1 * time.Second):
	}
	if s.isCancelled() || !fifoReaderAlive(wfd) {
		return
	}
	s.writeSeedArtifacts()
	rowsList := preview.FormatFleetSessionsLines(s.entries, s.esc, s.leftPaneW)
	var payload []byte
	if len(rowsList) > 0 {
		payload = []byte(strings.Join(rowsList, "\n") + "\n")
	}
	sent := 0
	for sent < len(payload) && !s.isCancelled() {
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
	completedFeed = sent == len(payload) && !s.isCancelled()
}

func (s *switcherSession) cleanup() {
	s.cleanupOnce.Do(func() {
		s.cancelAll()
		doneWait := make(chan struct{})
		go func() {
			s.feederWG.Wait()
			close(doneWait)
		}()
		select {
		case <-doneWait:
		case <-time.After(600 * time.Millisecond):
		}
		dock.CleanupSwitcherSession(s.tc, s.swSess)
		_ = os.RemoveAll(s.swTmpDir)
	})
}

func (s *switcherSession) initTmuxSession() bool {
	selfQ := shellutil.ShellQuote(s.o.IdeSelf)
	swQ := shellutil.ShellQuote(s.swSess)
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
		shellutil.ShellQuote("="+s.swSess), selfQ, swQ,
	), "#", "##")
	cleanupHook := "run-shell -b " + tmuxDquote(cleanupSh)

	slotTTY, slotW, slotH := "", 0, 0
	initOK := false
	defer s.signalDockDecided()
	lockSig := dock.WithSwitcherLockDefer(s.swSess, s.sockPath, func(hasSignal func() bool) {
		if hasSignal() || s.consumeSig() != nil {
			return
		}
		borderStyle := fmt.Sprintf("fg=%s,bg=%s", s.hexMap["BASE01"], s.hexMap["BASE03"])
		initCmd := []string{
			"new-session", "-d", "-P", "-F", "#{pane_id}::#{window_id}",
			"-s", s.swSess, "-n", "sessions", "-x", strconv.Itoa(s.swCols), "-y", strconv.Itoa(s.swRows),
		}
		initCmd = append(initCmd, s.buildEnvFlags()...)
		initCmd = append(initCmd,
			"/bin/sh "+shellutil.ShellQuote(s.runSh), ";",
			"set-option", "-q", "-t", "="+s.swSess+":", "status", "off", ";",
			"set-option", "-w", "-t", "="+s.swSess+":sessions", "automatic-rename", "off", ";",
			"set-option", "-w", "-t", "="+s.swSess+":sessions", "allow-rename", "off", ";",
			"set-option", "-w", "-t", "="+s.swSess+":sessions", "pane-border-status", "top", ";",
			"set-option", "-w", "-t", "="+s.swSess+":sessions", "pane-border-style", borderStyle, ";",
			"set-option", "-w", "-t", "="+s.swSess+":sessions", "pane-active-border-style", borderStyle, ";",
			"set-option", "-w", "-t", "="+s.swSess+":sessions", "pane-border-format", s.borderFmt, ";",
			"split-window", "-d", "-h", "-P", "-F", "#{pane_id}::#{pane_tty}::#{pane_width}::#{pane_height}",
			"-t", "="+s.swSess+":sessions", "-l", "56%", dock.SwitcherPlaceholderCmd(), ";",
			"set-option", "-q", "-t", "="+s.swSess+":", "@ide_switcher", "1", ";",
			"set-option", "-q", "-t", "="+s.swSess+":", "@ide_sw_owner_pid", strconv.Itoa(os.Getpid()), ";",
			"set-option", "-q", "-t", "="+s.swSess+":", "@ide_sw_client", s.o.ClientName, ";",
			"set-option", "-q", "-t", "="+s.swSess+":", "@ide_sw_origin",
			shellutil.FirstNonEmpty(s.o.OriginSess, s.o.CurSess), ";",
			"set-option", "-q", "-t", "="+s.swSess+":", "@ide_sw_result_file", s.resFile, ";",
			"set-option", "-q", "-t", "="+s.swSess+":", "@ide_sw_mode", "sessions", ";",
			"set-option", "-q", "-t", "="+s.swSess+":", "@ide_sw_visited_ai", "0", ";",
			"set-hook", "-t", "="+s.swSess+":", "client-attached",
			"if-shell -F '#{==:#{@ide_sw_done},1}' 'detach-client'", ";",
			"set-hook", "-t", "="+s.swSess+":", "client-detached", cleanupHook,
		)
		initOut := s.tc.Out(initCmd...)
		var initLines []string
		for _, ln := range strings.Split(initOut, "\n") {
			if st := strings.TrimSpace(ln); st != "" {
				initLines = append(initLines, st)
			}
		}
		if len(initLines) < 2 {
			s.seedMu.Lock()
			s.seedAllowed = false
			s.seedMu.Unlock()
			return
		}
		fzfPane, swWin, _ := strings.Cut(initLines[0], "::")
		fzfPane, swWin = strings.TrimSpace(fzfPane), strings.TrimSpace(swWin)
		slotParts := shellutil.SplitPadTrim(initLines[1], "::", 4)
		slotPane := slotParts[0]
		slotTTY = slotParts[1]
		slotW, _ = strconv.Atoi(slotParts[2])
		slotH, _ = strconv.Atoi(slotParts[3])
		if fzfPane == "" || swWin == "" || slotPane == "" {
			s.seedMu.Lock()
			s.seedAllowed = false
			s.seedMu.Unlock()
			return
		}

		wireCmds := []string{
			"set-option", "-p", "-q", "-t", fzfPane, "@ide_sw_role", "list", ";",
			"set-option", "-p", "-q", "-t", slotPane, "@ide_sw_placeholder", "1", ";",
			"set-option", "-q", "-t", "=" + s.swSess + ":", "@ide_sw_fzf_pane", fzfPane, ";",
			"set-option", "-q", "-t", "=" + s.swSess + ":", "@ide_sw_slot_pane", slotPane, ";",
			"set-option", "-q", "-t", "=" + s.swSess + ":", "@ide_sw_selected_sess", s.initialTop, ";",
			"set-option", "-q", "-t", "=" + s.swSess + ":", "@ide_sw_label", s.initLabel, ";",
			"set-hook", "-w", "-t", swWin, "pane-focus-in", focusHook, ";",
			"set-hook", "-w", "-t", swWin, "window-layout-changed", deadDockHook,
		}
		if s.healedAI && s.targetPane != "" && s.initialTop != "" {
			wireCmds = append(wireCmds, ";",
				"set-option", "-q", "-t", "="+s.initialTop+":", "@ide_ai_pane", s.targetPane, ";",
				"set-environment", "-t", "="+s.initialTop, "IDE_AI_PANE", s.targetPane,
			)
		}
		s.tc.Runner.Run(wireCmds...)
		initOK = true
	})
	if lockSig != nil && s.pendingSig == nil {
		s.pendingSig = lockSig
	}
	if initOK && s.consumeSig() == nil && slotTTY != "" && slotW > 0 && slotH > 0 {
		initPrevPane := shellutil.FirstNonEmpty(s.targetPane, s.initialEntry.PreviewPane)
		preview.WriteSlotTTYViewport(s.tc, slotTTY, slotW, slotH, initPrevPane, s.esc, "")
	}
	return initOK && s.consumeSig() == nil
}

func (s *switcherSession) attach() int {
	if s.o.ClientName != "" {
		sockPart := ""
		if s.sockPath != "" {
			sockPart = "-S " + shellutil.ShellQuote(s.sockPath) + " "
		}
		attachSh := fmt.Sprintf("TMUX= exec tmux %sattach-session -t %s", sockPart, shellutil.ShellQuote("="+s.swSess))
		attachCmd := "/bin/sh -c " + shellutil.ShellQuote(attachSh)
		_, popRC := s.tc.Runner.Run(
			"display-popup", "-c", s.o.ClientName, "-E", "-w", s.popWArg, "-h", s.popHArg, attachCmd,
		)
		return popRC
	}
	var attArgs []string
	if s.sockPath != "" {
		attArgs = append(attArgs, "-S", s.sockPath)
	}
	attArgs = append(attArgs, "attach-session", "-t", "="+s.swSess)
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
			return ee.ExitCode()
		}
		return 1
	}
	return 0
}

func (s *switcherSession) readOrParseResult(popRC int) (*dock.SwitcherResult, bool) {
	resObj, hasRes := dock.ReadSwitcherResult(s.resFile)
	if hasRes || (popRC != 0 && popRC != 130) {
		return resObj, hasRes
	}
	rawRCBytes, rerr := os.ReadFile(s.rcFile)
	if rerr != nil {
		return nil, false
	}
	rawRCStr := strings.TrimSpace(string(rawRCBytes))
	fzfRC := 130
	if v, perr := strconv.Atoi(rawRCStr); perr == nil {
		fzfRC = v
	}
	rawOutBytes, _ := os.ReadFile(s.outFile)
	if pressedK, selLn, ok := ParseFzfSessionOutput(fzfRC, string(rawOutBytes)); ok {
		pickedS, _, _ := strings.Cut(selLn, "\t")
		pickedS = strings.TrimSpace(pickedS)
		if pickedS != "" {
			return &dock.SwitcherResult{Action: "switch", Target: pickedS, Pressed: pressedK}, true
		}
	}
	return &dock.SwitcherResult{Action: "none"}, true
}

func (s *switcherSession) dispatchResult(resObj *dock.SwitcherResult, hasRes bool, popRC int) (int, bool) {
	if !hasRes || resObj == nil {
		if popRC == 0 || popRC == 130 {
			return 0, true
		}
		if s.o.ClientName != "" && !tty.IsCharTTY(os.Stdin) {
			return popRC, true
		}
		return 0, false
	}
	if resObj.Action == "launch" && resObj.Target != "" {
		effLayout := shellutil.FirstNonEmpty(resObj.Layout, s.o.LayoutMode)
		effAgent := shellutil.FirstNonEmpty(resObj.Agent, s.o.AICLI)
		effFromFlag := resObj.Agent != "" || s.o.AICLIFromFlag
		return LaunchPickedWorkspace(
			s.tc, resObj.Target, s.o.IdeSelf, shellutil.FirstNonEmpty(s.o.OriginSess, s.o.CurSess),
			effLayout, effAgent, effFromFlag, false, s.sockPath,
		), true
	}
	if resObj.Action == "switch" && resObj.Target != "" && s.tc.SessionExists(resObj.Target) {
		if jumpMode := keymap.PaneJumpModeForKey(resObj.Pressed); jumpMode != "" {
			layout.ToggleMainPane(s.tc, jumpMode, resObj.Target, layout.ToggleOpts{}, os.Stderr)
		}
		if os.Getenv("TMUX") == "" && os.Getenv("IDE_CLIENT") == "" {
			tInfo := s.tc.Out(
				"display-message", "-p", "-t", "="+resObj.Target+":",
				"#{@ide_role}"+constants.TmuxSep+"#{@ide_ai_parked}",
			)
			tp := shellutil.SplitPadTrim(tInfo, constants.TmuxSep, 2)
			if tp[0] == "ai" && tp[1] != "1" {
				fleet.AckAISession(s.tc, []string{resObj.Target}, false, true, true)
			}
		}
		rc := dock.SwitchOrAttachSession(
			s.tc, resObj.Target, shellutil.FirstNonEmpty(s.o.OriginSess, s.o.CurSess), s.sockPath,
		)
		fleet.AckAISession(s.tc, []string{resObj.Target}, true, false, false)
		return rc, true
	}
	return 0, true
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
		if envpath.WhichExecutable("tmux") == "" {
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
	popWArg, popHArg, swCols, swRows, ok := computeSwitcherGeometry(o)
	if !ok {
		return 0, false
	}
	rtDir := envpath.PrivateRuntimeDir()
	swTmpDir, err := os.MkdirTemp(rtDir, fmt.Sprintf("ide-sw-res-%d-", os.Getpid()))
	if err != nil {
		return 0, false
	}

	swSess := fmt.Sprintf("ai-sw-%d-%d", os.Getpid(), time.Now().UnixMilli()%1000000)
	initialEntry, targetPane, healedAI, initLabel := resolveInitialTarget(o, entries, swSess)
	seededSess := ""
	if initialEntry.Sess != "" && initialEntry.QuitErr == "" {
		seededSess = initialEntry.Sess
	}
	leftPaneW := max(36, swCols-int(float64(swCols)*0.56)-1)
	seedFile := filepath.Join(swTmpDir, "seed.ans")
	seedFileArg := ""
	if seededSess != "" {
		seedFileArg = seedFile
	}
	s := &switcherSession{
		tc:            tc,
		o:             o,
		entries:       entries,
		hexMap:        hexMap,
		esc:           esc,
		fzfEnv:        fzfEnv,
		sockPath:      o.Snap.SockPath,
		popWArg:       popWArg,
		popHArg:       popHArg,
		swCols:        swCols,
		swRows:        swRows,
		leftPaneW:     leftPaneW,
		swTmpDir:      swTmpDir,
		resFile:       filepath.Join(swTmpDir, "result.json"),
		inFile:        filepath.Join(swTmpDir, "rows.tsv"),
		outFile:       filepath.Join(swTmpDir, "fzf.out"),
		rcFile:        filepath.Join(swTmpDir, "fzf.rc"),
		seedFile:      seedFile,
		seedMetaFile:  seedFile + ".meta.json",
		loadedFile:    filepath.Join(swTmpDir, "rows.loaded"),
		runSh:         filepath.Join(swTmpDir, "run_fzf.sh"),
		swSess:        swSess,
		initialEntry:  initialEntry,
		initialTop:    initialEntry.Sess,
		targetPane:    targetPane,
		healedAI:      healedAI,
		initLabel:     initLabel,
		seededSess:    seededSess,
		borderFmt:     buildSwitcherBorderFormat(hexMap),
		cancelCh:      make(chan struct{}),
		dockDecidedCh: make(chan struct{}),
		seedAllowed:   seededSess != "",
		sigCh:         make(chan os.Signal, 4),
	}

	signal.Notify(s.sigCh, syscall.SIGTERM, syscall.SIGINT, syscall.SIGHUP)
	defer func() {
		s.consumeSig()
		s.cleanup()
		signal.Stop(s.sigCh)
		if sig, isSig := s.pendingSig.(syscall.Signal); isSig {
			signal.Reset(sig)
			_ = syscall.Kill(os.Getpid(), sig)
			time.Sleep(time.Second)
			os.Exit(128 + int(sig))
		}
	}()

	if syscall.Mkfifo(s.inFile, 0o600) == nil {
		s.feederWG.Add(1)
		go s.feedFifoRows()
	} else {
		fleet.PopulateGit(s.entries)
		s.writeSeedArtifacts()
		initialRows := preview.FormatFleetSessionsLines(s.entries, s.esc, s.leftPaneW)
		if len(initialRows) == 0 || os.WriteFile(s.inFile, []byte(strings.Join(initialRows, "\n")+"\n"), 0o600) != nil {
			return 0, false
		}
		_ = os.WriteFile(s.loadedFile, nil, 0o600)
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
	if s.writeRunnerScript(fzfArgs) != nil || !s.initTmuxSession() {
		return 0, false
	}

	popRC := s.attach()
	resObj, hasRes := s.readOrParseResult(popRC)
	s.cleanup()
	return s.dispatchResult(resObj, hasRes, popRC)
}
