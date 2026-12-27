// Package dock implements the two-pane ai-sw-* switcher docking state machine,
// server-scoped flock serialization, and client handoff.
package dock

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"syscall"

	"github.com/lock14/home-settings/internal/constants"
	"github.com/lock14/home-settings/internal/envpath"
	"github.com/lock14/home-settings/internal/nvimrpc"
	"github.com/lock14/home-settings/internal/shellutil"
	"github.com/lock14/home-settings/internal/tmux"
)

// SwitcherPlaceholderCmd returns the quiet zero-CPU shell loop for the placeholder pane.
func SwitcherPlaceholderCmd() string {
	return `printf "\033[?25l"; trap "exit 0" INT TERM HUP; exec sleep 86400`
}

func userLoginShell(tc *tmux.Client) string {
	isExec := func(p string) bool {
		if p == "" || p == "/bin/sh" {
			return false
		}
		st, err := os.Stat(p)
		return err == nil && !st.IsDir() && st.Mode()&0o111 != 0
	}
	defSh := strings.TrimSpace(tc.Out("show-options", "-gqv", "default-shell"))
	if isExec(defSh) {
		return defSh
	}
	envSh := strings.TrimSpace(os.Getenv("SHELL"))
	if isExec(envSh) {
		return envSh
	}
	if envSh != "" {
		return envSh
	}
	if defSh != "" {
		return defSh
	}
	return "/bin/sh"
}

func switcherLockPath(sockHint string) string {
	base := envpath.PrivateRuntimeDir()
	uidS := strconv.Itoa(os.Getuid())
	rawSock := strings.TrimSpace(sockHint)
	if rawSock == "" {
		if tmuxEnv := strings.TrimSpace(os.Getenv("TMUX")); tmuxEnv != "" {
			rawSock, _, _ = strings.Cut(tmuxEnv, ",")
			rawSock = strings.TrimSpace(rawSock)
		}
	}
	if rawSock == "" {
		tTmp := strings.TrimSpace(os.Getenv("TMUX_TMPDIR"))
		if tTmp == "" {
			tTmp = "/tmp"
		}
		rawSock = filepath.Join(tTmp, "tmux-"+uidS, "default")
	}
	canonSock, _ := filepath.Abs(rawSock)
	if rp, err := filepath.EvalSymlinks(rawSock); err == nil {
		canonSock = rp
	}
	sum := sha256.Sum256([]byte(canonSock))
	digest := hex.EncodeToString(sum[:])[:16]
	return filepath.Join(base, fmt.Sprintf("ide-sw-srv-%s-%s.lock", uidS, digest))
}

// WithSwitcherLock runs fn under a server-scoped exclusive flock while deferring SIGTERM/SIGINT/SIGHUP,
// re-raising the first deferred signal after releasing the lock.
func WithSwitcherLock(swSess, sockHint string, fn func(hasSignal func() bool)) {
	withSwitcherLock(swSess, sockHint, true, fn)
}

// WithSwitcherLockDefer runs fn under the switcher flock and returns any deferred signal without re-raising it,
// allowing callers with outer cleanup defers to finish cleanup before terminating.
func WithSwitcherLockDefer(swSess, sockHint string, fn func(hasSignal func() bool)) os.Signal {
	return withSwitcherLock(swSess, sockHint, false, fn)
}

func withSwitcherLock(swSess, sockHint string, reraise bool, fn func(hasSignal func() bool)) (firstSig os.Signal) {
	sigCh := make(chan os.Signal, 4)
	signal.Notify(sigCh, syscall.SIGTERM, syscall.SIGINT, syscall.SIGHUP)
	var mu sync.Mutex
	var deferred []os.Signal
	stopCollect := make(chan struct{})
	doneCollect := make(chan struct{})
	go func() {
		defer close(doneCollect)
		for {
			select {
			case s := <-sigCh:
				mu.Lock()
				deferred = append(deferred, s)
				mu.Unlock()
			case <-stopCollect:
				return
			}
		}
	}()

	var lockFile *os.File
	lockFailed := false
	if swSess != "" || sockHint != "" {
		f, err := os.OpenFile(switcherLockPath(sockHint), os.O_CREATE|os.O_RDWR|syscall.O_NOFOLLOW, 0o600)
		if err != nil {
			lockFailed = true
		} else {
			uid, okUID := envpath.CurrentUID()
			if st, serr := f.Stat(); serr != nil {
				_ = f.Close()
				lockFailed = true
			} else if sys, ok := st.Sys().(*syscall.Stat_t); ok && (!okUID || sys.Uid != uid) {
				_ = f.Close()
				lockFailed = true
			} else {
				for {
					ferr := syscall.Flock(int(f.Fd()), syscall.LOCK_EX)
					if ferr == nil {
						lockFile = f
						break
					}
					if !errors.Is(ferr, syscall.EINTR) {
						_ = f.Close()
						lockFailed = true
						break
					}
				}
			}
		}
	}

	defer func() {
		if lockFile != nil {
			_ = syscall.Flock(int(lockFile.Fd()), syscall.LOCK_UN)
			_ = lockFile.Close()
		}
		signal.Stop(sigCh)
		close(stopCollect)
		<-doneCollect
		mu.Lock()
		if len(deferred) > 0 {
			firstSig = deferred[0]
		}
		mu.Unlock()
		if reraise && firstSig != nil {
			if sig, ok := firstSig.(syscall.Signal); ok {
				_ = syscall.Kill(os.Getpid(), sig)
			}
		}
	}()

	if lockFailed {
		return nil
	}

	hasSignal := func() bool {
		mu.Lock()
		defer mu.Unlock()
		return len(deferred) > 0
	}
	fn(hasSignal)
	mu.Lock()
	if len(deferred) > 0 {
		firstSig = deferred[0]
	}
	mu.Unlock()
	return firstSig
}

func saveZoomedEditorView(ideSock string) string {
	if ideSock == "" || !envpath.IsLiveSocket(ideSock) {
		return ""
	}
	raw := nvimrpc.EvalWithFallback(ideSock, "json_encode(winsaveview())")
	if strings.HasPrefix(raw, "{") {
		return raw
	}
	return ""
}

func restoreZoomedEditorView(tc *tmux.Client, sess, savedView, sockHint string) {
	if !strings.HasPrefix(savedView, "{") {
		return
	}
	sock := sockHint
	if sock == "" {
		sock = tc.GetIdeVar(sess, "@ide_socket", "NVIM_IDE_SOCKET")
	}
	if sock == "" || !envpath.IsLiveSocket(sock) {
		return
	}
	luaRestore := "(function(s) local ok, v = pcall(vim.fn.json_decode, s); " +
		"if ok and type(v) == 'table' then pcall(vim.fn.winrestview, v); " +
		"local g = vim.api.nvim_create_augroup('IdeRestoreZoomView', { clear = true }); " +
		"vim.api.nvim_create_autocmd('VimResized', { group = g, once = true, " +
		"callback = function() pcall(vim.fn.winrestview, v) end }); " +
		"vim.defer_fn(function() pcall(vim.fn.winrestview, v) end, 40); " +
		"vim.defer_fn(function() pcall(vim.api.nvim_del_augroup_by_name, 'IdeRestoreZoomView'); " +
		"pcall(vim.fn.winrestview, v) end, 300) end; return '1' end)(_A)"
	jLua, _ := json.Marshal(luaRestore)
	jView, _ := json.Marshal(savedView)
	nvimrpc.EvalWithFallback(sock, fmt.Sprintf("luaeval(%s, %s)", string(jLua), string(jView)))
}

func restoreCopyScrollPos(tc *tmux.Client, paneID, wantPos string) {
	want, err := strconv.Atoi(strings.TrimSpace(wantPos))
	if paneID == "" || err != nil || want <= 0 {
		return
	}
	st := tc.Out("display-message", "-p", "-t", paneID, "#{pane_in_mode}\t#{scroll_position}")
	inM, curSpS, ok := strings.Cut(st, "\t")
	if !ok || strings.TrimSpace(inM) != "1" {
		return
	}
	curSp, _ := strconv.Atoi(strings.TrimSpace(curSpS))
	delta := want - curSp
	if delta > 0 {
		tc.Runner.Run("send-keys", "-X", "-t", paneID, "-N", strconv.Itoa(delta), "scroll-up")
	} else if delta < 0 {
		tc.Runner.Run("send-keys", "-X", "-t", paneID, "-N", strconv.Itoa(-delta), "scroll-down")
	}
}

// BuildClearSwitcherDockOpts builds chained set-option args resetting @ide_sw_docked_* metadata.
func BuildClearSwitcherDockOpts(swSess string, clearLabel bool) []string {
	target := "=" + swSess + ":"
	cmds := []string{
		"set-option", "-q", "-t", target, "@ide_sw_docked_pane", "",
		";",
		"set-option", "-q", "-t", target, "@ide_sw_docked_sess", "",
		";",
		"set-option", "-q", "-t", target, "@ide_sw_was_zoomed", "0",
		";",
		"set-option", "-q", "-t", target, "@ide_sw_zoomed_pane", "",
		";",
		"set-option", "-q", "-t", target, "@ide_sw_copy_pos", "",
		";",
		"set-option", "-q", "-t", target, "@ide_sw_ed_view", "",
	}
	if clearLabel {
		cmds = append(cmds, ";", "set-option", "-q", "-t", target, "@ide_sw_label", "")
	}
	return cmds
}

// SwapSpec parameterizes BuildDockSwapCmds.
type SwapSpec struct {
	SwSess     string
	SlotPane   string
	TargetSess string
	TargetPane string
	Label      string
	WasZoomed  bool
	ZoomedPane string
	HealedAI   bool
	CopyPos    string
	EdView     string
}

// BuildDockSwapCmds builds atomic swap-pane -d and metadata options docking TargetPane into SwSess.
func BuildDockSwapCmds(spec SwapSpec) []string {
	var cmds []string
	if spec.HealedAI {
		cmds = append(cmds,
			"set-option", "-q", "-t", "="+spec.TargetSess+":", "@ide_ai_pane", spec.TargetPane,
			";",
			"set-environment", "-t", "="+spec.TargetSess, "IDE_AI_PANE", spec.TargetPane,
			";",
		)
	}
	wz := "0"
	if spec.WasZoomed {
		wz = "1"
	}
	cmds = append(cmds,
		"set-option", "-p", "-q", "-t", spec.TargetPane, "@ide_owner_sess", spec.TargetSess,
		";",
		"set-option", "-p", "-q", "-t", spec.TargetPane, "@ide_sw_docked_by", spec.SwSess,
		";",
		"swap-pane", "-d", "-s", spec.SlotPane, "-t", spec.TargetPane,
		";",
		"set-option", "-q", "-t", "="+spec.TargetSess+":", "@ide_docked_in", spec.SwSess,
		";",
		"set-option", "-q", "-t", "="+spec.SwSess+":", "@ide_sw_docked_pane", spec.TargetPane,
		";",
		"set-option", "-q", "-t", "="+spec.SwSess+":", "@ide_sw_docked_sess", spec.TargetSess,
		";",
		"set-option", "-q", "-t", "="+spec.SwSess+":", "@ide_sw_selected_sess", spec.TargetSess,
		";",
		"set-option", "-q", "-t", "="+spec.SwSess+":", "@ide_sw_was_zoomed", wz,
		";",
		"set-option", "-q", "-t", "="+spec.SwSess+":", "@ide_sw_zoomed_pane", spec.ZoomedPane,
		";",
		"set-option", "-q", "-t", "="+spec.SwSess+":", "@ide_sw_copy_pos", spec.CopyPos,
		";",
		"set-option", "-q", "-t", "="+spec.SwSess+":", "@ide_sw_ed_view", spec.EdView,
		";",
		"set-option", "-q", "-t", "="+spec.SwSess+":", "@ide_sw_label", spec.Label,
	)
	return cmds
}

// PaneInfo summarizes a tmux pane for dock eligibility checks.
type PaneInfo struct {
	Sess        string
	WinID       string
	PaneActive  string
	WinZoomed   string
	Role        string
	DockedBy    string
	Placeholder string
}

// SessPaneBrief summarizes a pane owned by a session.
type SessPaneBrief struct {
	PaneID      string
	Role        string
	Placeholder string
}

// SelectDockableAIPane selects (targetPane, healedAI) refusing foreign or non-AI panes.
func SelectDockableAIPane(
	targetSess, recAI string,
	panesByID map[string]PaneInfo,
	sessPanes map[string][]SessPaneBrief,
) (string, bool) {
	if targetSess == "" {
		return "", false
	}
	if recAI != "" {
		if info, ok := panesByID[recAI]; ok {
			if constants.IsSwitcherSessionName(info.Sess) {
				return "", false
			}
			if info.Sess == targetSess && info.Role != "editor" && info.Role != "term" && info.Placeholder != "1" {
				return recAI, false
			}
		}
	}
	cands := sessPanes[targetSess]
	for _, c := range cands {
		if c.Role == "ai" && c.Placeholder != "1" {
			return c.PaneID, true
		}
	}
	hasAnyRole := false
	for _, c := range cands {
		if c.Placeholder != "1" && c.Role != "" {
			hasAnyRole = true
			break
		}
	}
	if recAI == "" && !hasAnyRole {
		for _, c := range cands {
			if c.Placeholder != "1" {
				return c.PaneID, true
			}
		}
	}
	return "", false
}

// PaneInSwitcherSession returns true if $TMUX_PANE resides inside swSess on the active server.
func PaneInSwitcherSession(tc *tmux.Client, swSess string) bool {
	if !constants.IsSwitcherSessionName(swSess) {
		return false
	}
	tmuxPane := strings.TrimSpace(os.Getenv("TMUX_PANE"))
	tmuxEnv := strings.TrimSpace(os.Getenv("TMUX"))
	if tmuxPane == "" || tmuxEnv == "" {
		return false
	}
	parts := strings.Split(tmuxEnv, ",")
	if len(parts) < 3 {
		return false
	}
	serverPID := parts[len(parts)-2]
	info := tc.Out("display-message", "-p", "-t", tmuxPane, "#{pid}"+constants.TmuxSep+"#{session_name}")
	pid, sname, ok := strings.Cut(info, constants.TmuxSep)
	return ok && strings.TrimSpace(pid) == serverPID && strings.TrimSpace(sname) == swSess
}

// CallerSwitcherSession returns the active ai-sw-* session when called from or targeting a switcher popup.
func CallerSwitcherSession(tc *tmux.Client, targetArg string) string {
	if constants.IsSwitcherSessionName(targetArg) {
		if tc.SessionExists(targetArg) {
			return targetArg
		}
		return ""
	}
	if envSw := strings.TrimSpace(os.Getenv("IDE_SWITCHER_SESSION")); targetArg == "" &&
		constants.IsSwitcherSessionName(envSw) && tc.SessionExists(envSw) {
		return envSw
	}
	tmuxPane := strings.TrimSpace(os.Getenv("TMUX_PANE"))
	tmuxEnv := strings.TrimSpace(os.Getenv("TMUX"))
	if tmuxPane != "" && tmuxEnv != "" {
		parts := strings.Split(tmuxEnv, ",")
		if len(parts) >= 3 {
			info := tc.Out("display-message", "-p", "-t", tmuxPane, strings.Join([]string{
				"#{pid}", "#{session_name}", "#{@ide_sw_docked_sess}", "#{@ide_sw_selected_sess}",
			}, constants.TmuxSep))
			if strings.Contains(info, constants.TmuxSep) {
				p := shellutil.SplitPad(info, constants.TmuxSep, 4)
				pid, sname := strings.TrimSpace(p[0]), strings.TrimSpace(p[1])
				dockedS, selS := strings.TrimSpace(p[2]), strings.TrimSpace(p[3])
				if pid == parts[len(parts)-2] && constants.IsSwitcherSessionName(sname) {
					if targetArg == "" {
						return sname
					}
					rt := tc.ResolveTargetSession(targetArg)
					if rt == dockedS || rt == selS {
						return sname
					}
				}
			}
		}
	}
	if targetArg == "" {
		if ideCl := strings.TrimSpace(os.Getenv("IDE_CLIENT")); ideCl != "" && !strings.HasPrefix(ideCl, "#{") {
			clSess := strings.TrimSpace(tc.Out("display-message", "-p", "-c", ideCl, "#{session_name}"))
			if constants.IsSwitcherSessionName(clSess) {
				return clSess
			}
		}
	}
	return ""
}

func spawnReplacementSlotPane(tc *tmux.Client, swSess, fzfPane string) string {
	newSlot := strings.TrimSpace(tc.Out("split-window", "-d", "-h", "-P", "-F", "#{pane_id}",
		"-t", fzfPane, "-l", "56%", SwitcherPlaceholderCmd()))
	if newSlot != "" {
		tc.Runner.Run(
			"set-option", "-p", "-q", "-t", newSlot, "@ide_sw_placeholder", "1",
			";",
			"set-option", "-q", "-t", "="+swSess+":", "@ide_sw_slot_pane", newSlot,
		)
	}
	return newSlot
}

// UndockSwitcherSession restores any docked IDE pane inside swSess back to its home workspace.
func UndockSwitcherSession(tc *tmux.Client, swSess string) string {
	var res string
	if !constants.IsSwitcherSessionName(swSess) {
		return ""
	}
	WithSwitcherLock(swSess, "", func(_ func() bool) {
		res = undockSwitcherLocked(tc, swSess)
	})
	return res
}

func undockSwitcherLocked(tc *tmux.Client, swSess string) string {
	info := tc.Out("display-message", "-p", "-t", "="+swSess+":", strings.Join([]string{
		"#{@ide_switcher}", "#{@ide_sw_fzf_pane}", "#{@ide_sw_slot_pane}",
		"#{@ide_sw_docked_pane}", "#{@ide_sw_docked_sess}", "#{@ide_sw_was_zoomed}",
		"#{@ide_sw_zoomed_pane}", "#{@ide_sw_copy_pos}", "#{@ide_sw_ed_view}",
		"#{window_id}", "#{window_zoomed_flag}",
	}, constants.TmuxSep))
	if !strings.Contains(info, constants.TmuxSep) {
		return ""
	}
	p := shellutil.SplitPad(info, constants.TmuxSep, 11)
	isSw, fzfPane, slotPane, dockedPane, dockedSess, wasZoomed, zoomedPane, savedCopyPos, savedEdView, swWin, swZoom :=
		strings.TrimSpace(p[0]), strings.TrimSpace(p[1]), strings.TrimSpace(p[2]),
		strings.TrimSpace(p[3]), strings.TrimSpace(p[4]), strings.TrimSpace(p[5]),
		strings.TrimSpace(p[6]), strings.TrimSpace(p[7]), strings.TrimSpace(p[8]),
		strings.TrimSpace(p[9]), strings.TrimSpace(p[10])
	if isSw != "1" || dockedPane == "" {
		return ""
	}

	type loc struct{ sess, win string }
	type copySt struct{ inMode, pos string }
	paneLoc := make(map[string]loc)
	paneCopy := make(map[string]copySt)
	sessPaneCounts := make(map[string]int)

	pOut := tc.Out("list-panes", "-a", "-F", strings.Join([]string{
		"#{pane_id}", "#{session_name}", "#{window_id}", "#{pane_in_mode}", "#{scroll_position}",
	}, constants.TmuxSep))
	for _, ln := range strings.Split(pOut, "\n") {
		lp := strings.Split(ln, constants.TmuxSep)
		if len(lp) >= 3 && lp[0] != "" {
			paneLoc[lp[0]] = loc{lp[1], lp[2]}
			if len(lp) >= 5 {
				paneCopy[lp[0]] = copySt{strings.TrimSpace(lp[3]), strings.TrimSpace(lp[4])}
			}
			sessPaneCounts[lp[1]]++
		}
	}

	dockedLoc, hasDocked := paneLoc[dockedPane]
	slotLoc, hasSlot := loc{}, false
	if slotPane != "" {
		slotLoc, hasSlot = paneLoc[slotPane]
	}
	clearSwOpts := BuildClearSwitcherDockOpts(swSess, false)
	curCopy := paneCopy[dockedPane]
	effCopyPos := ""
	if curCopy.inMode == "1" {
		if n, err := strconv.Atoi(curCopy.pos); err == nil && n > 0 {
			effCopyPos = curCopy.pos
		} else {
			effCopyPos = savedCopyPos
		}
	}

	if hasDocked && hasSlot {
		var cmds []string
		if dockedLoc.sess == swSess && slotLoc.sess != swSess {
			if swZoom == "1" && swWin != "" {
				cmds = append(cmds, "resize-pane", "-Z", "-t", swWin, ";")
			}
			cmds = append(cmds, "swap-pane", "-d", "-s", dockedPane, "-t", slotPane, ";")
		} else if dockedLoc.sess != swSess && slotLoc.sess != swSess && sessPaneCounts[slotLoc.sess] > 1 {
			if fl, ok := paneLoc[fzfPane]; ok && fl.sess == swSess {
				if swZoom == "1" && swWin != "" {
					cmds = append(cmds, "resize-pane", "-Z", "-t", swWin, ";")
				}
				cmds = append(cmds, "join-pane", "-d", "-h", "-l", "56%", "-s", slotPane, "-t", fzfPane, ";")
			} else {
				cmds = append(cmds, "kill-pane", "-t", slotPane, ";")
			}
		}
		cmds = append(cmds, "set-option", "-p", "-q", "-u", "-t", dockedPane, "@ide_sw_docked_by", ";")
		if dockedSess != "" && sessPaneCounts[dockedSess] > 0 {
			cmds = append(cmds, "set-option", "-q", "-u", "-t", "="+dockedSess+":", "@ide_docked_in", ";")
		}
		cmds = append(cmds, clearSwOpts...)
		tc.Runner.Run(cmds...)
		if effCopyPos != "" {
			restoreCopyScrollPos(tc, dockedPane, effCopyPos)
		}
		if wasZoomed == "1" && zoomedPane != "" {
			if _, ok := paneLoc[zoomedPane]; ok {
				if tc.Out("display-message", "-p", "-t", zoomedPane, "#{window_zoomed_flag}") == "0" {
					tc.Runner.Run("resize-pane", "-Z", "-t", zoomedPane)
				}
				if zoomedPane != dockedPane && dockedSess != "" {
					restoreZoomedEditorView(tc, dockedSess, savedEdView, "")
				}
			}
		}
		return dockedSess
	}

	if !hasDocked && hasSlot {
		cmdsB := append([]string{}, clearSwOpts...)
		if dockedSess != "" && sessPaneCounts[dockedSess] > 0 {
			cmdsB = append(cmdsB, ";", "set-option", "-q", "-u", "-t", "="+dockedSess+":", "@ide_docked_in")
		}
		tc.Runner.Run(cmdsB...)
		if fl, ok := paneLoc[fzfPane]; ok && fl.sess == swSess {
			if swZoom == "1" && swWin != "" {
				tc.Runner.Run("resize-pane", "-Z", "-t", swWin)
			}
			spawnReplacementSlotPane(tc, swSess, fzfPane)
		}
		slotOwner := slotLoc.sess
		deadReset := []tmux.IdeVarPair{
			{Opt: "@ide_ai_parked", Env: "IDE_AI_PARKED", Val: "0"},
			{Opt: "@ide_ai_state", Env: "IDE_AI_STATE", Val: ""},
			{Opt: "@ide_ai_attn", Env: "IDE_AI_ATTN", Val: "0"},
			{Opt: "@ide_ai_attn_ts", Env: "IDE_AI_ATTN_TS", Val: ""},
			{Opt: "@ide_ai_state_ts", Env: "IDE_AI_STATE_TS", Val: ""},
			{Opt: "@ide_ai_msg", Env: "IDE_AI_MSG", Val: ""},
		}
		if sessPaneCounts[slotOwner] > 1 {
			tc.Runner.Run("kill-pane", "-t", slotPane)
			tc.SetIdeVars(slotOwner, deadReset)
			if wasZoomed == "1" && zoomedPane != "" && zoomedPane != dockedPane {
				if _, ok := paneLoc[zoomedPane]; ok {
					if tc.Out("display-message", "-p", "-t", zoomedPane, "#{window_zoomed_flag}") == "0" {
						tc.Runner.Run("resize-pane", "-Z", "-t", zoomedPane)
					}
				}
			}
		} else {
			initR := tc.GetIdeVar(slotOwner, "@ide_initial_root", "IDE_INITIAL_ROOT")
			wd := tc.GetIdeVar(slotOwner, "@ide_workdir", "IDE_WORKDIR")
			if wd == "" {
				wd = initR
			}
			if wd == "" {
				wd = envpath.SafeGetwd()
			}
			if initR == "" {
				initR = wd
			}
			aiC := tc.GetIdeVar(slotOwner, "@ide_ai_cli", "IDE_AI_CLI")
			if aiC == "" {
				aiC = "agy"
			}
			edS := tc.GetIdeVar(slotOwner, "@ide_socket", "NVIM_IDE_SOCKET")
			edP := tc.GetIdeVar(slotOwner, "@ide_editor_pane", "NVIM_IDE_PANE")
			respArgs := []string{
				"set-option", "-p", "-q", "-u", "-t", slotPane, "@ide_sw_placeholder",
				";",
				"set-option", "-p", "-q", "-t", slotPane, "@ide_role", "ai",
				";",
				"set-option", "-p", "-q", "-t", slotPane, "@ide_owner_sess", slotOwner,
				";",
				"respawn-pane", "-k", "-t", slotPane, "-c", wd,
				"-e", "IDE_SESSION=" + slotOwner,
				"-e", "IDE_AI_CLI=" + aiC,
				"-e", "IDE_INITIAL_ROOT=" + initR,
				"-e", "FORCE_HYPERLINK=1",
			}
			if edS != "" {
				respArgs = append(respArgs, "-e", "NVIM_IDE_SOCKET="+edS)
			}
			if edP != "" {
				respArgs = append(respArgs, "-e", "NVIM_IDE_PANE="+edP)
			}
			respArgs = append(respArgs, "exec "+shellutil.ShellQuote(userLoginShell(tc))+" -l")
			tc.Runner.Run(respArgs...)
			aiPair := []tmux.IdeVarPair{{Opt: "@ide_ai_pane", Env: "IDE_AI_PANE", Val: slotPane}}
			tc.SetIdeVars(slotOwner, append(aiPair, deadReset...))
		}
		return dockedSess
	}

	if hasDocked && !hasSlot {
		if dockedLoc.sess == swSess {
			if dockedSess != "" && sessPaneCounts[dockedSess] > 0 {
				if swZoom == "1" && swWin != "" {
					tc.Runner.Run("resize-pane", "-Z", "-t", swWin)
				}
				if fl, ok := paneLoc[fzfPane]; ok && fl.sess == swSess {
					spawnReplacementSlotPane(tc, swSess, fzfPane)
				}
				wasParked := strings.TrimSpace(tc.GetIdeVar(dockedSess, "@ide_ai_parked", "IDE_AI_PARKED")) == "1"
				if wasParked {
					tc.Runner.Run("break-pane", "-d", "-s", dockedPane, "-t", "="+dockedSess+":", "-n", "_ide_park_ai")
					pkWin := strings.TrimSpace(tc.Out("display-message", "-p", "-t", dockedPane, "#{window_id}"))
					if pkWin != "" {
						tc.Runner.Run(
							"set-option", "-w", "-t", pkWin, "automatic-rename", "off", ";",
							"set-option", "-w", "-t", pkWin, "allow-rename", "off",
						)
					}
				} else {
					edP := strings.TrimSpace(tc.GetIdeVar(dockedSess, "@ide_editor_pane", "NVIM_IDE_PANE"))
					tmP := strings.TrimSpace(tc.GetIdeVar(dockedSess, "@ide_term_pane", "IDE_TERM_PANE"))
					mainWin := tc.ResolveMainWin(dockedSess, edP, "", tmP)
					homeZoomP := ""
					if mainWin != "" {
						mainZoomed := strings.TrimSpace(
							tc.Out("display-message", "-p", "-t", mainWin, "#{window_zoomed_flag}"),
						)
						if mainZoomed == "1" {
							homeZoomP = strings.TrimSpace(tc.Out("display-message", "-p", "-t", mainWin, "#{pane_id}"))
							tc.Runner.Run("resize-pane", "-Z", "-t", mainWin)
						}
						edBefore := strings.TrimSpace(
							tc.GetIdeVar(dockedSess, "@ide_editor_before", "IDE_EDITOR_BEFORE"),
						) == "1"
						if edP != "" && tc.PaneInWin(edP, mainWin) {
							if edBefore {
								tc.Runner.Run("join-pane", "-d", "-h", "-l", "50%", "-s", dockedPane, "-t", edP)
							} else {
								tc.Runner.Run("join-pane", "-d", "-b", "-h", "-l", "50%", "-s", dockedPane, "-t", edP)
							}
						} else {
							tc.Runner.Run(
								"join-pane", "-d", "-b", "-f", "-v", "-l", "75%",
								"-s", dockedPane, "-t", mainWin,
							)
						}
					} else {
						tc.Runner.Run("join-pane", "-d", "-b", "-h", "-s", dockedPane, "-t", "="+dockedSess+":")
					}
					wantZ := homeZoomP
					if wasZoomed == "1" && zoomedPane != "" {
						wantZ = zoomedPane
					}
					if wantZ != "" {
						zFlag := strings.TrimSpace(
							tc.Out("display-message", "-p", "-t", wantZ, "#{window_zoomed_flag}"),
						)
						if zFlag == "0" {
							tc.Runner.Run("resize-pane", "-Z", "-t", wantZ)
						}
					}
				}
				cmds := []string{
					"set-option", "-p", "-q", "-u", "-t", dockedPane, "@ide_sw_docked_by",
					";",
					"set-option", "-q", "-u", "-t", "=" + dockedSess + ":", "@ide_docked_in",
					";",
				}
				cmds = append(cmds, clearSwOpts...)
				tc.Runner.Run(cmds...)
			} else {
				cmds := []string{
					"respawn-pane", "-k", "-t", dockedPane, SwitcherPlaceholderCmd(),
					";",
					"set-option", "-p", "-q", "-t", dockedPane, "@ide_sw_placeholder", "1",
					";",
					"set-option", "-p", "-q", "-u", "-t", dockedPane, "@ide_role",
					";",
					"set-option", "-p", "-q", "-u", "-t", dockedPane, "@ide_owner_sess",
					";",
					"set-option", "-p", "-q", "-u", "-t", dockedPane, "@ide_sw_docked_by",
					";",
					"set-option", "-q", "-t", "=" + swSess + ":", "@ide_sw_slot_pane", dockedPane,
					";",
				}
				cmds = append(cmds, clearSwOpts...)
				tc.Runner.Run(cmds...)
			}
		} else {
			cmdsC2 := append([]string{
				"set-option", "-p", "-q", "-u", "-t", dockedPane, "@ide_sw_docked_by", ";",
			}, clearSwOpts...)
			if dockedSess != "" && sessPaneCounts[dockedSess] > 0 {
				cmdsC2 = append(cmdsC2, ";", "set-option", "-q", "-u", "-t", "="+dockedSess+":", "@ide_docked_in")
			}
			tc.Runner.Run(cmdsC2...)
			if fl, ok := paneLoc[fzfPane]; ok && fl.sess == swSess {
				spawnReplacementSlotPane(tc, swSess, fzfPane)
			}
		}
		return dockedSess
	}

	cmdsD := append([]string{}, clearSwOpts...)
	if dockedSess != "" && sessPaneCounts[dockedSess] > 0 {
		cmdsD = append(cmdsD, ";", "set-option", "-q", "-u", "-t", "="+dockedSess+":", "@ide_docked_in")
	}
	tc.Runner.Run(cmdsD...)
	if fl, ok := paneLoc[fzfPane]; ok && fl.sess == swSess {
		spawnReplacementSlotPane(tc, swSess, fzfPane)
	}
	return dockedSess
}
