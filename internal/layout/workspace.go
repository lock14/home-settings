package layout

import (
	"fmt"
	"io"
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
	"github.com/lock14/home-settings/internal/hooks"
	"github.com/lock14/home-settings/internal/nvimrpc"
	"github.com/lock14/home-settings/internal/proc"
	"github.com/lock14/home-settings/internal/shellutil"
	"github.com/lock14/home-settings/internal/tmux"
	"github.com/lock14/home-settings/internal/tty"
)

func respawnAIPane(
	tc *tmux.Client,
	aiPaneID, targetDir, sess, aiCLI, nvimSocket, initRoot, edPaneID, ideNotifyEnv string,
) {
	respArgs := append([]string{"respawn-pane", "-k", "-t", aiPaneID, "-c", targetDir},
		sessionEnvFlags(sess, aiCLI, nvimSocket, initRoot, edPaneID, ideNotifyEnv)...)
	if _, rc := tc.Runner.Run(respArgs...); rc != 0 {
		shell := shellutil.FirstNonEmpty(os.Getenv("SHELL"), "/bin/zsh")
		notifyKV := ""
		if ideNotifyEnv != "" {
			notifyKV = "IDE_NOTIFY=" + shellutil.ShellQuote(ideNotifyEnv) + " "
		}
		respCmd := fmt.Sprintf(
			"env IDE_SESSION=%s IDE_AI_CLI=%s NVIM_IDE_SOCKET=%s "+
				"NVIM_IDE_PANE=%s IDE_INITIAL_ROOT=%s %sFORCE_HYPERLINK=1 %s -l",
			shellutil.ShellQuote(sess), shellutil.ShellQuote(aiCLI), shellutil.ShellQuote(nvimSocket),
			shellutil.ShellQuote(edPaneID), shellutil.ShellQuote(initRoot), notifyKV, shellutil.ShellQuote(shell),
		)
		tc.Runner.Run("respawn-pane", "-k", "-t", aiPaneID, "-c", targetDir, respCmd)
	}
	if aiCmd := proc.ResolveAICmd(aiCLI); aiCmd != "" {
		tc.Runner.Run("send-keys", "-t", aiPaneID, " "+aiCmd, "C-m")
	}
}

// SwitchOrRestartSessionAgent switches or restarts the AI Agent CLI inside targetArg.
func SwitchOrRestartSessionAgent(tc *tmux.Client, targetArg, requestedCLI string, focusAI bool, stderr io.Writer) int {
	sess := tc.ResolveTargetSession(targetArg)
	if sess == "" || !tc.SessionExists(sess) || !tc.CheckIsIdeSession(sess) {
		_, _ = fmt.Fprintf(stderr, "Error: %s\n", tmux.MissingSessionMsg(shellutil.FirstNonEmpty(sess, targetArg)))
		return 1
	}
	dock.UndockSessionIfDocked(tc, sess, "")
	curCLI := shellutil.FirstNonEmpty(tc.GetIdeVar(sess, "@ide_ai_cli", "IDE_AI_CLI"), os.Getenv("IDE_AI_CLI"), "agy")
	isRestart := requestedCLI == "" || requestedCLI == "restart"
	newCLI := requestedCLI
	if isRestart {
		newCLI = curCLI
	}

	targetDir := shellutil.FirstNonEmpty(
		tc.GetIdeVar(sess, "@ide_workdir", "IDE_WORKDIR"),
		tc.GetIdeVar(sess, "@ide_initial_root", "IDE_INITIAL_ROOT"),
		envpath.SafeGetwd(),
	)
	initRoot := shellutil.FirstNonEmpty(tc.GetIdeVar(sess, "@ide_initial_root", "IDE_INITIAL_ROOT"), targetDir)
	nvimSocket := shellutil.FirstNonEmpty(
		tc.GetIdeVar(sess, "@ide_socket", "NVIM_IDE_SOCKET"),
		envpath.DefaultSessionSocketPath(sess),
	)
	edPaneID := tc.ResolveRolePane(sess, "editor", "@ide_editor_pane", "NVIM_IDE_PANE")
	ideNotifyEnv := os.Getenv("IDE_NOTIFY")

	tc.SetIdeVars(sess, []tmux.IdeVarPair{
		{Opt: "@ide_ai_cli", Env: "IDE_AI_CLI", Val: newCLI},
		{Opt: "@ide_ai_state", Env: "IDE_AI_STATE", Val: ""},
		{Opt: "@ide_ai_attn", Env: "IDE_AI_ATTN", Val: "0"},
		{Opt: "@ide_ai_attn_ts", Env: "IDE_AI_ATTN_TS", Val: ""},
		{Opt: "@ide_ai_state_ts", Env: "IDE_AI_STATE_TS", Val: strconv.FormatInt(time.Now().Unix(), 10)},
		{Opt: "@ide_ai_msg", Env: "IDE_AI_MSG", Val: ""},
	})

	aiPaneID := tc.ResolveRolePane(sess, "ai", "@ide_ai_pane", "IDE_AI_PANE")
	if !tc.PaneExists(aiPaneID) {
		ToggleMainPane(tc, "focus-ai", sess, ToggleOpts{ClearQuitErr: true}, stderr)
		fleet.RefreshTopbar(tc, false)
		return 0
	}

	respawnAIPane(tc, aiPaneID, targetDir, sess, newCLI, nvimSocket, initRoot, edPaneID, ideNotifyEnv)
	if focusAI {
		ToggleMainPane(tc, "focus-ai", sess, ToggleOpts{ClearQuitErr: true}, stderr)
	}
	fleet.RefreshTopbar(tc, false)
	actionLbl := fmt.Sprintf("Switched '%s' AI agent -> %s", sess, newCLI)
	if isRestart || newCLI == curCLI {
		actionLbl = fmt.Sprintf("Restarted '%s' AI agent (%s)", sess, newCLI)
	}
	if os.Getenv("TMUX") != "" || os.Getenv("IDE_CLIENT") != "" {
		tc.Runner.Run("display-message", "-d", "2500", "-t", "="+sess+":", tmux.EscapeTmuxFormat(actionLbl))
	}
	return 0
}

func closeAndUnlinkNvimSockets(sess, sock, runtimeDir string, maxPolls int, pollStep time.Duration, checkEach bool) {
	hasNvim := nvimrpc.ResolveNvimBin() != ""
	cands := []string{
		sock,
		filepath.Join(runtimeDir, "nvim-"+sess+".sock"),
		filepath.Join(runtimeDir, "nvim-ide-"+sess+".sock"),
	}
	if !checkEach && sock != "" && envpath.IsSocketPath(sock) && hasNvim {
		if nvimrpc.SendWithFallback(sock, `<C-\><C-n><Cmd>qall!<CR>`) {
			for i := 0; i < maxPolls && envpath.IsSocketPath(sock); i++ {
				time.Sleep(pollStep)
			}
		}
	}
	for _, p := range cands {
		if p == "" {
			continue
		}
		if checkEach && envpath.IsOwnedSocketPath(p) && hasNvim {
			nvimrpc.SendWithFallback(p, `<C-\><C-n><Cmd>qall!<CR>`)
			for i := 0; i < maxPolls && envpath.IsOwnedSocketPath(p); i++ {
				time.Sleep(pollStep)
			}
		}
		if envpath.IsOwnedSocketPath(p) {
			_ = os.Remove(p)
		}
	}
}

// QuitIde safely terminates one or more IDE sessions after checking unsaved Neovim buffers.
func QuitIde(tc *tmux.Client, rawTargets []string, forceQuit, isKill bool, stdout, stderr io.Writer) int {
	if len(rawTargets) == 0 {
		rawTargets = []string{""}
	}
	signal.Ignore(syscall.SIGHUP)

	curSess := tc.CurrentIdeSession()
	inPopup := os.Getenv("IDE_IN_POPUP") == "1"

	type resolvedT struct{ raw, sess string }
	var resolved []resolvedT
	seen := make(map[string]bool)
	closedSwitcher := false
	for _, raw := range rawTargets {
		if constants.IsSwitcherSessionName(raw) {
			dock.CloseSwitcherSession(tc, raw, dock.CloseSwitcherOpts{Action: "none"})
			closedSwitcher = true
			continue
		}
		sess := tc.ResolveTargetSession(raw)
		key := sess
		if key == "" {
			key = "__empty_" + raw
		}
		if seen[key] {
			continue
		}
		seen[key] = true
		resolved = append(resolved, resolvedT{raw, sess})
	}
	if closedSwitcher && len(resolved) == 0 {
		return 0
	}

	rc := 0
	type killItem struct{ sess, sock string }
	var toKill []killItem
	hasNvim := nvimrpc.ResolveNvimBin() != ""

	for _, rt := range resolved {
		if rt.sess == "" || !tc.SessionExists(rt.sess) {
			_, _ = fmt.Fprintln(stdout, tmux.MissingSessionMsg(rt.sess))
			continue
		}
		rawSock := tc.GetIdeVar(rt.sess, "@ide_socket", "NVIM_IDE_SOCKET")
		sock := rawSock
		if hasNvim {
			sock = nvimrpc.EnsureSessionEditorSocket(tc, rt.sess, rawSock, "")
		}
		if !forceQuit && sock != "" && envpath.IsSocketPath(sock) && hasNvim {
			modified := nvimrpc.ModifiedBufCount(sock)
			if modified > 0 {
				warnMsg := fmt.Sprintf("Unsaved changes in %d buffer(s) — press Enter or Ctrl+e to review", modified)
				tc.Runner.Run("set-option", "-q", "-t", "="+rt.sess+":", "@ide_quit_err", warnMsg)
				edWarn := fmt.Sprintf(
					"Unsaved changes in %d buffer(s)! Save (:wqa) or press Alt+Shift+Q (:Q!) to force-quit",
					modified,
				)
				edCmd := fmt.Sprintf(
					`<C-\><C-n><Cmd>redraw! | echohl ErrorMsg | `+
						`echo strcharpart("%s", 0, max([1, v:echospace])) | echohl None<CR>`,
					edWarn,
				)
				nvimrpc.SendWithFallback(sock, edCmd)
				if !inPopup {
					ToggleMainPane(tc, "focus-editor", shellutil.FirstNonEmpty(rt.raw, rt.sess), ToggleOpts{}, stderr)
					msgTxt := fmt.Sprintf(
						"Unsaved changes in '%s' (%d buffer(s))! Save (:wqa) or use --force",
						rt.sess, modified,
					)
					if curSess == "" || curSess == rt.sess {
						msgTxt = fmt.Sprintf(
							"Unsaved changes in %d buffer(s)! Save (:wqa) or press Alt+Shift+Q to force-quit",
							modified,
						)
					}
					tc.Runner.Run("display-message", "-d", "4000", "-t", "="+rt.sess+":", msgTxt)
					if curSess != "" && curSess != rt.sess && tc.SessionExists(curSess) {
						tc.Runner.Run("display-message", "-d", "4000", "-t", "="+curSess+":", msgTxt)
					}
				}
				_, _ = fmt.Fprintln(
					stderr,
					"Aborted quit: unsaved changes in Neovim buffer(s). "+
						"Save first or use 'ide quit --force' (Alt+Shift+Q).",
				)
				rc = 1
				continue
			}
			tc.Runner.Run("set-option", "-q", "-u", "-t", "="+rt.sess+":", "@ide_quit_err")
		}
		toKill = append(toKill, killItem{rt.sess, sock})
	}
	if len(toKill) == 0 {
		return rc
	}

	for _, it := range toKill {
		dock.UndockSessionIfDocked(tc, it.sess, "")
	}
	runtimeDir := envpath.PrivateRuntimeDir()
	for _, it := range toKill {
		closeAndUnlinkNvimSockets(it.sess, it.sock, runtimeDir, 30, 100*time.Millisecond, false)
	}

	killingSet := make(map[string]bool, len(toKill))
	for _, it := range toKill {
		killingSet[it.sess] = true
	}
	if inPopup {
		nextSess := ""
		for _, e := range fleet.Classify(tc, false, "") {
			if !killingSet[e.Sess] {
				nextSess = e.Sess
				break
			}
		}
		if nextSess == "" {
			bestAct := int64(-1)
			sessOut := tc.Out("list-sessions", "-F", "#{session_activity}\t#{session_name}")
			for _, ln := range strings.Split(sessOut, "\n") {
				actStr, cand, ok := strings.Cut(ln, "\t")
				cand = strings.TrimSpace(cand)
				if !ok || cand == "" || killingSet[cand] || tmux.IsPopupSessionName(cand) {
					continue
				}
				act, _ := strconv.ParseInt(strings.TrimSpace(actStr), 10, 64)
				if act >= bestAct {
					bestAct = act
					nextSess = cand
				}
			}
		}
		if nextSess != "" {
			for _, it := range toKill {
				clOut := tc.Out("list-clients", "-t", "="+it.sess, "-F", "#{client_name}")
				for _, cl := range strings.Split(clOut, "\n") {
					if cls := strings.TrimSpace(cl); cls != "" {
						tc.Runner.Run("switch-client", "-c", cls, "-t", "="+nextSess)
					}
				}
			}
		}
	}

	if isKill {
		for _, it := range toKill {
			_, _ = fmt.Fprintf(stdout, "Terminated IDE session: %s\n", it.sess)
		}
	}

	var killOrder []string
	for _, it := range toKill {
		if it.sess != curSess {
			killOrder = append(killOrder, it.sess)
		}
	}
	if curSess != "" && killingSet[curSess] {
		killOrder = append(killOrder, curSess)
	}

	for _, sess := range killOrder {
		for _, targetSess := range []string{"=ai-" + sess, "=agy-" + sess, "=" + sess} {
			zwOut := tc.Out("list-windows", "-t", targetSess, "-F", "#{?window_zoomed_flag,#{window_id},}")
			for _, zw := range strings.Split(zwOut, "\n") {
				if z := strings.TrimSpace(zw); z != "" {
					tc.Runner.Run("resize-pane", "-Z", "-t", z)
				}
			}
			tc.Runner.Run("kill-session", "-t", targetSess)
		}
	}

	for _, it := range toKill {
		closeAndUnlinkNvimSockets(it.sess, it.sock, runtimeDir, 10, 50*time.Millisecond, true)
	}
	fleet.RefreshTopbar(tc, false)
	return rc
}

// CdIdeWorkspace synchronizes @ide_workdir and #{session_path} across Editor and Shell without respawning AI.
func CdIdeWorkspace(tc *tmux.Client, rawTarget, targetArg string, stderr io.Writer) int {
	sess := tc.ResolveTargetSession(targetArg)
	if !tc.SessionExists(sess) {
		_, _ = fmt.Fprintf(stderr, "Error: %s\n", tmux.MissingSessionMsg(sess))
		return 1
	}
	initRoot := tc.GetIdeVar(sess, "@ide_initial_root", "IDE_INITIAL_ROOT")
	curWorkdir := shellutil.FirstNonEmpty(
		tc.GetIdeVar(sess, "@ide_workdir", "IDE_WORKDIR"), initRoot, envpath.SafeGetwd(),
	)

	var targetDir string
	switch {
	case rawTarget == "--reset" || rawTarget == "~" || rawTarget == "-":
		if initRoot != "" && envpath.IsDir(initRoot) {
			targetDir = initRoot
		} else {
			targetDir = curWorkdir
		}
	case strings.HasPrefix(rawTarget, "/"):
		targetDir = rawTarget
	default:
		cand1 := filepath.Join(curWorkdir, rawTarget)
		cand2 := ""
		if initRoot != "" {
			cand2 = filepath.Join(initRoot, rawTarget)
		}
		switch {
		case envpath.IsDir(cand1):
			targetDir = cand1
		case cand2 != "" && envpath.IsDir(cand2):
			targetDir = cand2
		default:
			targetDir = filepath.Join(envpath.SafeGetwd(), rawTarget)
		}
	}

	if !envpath.IsDir(targetDir) {
		_, _ = fmt.Fprintf(stderr, "Error: Directory '%s' does not exist.\n", targetDir)
		return 1
	}
	if rp, err := filepath.EvalSymlinks(targetDir); err == nil {
		targetDir = rp
	} else if abs, err := filepath.Abs(targetDir); err == nil {
		targetDir = abs
	}

	updates := []tmux.IdeVarPair{{Opt: "@ide_workdir", Env: "IDE_WORKDIR", Val: targetDir}}
	if initRoot == "" {
		updates = append(updates, tmux.IdeVarPair{Opt: "@ide_initial_root", Env: "IDE_INITIAL_ROOT", Val: targetDir})
	}
	tc.SetIdeVars(sess, updates)
	tc.Runner.Run("attach-session", "-t", "="+sess, "-c", targetDir)

	rawSock := tc.GetIdeVar(sess, "@ide_socket", "NVIM_IDE_SOCKET")
	hasNvim := nvimrpc.ResolveNvimBin() != ""
	sock := rawSock
	if hasNvim {
		sock = nvimrpc.EnsureSessionEditorSocket(tc, sess, rawSock, "")
	}
	termPane := tc.ResolveRolePane(sess, "term", "@ide_term_pane", "IDE_TERM_PANE")
	if sock != "" && envpath.IsOwnedSocketPath(sock) && hasNvim {
		chdirLua := "local d=...; if d and d~='' then pcall(vim.fn.chdir, d) end; return 1"
		nvimrpc.ExecLuaWithFallback(sock, chdirLua, targetDir)
	}

	if os.Getenv("IDE_CD_SKIP_SHELL") != "1" && tc.PaneExists(termPane) {
		info := tc.Out(
			"display-message", "-p", "-t", termPane,
			"#{pane_current_command}"+constants.TmuxSep+"#{pane_current_path}",
		)
		if termCmd, termPath, ok := strings.Cut(info, constants.TmuxSep); ok {
			isShell := strings.TrimSpace(termCmd) != "" && proc.IsBareShellCmd(termCmd)
			if isShell && termPath != targetDir {
				tc.Runner.Run(
					"send-keys", "-t", termPane, "C-u",
					" builtin cd -- "+shellutil.ShellQuote(targetDir), "C-m",
				)
			}
		}
	}
	cdMsg := tmux.EscapeTmuxFormat("IDE Working Directory -> " + targetDir)
	tc.Runner.Run("display-message", "-d", "2500", "-t", "="+sess+":", cdMsg)
	return 0
}

// RefreshIdeSessions reloads tmux config/theme and heals Editor CWDs + themes over RPC.
func RefreshIdeSessions(tc *tmux.Client, targetArg, ideSelf string, stdout, stderr io.Writer) int {
	rawSessions, _, serverUp := fleet.QuerySnapshot(tc)
	var targetItems []fleet.RawSession
	if targetArg != "" {
		if !serverUp {
			_, _ = fmt.Fprintf(stderr, "Error: %s\n", tmux.MissingSessionMsg(targetArg))
			return 1
		}
		sess := tc.ResolveTargetSession(targetArg)
		if sess == "" || !tc.SessionExists(sess) || !tc.CheckIsIdeSession(sess) {
			_, _ = fmt.Fprintf(stderr, "Error: %s\n", tmux.MissingSessionMsg(shellutil.FirstNonEmpty(sess, targetArg)))
			return 1
		}
		for _, it := range rawSessions {
			if it.Sess == sess {
				targetItems = append(targetItems, it)
			}
		}
	} else {
		if !serverUp {
			_, _ = fmt.Fprintln(stdout, "No active IDE sessions.")
			return 0
		}
		targetItems = rawSessions
	}

	tc.EnsureServerTmuxConf(tmux.EnsureConfOpts{
		ForceReload: true, ForceTheme: true, RegenTheme: true, IdeSelf: ideSelf,
	})
	if len(targetItems) == 0 {
		if os.Getenv("TMUX") != "" || os.Getenv("IDE_CLIENT") != "" {
			tc.Runner.Run("display-message", "-d", "2500", "Reloaded ~/.tmux.conf")
		}
		_, _ = fmt.Fprintln(stdout, "No active IDE sessions.")
		return 0
	}

	hasNvim := nvimrpc.ResolveNvimBin() != ""
	homeDir, _ := os.UserHomeDir()
	editorsRefreshed := 0
	themeReloadEx := "if exists('*v:lua.apply_home_settings_theme') | " +
		"silent! call v:lua.apply_home_settings_theme() | endif | " +
		"if exists('*v:lua.refresh_home_settings_images') | " +
		"silent! call v:lua.refresh_home_settings_images() | endif"

	for _, it := range targetItems {
		fbDir := ""
		for _, cand := range []string{
			it.Workdir, it.InitRoot,
			tc.GetIdeVar(it.Sess, "@ide_workdir", "IDE_WORKDIR"),
			tc.GetIdeVar(it.Sess, "@ide_initial_root", "IDE_INITIAL_ROOT"),
			homeDir,
		} {
			if cand != "" && envpath.IsDir(cand) {
				fbDir = cand
				break
			}
		}
		rawSock := shellutil.FirstNonEmpty(it.IdeSock, tc.GetIdeVar(it.Sess, "@ide_socket", "NVIM_IDE_SOCKET"))
		sock := rawSock
		if hasNvim {
			sock = nvimrpc.EnsureSessionEditorSocket(tc, it.Sess, rawSock, "")
		}
		if sock != "" && envpath.IsSocketPath(sock) && hasNvim {
			nvimrpc.RecoverAndChecktime(sock, fbDir, themeReloadEx)
			editorsRefreshed++
		}
	}

	fleet.RefreshTopbar(tc, false)
	msg := fmt.Sprintf("Refreshed %d IDE session(s) (%d editor(s))", len(targetItems), editorsRefreshed)
	if os.Getenv("TMUX") != "" || os.Getenv("IDE_CLIENT") != "" {
		msgSess := tc.CurrentIdeSession()
		if len(targetItems) == 1 {
			msgSess = targetItems[0].Sess
		}
		if msgSess != "" && tc.SessionExists(msgSess) {
			tc.Runner.Run("display-message", "-d", "2500", "-t", "="+msgSess+":", msg)
		} else {
			tc.Runner.Run("display-message", "-d", "2500", msg)
		}
	}
	_, _ = fmt.Fprintln(stdout, msg)
	return 0
}

// LaunchOrAttachWorkspace creates a new 2-pane or 3-pane IDE workspace session or re-attaches.
func LaunchOrAttachWorkspace(
	tc *tmux.Client,
	targetArg, layoutMode string,
	aiCLIFromFlag, detachMode bool,
	stderr io.Writer,
) int {
	runtimeDir := envpath.PrivateRuntimeDir()
	ideAICLI := shellutil.FirstNonEmpty(os.Getenv("IDE_AI_CLI"), "agy")
	ideNotifyEnv, hasNotifyEnv := os.LookupEnv("IDE_NOTIFY")

	var session, targetDir, nvimSocket string
	sessionExisted := false

	if targetArg != "" && !strings.ContainsRune(targetArg, '/') && targetArg != "." && targetArg != ".." &&
		!strings.HasPrefix(targetArg, "~") && !envpath.IsDir(targetArg) &&
		tc.SessionExists(targetArg) && tc.CheckIsIdeSession(targetArg) {
		session = targetArg
		sessionExisted = true
		targetDir = shellutil.FirstNonEmpty(
			tc.GetIdeVar(session, "@ide_workdir", "IDE_WORKDIR"),
			tc.GetIdeVar(session, "@ide_initial_root", "IDE_INITIAL_ROOT"),
			envpath.SafeGetwd(),
		)
		nvimSocket = shellutil.FirstNonEmpty(
			tc.GetIdeVar(session, "@ide_socket", "NVIM_IDE_SOCKET"),
			filepath.Join(runtimeDir, "nvim-ide-"+session+".sock"),
		)
	} else {
		alreadyResolved := os.Getenv("IDE_WORKSPACE_RESOLVED") == "1"
		_ = os.Unsetenv("IDE_WORKSPACE_RESOLVED")
		switch {
		case targetArg == "":
			wd := envpath.SafeGetwd()
			if !envpath.IsDir(wd) {
				_, _ = fmt.Fprintf(stderr, "Error: Directory '%s' does not exist.\n", wd)
				return 1
			}
			targetDir, _ = filepath.Abs(wd)
		case targetArg == "." || targetArg == ".." ||
			strings.HasPrefix(targetArg, "./") || strings.HasPrefix(targetArg, "../"):
			if !envpath.IsDir(targetArg) {
				_, _ = fmt.Fprintf(stderr, "Error: Directory '%s' does not exist.\n", targetArg)
				return 1
			}
			targetDir, _ = filepath.Abs(targetArg)
		default:
			candTarget := targetArg
			if targetArg == "~" || strings.HasPrefix(targetArg, "~/") {
				candTarget = envpath.ExpandUser(targetArg)
			}
			if envpath.IsDir(candTarget) {
				absCand, _ := filepath.Abs(candTarget)
				if alreadyResolved {
					targetDir = absCand
				} else if hd := hooks.ResolveWorkspaceTarget(absCand); hd != "" {
					targetDir = hd
				} else {
					targetDir = absCand
				}
			} else {
				hd := ""
				if !alreadyResolved {
					hd = hooks.ResolveWorkspaceTarget(targetArg)
				}
				if hd == "" {
					_, _ = fmt.Fprintf(stderr, "Error: Directory '%s' does not exist.\n", targetArg)
					return 1
				}
				targetDir = hd
			}
		}
		session = hooks.SanitizeSessionName(targetDir)
		sessionExisted = tc.SessionExists(session)
		if sessionExisted {
			nvimSocket = tc.GetIdeVar(session, "@ide_socket", "NVIM_IDE_SOCKET")
		}
		if nvimSocket == "" {
			nvimSocket = filepath.Join(runtimeDir, "nvim-ide-"+session+".sock")
		}
	}

	if !sessionExisted {
		if envpath.IsOwnedSocketPath(nvimSocket) {
			_ = os.Remove(nvimSocket)
		}
		cols, lines := 0, 0
		if os.Getenv("TMUX") != "" || os.Getenv("IDE_CLIENT") != "" {
			clForSz := tc.ResolveActiveClient("")
			var clDims string
			if clForSz != "" {
				clDims = tc.Out("display-message", "-p", "-c", clForSz, "#{client_width}\t#{client_height}")
			} else {
				clDims = tc.Out("display-message", "-p", "#{client_width}\t#{client_height}")
			}
			if cwS, chS, ok := strings.Cut(clDims, "\t"); ok {
				cw, e1 := strconv.Atoi(strings.TrimSpace(cwS))
				ch, e2 := strconv.Atoi(strings.TrimSpace(chS))
				if e1 == nil && e2 == nil {
					cols, lines = cw, ch
				}
			}
		}
		if cols < 80 || lines < 24 {
			tw, th := tty.TerminalSize()
			if tw >= 80 {
				cols = tw
			} else {
				cols = 160
			}
			if th >= 24 {
				lines = th
			} else {
				lines = 48
			}
		}
		statusRows := 1
		if strings.TrimSpace(tc.Out("show-options", "-gqv", "status")) == "off" {
			statusRows = 0
		}
		winLines := lines - statusRows
		if winLines < 23 {
			winLines = 23
		}
		baseEnv := sessionEnvFlags(session, ideAICLI, nvimSocket, targetDir, "", ideNotifyEnv)
		initArgs := append([]string{
			"new-session", "-d", "-P", "-F", "#{pane_id}\t#{window_id}",
			"-s", session, "-n", "ide", "-c", targetDir,
			"-x", strconv.Itoa(cols), "-y", strconv.Itoa(winLines),
		}, baseEnv...)
		initInfo, initRC := tc.Runner.Run(initArgs...)
		initInfo = strings.TrimRight(initInfo, "\r\n")
		paneAI, mainWin, okInit := strings.Cut(initInfo, "\t")
		paneAI, mainWin = strings.TrimSpace(paneAI), strings.TrimSpace(mainWin)
		if initRC != 0 || !okInit || paneAI == "" || mainWin == "" {
			_, _ = fmt.Fprintf(stderr, "Error: Failed to create tmux session '%s'.\n", session)
			return 1
		}
		edArgs := append([]string{
			"split-window", "-h", "-P", "-F", "#{pane_id}",
			"-t", paneAI, "-l", "50%", "-c", targetDir,
		}, baseEnv...)
		paneEditorRaw, edRC := tc.Runner.Run(edArgs...)
		paneEditor := strings.TrimSpace(paneEditorRaw)
		if edRC != 0 || paneEditor == "" {
			tc.Runner.Run("kill-session", "-t", "="+session)
			_, _ = fmt.Fprintf(stderr, "Error: Failed to create Editor pane for session '%s'.\n", session)
			return 1
		}

		termParked := "1"
		if layoutMode == "3pane" {
			termParked = "0"
		}
		varPairs := []tmux.IdeVarPair{
			{Opt: "@ide_session", Env: "IDE_SESSION", Val: session},
			{Opt: "@ide_ai_cli", Env: "IDE_AI_CLI", Val: ideAICLI},
			{Opt: "@ide_socket", Env: "NVIM_IDE_SOCKET", Val: nvimSocket},
			{Opt: "@ide_initial_root", Env: "IDE_INITIAL_ROOT", Val: targetDir},
			{Opt: "@ide_workdir", Env: "IDE_WORKDIR", Val: targetDir},
			{Opt: "@ide_main_win", Env: "IDE_MAIN_WIN", Val: mainWin},
			{Opt: "@ide_editor_pane", Env: "NVIM_IDE_PANE", Val: paneEditor},
			{Opt: "@ide_ai_pane", Env: "IDE_AI_PANE", Val: paneAI},
			{Opt: "@ide_layout_mode", Env: "IDE_LAYOUT_MODE", Val: layoutMode},
			{Opt: "@ide_ai_parked", Env: "IDE_AI_PARKED", Val: "0"},
			{Opt: "@ide_ed_parked", Env: "IDE_ED_PARKED", Val: "0"},
			{Opt: "@ide_term_parked", Env: "IDE_TERM_PARKED", Val: termParked},
			{Opt: "@ide_ai_state", Env: "IDE_AI_STATE", Val: ""},
			{Opt: "@ide_ai_attn", Env: "IDE_AI_ATTN", Val: "0"},
			{Opt: "@ide_ai_attn_ts", Env: "IDE_AI_ATTN_TS", Val: ""},
			{Opt: "@ide_ai_state_ts", Env: "IDE_AI_STATE_TS", Val: strconv.FormatInt(time.Now().Unix(), 10)},
			{Opt: "@ide_ai_msg", Env: "IDE_AI_MSG", Val: ""},
			{Opt: "@ide_force_hyperlink", Env: "FORCE_HYPERLINK", Val: "1"},
		}
		paneTerm := ""
		if layoutMode == "3pane" {
			tmArgs := append([]string{
				"split-window", "-f", "-v", "-P", "-F", "#{pane_id}",
				"-t", mainWin, "-l", "25%", "-c", targetDir,
			}, baseEnv...)
			tmArgs = append(tmArgs, "-e", "NVIM_IDE_PANE="+paneEditor)
			paneTermRaw, tmRC := tc.Runner.Run(tmArgs...)
			paneTerm = strings.TrimSpace(paneTermRaw)
			if tmRC != 0 || paneTerm == "" {
				tc.Runner.Run("kill-session", "-t", "="+session)
				_, _ = fmt.Fprintf(stderr, "Error: Failed to create Shell pane for session '%s'.\n", session)
				return 1
			}
			varPairs = append(varPairs, tmux.IdeVarPair{Opt: "@ide_term_pane", Env: "IDE_TERM_PANE", Val: paneTerm})
		}

		roleCmds := []string{
			"set-option", "-w", "-t", mainWin, "automatic-rename", "off", ";",
			"set-option", "-w", "-t", mainWin, "allow-rename", "off", ";",
			"set-option", "-p", "-t", paneAI, "@ide_role", "ai", ";",
			"set-option", "-p", "-t", paneAI, "@ide_owner_sess", session, ";",
			"set-option", "-p", "-t", paneEditor, "@ide_role", "editor",
		}
		if paneTerm != "" {
			roleCmds = append(roleCmds, ";", "set-option", "-p", "-t", paneTerm, "@ide_role", "term")
		}
		tc.Runner.Run(roleCmds...)
		tc.SetIdeVars(session, varPairs)

		readme := filepath.Join(targetDir, "README.md")
		initFile := ""
		if st, err := os.Stat(readme); err == nil && !st.IsDir() {
			initFile = readme
		}
		nvimrpc.SendEditorLaunchKeys(tc, paneEditor, nvimSocket, initFile)
		if aiCmd := proc.ResolveAICmd(ideAICLI); aiCmd != "" {
			tc.Runner.Run("send-keys", "-t", paneAI, " "+aiCmd, "C-m")
		}
		tc.Runner.Run("select-window", "-t", mainWin, ";", "select-pane", "-t", paneAI)
	} else {
		dock.UndockSessionIfDocked(tc, session, "")
		edExisting := tc.ResolveRolePane(session, "editor", "@ide_editor_pane", "NVIM_IDE_PANE")
		if tc.PaneExists(edExisting) {
			nvimrpc.EnsureEditorNvimRunning(tc, edExisting, nvimSocket, "", "", "", session, "")
		}
		if aiCLIFromFlag {
			existingCLI := tc.GetIdeVar(session, "@ide_ai_cli", "IDE_AI_CLI")
			tc.SetIdeVar(session, "@ide_ai_cli", "IDE_AI_CLI", ideAICLI)
			if ideAICLI != existingCLI {
				tc.SetIdeVars(session, []tmux.IdeVarPair{
					{Opt: "@ide_ai_state", Env: "IDE_AI_STATE", Val: ""},
					{Opt: "@ide_ai_attn", Env: "IDE_AI_ATTN", Val: "0"},
					{Opt: "@ide_ai_attn_ts", Env: "IDE_AI_ATTN_TS", Val: ""},
					{Opt: "@ide_ai_state_ts", Env: "IDE_AI_STATE_TS", Val: strconv.FormatInt(time.Now().Unix(), 10)},
					{Opt: "@ide_ai_msg", Env: "IDE_AI_MSG", Val: ""},
				})
				tc.Runner.Run("kill-session", "-t", "=ai-"+session)
				aiPaneID := tc.ResolveRolePane(session, "ai", "@ide_ai_pane", "IDE_AI_PANE")
				initRootVal := shellutil.FirstNonEmpty(
					tc.GetIdeVar(session, "@ide_initial_root", "IDE_INITIAL_ROOT"), targetDir,
				)
				if tc.PaneExists(aiPaneID) {
					respawnAIPane(
						tc, aiPaneID, targetDir, session, ideAICLI, nvimSocket, initRootVal, edExisting, ideNotifyEnv,
					)
				}
			}
		}
	}

	callerIsSSH := os.Getenv("SSH_CONNECTION") != "" || os.Getenv("SSH_TTY") != "" || os.Getenv("SSH_CLIENT") != "" ||
		(os.Getenv("TMUX") != "" && tc.IsSSHSession(""))
	envCmds := []string{
		"set-environment", "-g", "FORCE_HYPERLINK", "1", ";",
		"set-environment", "-t", "=" + session, "FORCE_HYPERLINK", "1", ";",
		"set-option", "-q", "-u", "-t", "=" + session + ":", "@ide_quit_err",
	}
	if hasNotifyEnv {
		if ideNotifyEnv != "" {
			envCmds = append(envCmds, ";", "set-environment", "-t", "="+session, "IDE_NOTIFY", ideNotifyEnv)
		} else {
			envCmds = append(envCmds, ";", "set-environment", "-t", "="+session, "-u", "IDE_NOTIFY")
		}
	}
	for _, sv := range []string{"SSH_CONNECTION", "SSH_TTY", "SSH_CLIENT"} {
		val := os.Getenv(sv)
		if callerIsSSH && val != "" {
			envCmds = append(envCmds, ";", "set-environment", "-t", "="+session, sv, val)
		} else if !callerIsSSH {
			envCmds = append(envCmds, ";", "set-environment", "-t", "="+session, "-r", sv)
		}
	}
	for _, dv := range []string{"DISPLAY", "WAYLAND_DISPLAY", "XAUTHORITY", "DBUS_SESSION_BUS_ADDRESS"} {
		val := os.Getenv(dv)
		if val != "" && !callerIsSSH {
			envCmds = append(envCmds, ";", "set-environment", "-t", "="+session, dv, val)
		} else if callerIsSSH && dv != "DBUS_SESSION_BUS_ADDRESS" {
			envCmds = append(envCmds, ";", "set-environment", "-t", "="+session, "-r", dv)
		} else if !callerIsSSH && dv != "DBUS_SESSION_BUS_ADDRESS" {
			envCmds = append(envCmds, ";", "set-environment", "-t", "="+session, "-u", dv)
		}
	}
	tc.Runner.Run(envCmds...)
	tc.EnsureServerTmuxConf(tmux.EnsureConfOpts{ForceTheme: !sessionExisted})
	tc.Runner.Run("set-option", "-q", "-t", "="+session+":", "status-position", "top")
	fleet.RefreshTopbar(tc, false)

	if detachMode {
		return 0
	}
	tmuxBin := envpath.WhichExecutable("tmux")
	if tmuxBin == "" {
		return 1
	}
	if os.Getenv("TMUX") != "" {
		_ = syscall.Exec(tmuxBin, []string{"tmux", "switch-client", "-t", "=" + session}, os.Environ())
	} else {
		_ = syscall.Exec(tmuxBin, []string{"tmux", "attach-session", "-t", "=" + session}, os.Environ())
	}
	return 0
}
