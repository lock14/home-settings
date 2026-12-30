// Package switcher implements the interactive two-pane ai-sw-* workspace
// switcher popup session, single-round-trip topology snapshot, and fzf wiring.
package switcher

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/lock14/home-settings/internal/constants"
	"github.com/lock14/home-settings/internal/dock"
	"github.com/lock14/home-settings/internal/fleet"
	"github.com/lock14/home-settings/internal/hooks"
	"github.com/lock14/home-settings/internal/keymap"
	"github.com/lock14/home-settings/internal/preview"
	"github.com/lock14/home-settings/internal/shellutil"
	"github.com/lock14/home-settings/internal/theme"
	"github.com/lock14/home-settings/internal/tmux"
	"github.com/lock14/home-settings/internal/tty"
)

// SideBySideMinCols is the minimum terminal width for two-pane side-by-side switcher mode.
const SideBySideMinCols = 90

// PopupSessRe matches ephemeral popup session names (ai-* or agy-*).
var PopupSessRe = regexp.MustCompile(`^(ai|agy)-`)

var popupForwardEnvVars = []string{
	"IDE_WORKSPACE_PARENT",
	"IDE_WORKSPACE_DIRS",
	"IDE_LINK_RULES",
	"IDE_CREATE_TIMEOUT",
	"IDE_ORIGIN_SESSION",
	"IDE_NEW_SOURCE_DIR",
	"IDE_FZF_BIN",
	"IDE_ZOXIDE_BIN",
	"IDE_PREVIEW_INTERVAL",
	"IDE_NERD_FONTS",
	"IDE_ASCII",
	"NO_COLOR",
	"NO_MOTION",
	"REDUCE_MOTION",
	"COLORTERM",
	"FZF_DEFAULT_OPTS_FILE",
	"_ZO_DATA_DIR",
	"XDG_CONFIG_HOME",
	"XDG_CACHE_HOME",
	"XDG_DATA_HOME",
}

var (
	fzfResizeMu    sync.RWMutex
	fzfResizeCache = make(map[string]bool)
)

// BuildPopupEnv builds shell-quoted KEY=VAL assignments for tmux display-popup.
func BuildPopupEnv(clientName string, forwardAICLI bool) []string {
	popupEnv := []string{"IDE_IN_POPUP=1", "IDE_CLIENT=" + shellutil.ShellQuote(clientName)}
	fwd := popupForwardEnvVars
	if forwardAICLI {
		fwd = append(append([]string(nil), popupForwardEnvVars...), "IDE_AI_CLI")
	}
	for _, k := range fwd {
		if v := os.Getenv(k); v != "" {
			popupEnv = append(popupEnv, k+"="+shellutil.ShellQuote(v))
		}
	}
	return popupEnv
}

// MaybeReenterInTmuxPopup re-invokes innerArgs inside tmux display-popup when running inside tmux.
// Returns (exitCode, handled).
func MaybeReenterInTmuxPopup(
	tc *tmux.Client,
	originSess, curSess, fzfBin string,
	forwardAICLI bool,
	innerArgs []string,
	clientNameHint *string,
) (int, bool) {
	if os.Getenv("TMUX") == "" || os.Getenv("IDE_IN_POPUP") == "1" || os.Getenv("IDE_NO_POPUP") == "1" {
		return 0, false
	}
	var clientName string
	if clientNameHint != nil {
		clientName = *clientNameHint
	} else {
		clientName = tc.ResolveActiveClient(shellutil.FirstNonEmpty(originSess, curSess))
		var rawCur string
		if clientName != "" {
			rawCur = tc.Out("display-message", "-p", "-c", clientName, "#{session_name}")
		} else {
			rawCur = shellutil.FirstNonEmpty(originSess, tc.Out("display-message", "-p", "#{session_name}"))
		}
		if PopupSessRe.MatchString(rawCur) {
			if clientName != "" {
				tc.Runner.Run("detach-client", "-t", clientName)
			} else {
				tc.Runner.Run("detach-client")
			}
			return 0, true
		}
	}
	if clientName != "" && fzfBin != "" {
		popupEnv := BuildPopupEnv(clientName, forwardAICLI)
		parts := append([]string{"env"}, popupEnv...)
		parts = append(parts, innerArgs...)
		innerCmd := strings.Join(parts, " ")
		_, rc := tc.Runner.Run("display-popup", "-c", clientName, "-E", "-w", "88%", "-h", "80%", innerCmd)
		if rc == 0 || !tty.IsCharTTY(os.Stdin) {
			if rc == 0 || rc == 130 {
				return 0, true
			}
			return rc, true
		}
	}
	return 0, false
}

// LaunchPickedWorkspace spawns or updates the IDE workspace for chosenDir and switches/attaches unless detachOnly.
func LaunchPickedWorkspace(
	tc *tmux.Client,
	chosenDir, ideSelf, originSess, layoutMode, aiCLI string,
	aiCLIFromFlag, detachOnly bool,
	sockPath string,
) int {
	resolvedDir := hooks.ResolveWorkspaceTarget(chosenDir)
	if resolvedDir == "" {
		resolvedDir, _ = filepath.Abs(chosenDir)
	}
	targetSess := hooks.SanitizeSessionName(resolvedDir)
	launchArgs := []string{"--detach"}
	if layoutMode == "2pane" {
		launchArgs = append(launchArgs, "--2pane")
	}
	if aiCLIFromFlag && aiCLI != "" {
		launchArgs = append(launchArgs, "--agent", aiCLI)
	}
	launchArgs = append(launchArgs, resolvedDir)

	var childEnv []string
	for _, kv := range os.Environ() {
		k, _, _ := strings.Cut(kv, "=")
		if k == "IDE_IN_POPUP" || k == "IDE_SWITCHER_SESSION" || k == "IDE_SWITCHER_RESULT" {
			continue
		}
		childEnv = append(childEnv, kv)
	}
	childEnv = append(childEnv, "IDE_WORKSPACE_RESOLVED=1")

	cmd := exec.Command(ideSelf, launchArgs...)
	cmd.Env = childEnv
	err := cmd.Run()
	launchRC := 0
	if err != nil {
		var ee *exec.ExitError
		if errors.As(err, &ee) {
			launchRC = ee.ExitCode()
		} else {
			launchRC = 1
		}
	}
	if detachOnly {
		if tc.SessionExists(targetSess) {
			return 0
		}
		return launchRC
	}
	if tc.SessionExists(targetSess) {
		rc := dock.SwitchOrAttachSession(tc, targetSess, originSess, sockPath)
		fleet.AckAISession(tc, []string{targetSess}, true, false, false)
		return rc
	}
	return launchRC
}

// FzfSupportsResizeBind returns true when fzf is >= 0.46.0 (supporting resize:refresh-preview and zero:).
func FzfSupportsResizeBind(fzfBin string, versionTextOverride *string) bool {
	cacheFile, cacheKey := "", ""
	versionText := ""
	if versionTextOverride != nil {
		versionText = *versionTextOverride
	} else {
		if filepath.Base(fzfBin) != "fzf" {
			return false
		}
		fzfResizeMu.RLock()
		cached, hasCached := fzfResizeCache[fzfBin]
		fzfResizeMu.RUnlock()
		if hasCached {
			return cached
		}
		normBin := filepath.ToSlash(fzfBin)
		realP, err := filepath.EvalSymlinks(fzfBin)
		if err != nil {
			realP = fzfBin
		}
		if !strings.Contains(normBin, "/mise/shims/") && filepath.Base(realP) != "mise" {
			if st, serr := os.Stat(realP); serr == nil {
				ino := uint64(0)
				if sys, ok := st.Sys().(*syscall.Stat_t); ok {
					ino = sys.Ino
				}
				xdgCache := os.Getenv("XDG_CACHE_HOME")
				if xdgCache == "" {
					home, _ := os.UserHomeDir()
					xdgCache = filepath.Join(home, ".cache")
				}
				cacheFile = filepath.Join(xdgCache, "home-settings", "fzf-cap.cache")
				cacheKey = fmt.Sprintf("%s\t%d\t%d\t%d\t", realP, ino, st.ModTime().UnixNano(), st.Size())
				if raw, rerr := os.ReadFile(cacheFile); rerr == nil {
					for _, ln := range strings.Split(string(raw), "\n") {
						if strings.HasPrefix(ln, cacheKey) {
							val := strings.TrimSpace(ln[len(cacheKey):]) == "1"
							fzfResizeMu.Lock()
							fzfResizeCache[fzfBin] = val
							fzfResizeMu.Unlock()
							return val
						}
					}
				}
			}
		}
		ctx, cancel := context.WithTimeout(context.Background(), 500*time.Millisecond)
		defer cancel()
		out, err := exec.CommandContext(ctx, fzfBin, "--version").Output()
		if err == nil {
			versionText = string(out)
		}
	}

	tok := strings.TrimLeft(strings.SplitN(strings.TrimSpace(versionText), " ", 2)[0], "v")
	parts := strings.Split(tok, ".")
	supported := false
	if len(parts) >= 2 {
		maj, e1 := strconv.Atoi(parts[0])
		min, e2 := strconv.Atoi(parts[1])
		if e1 == nil && e2 == nil {
			supported = maj > 0 || (maj == 0 && min >= 46)
		}
	}
	if fzfBin != "" && filepath.Base(fzfBin) == "fzf" {
		fzfResizeMu.Lock()
		fzfResizeCache[fzfBin] = supported
		fzfResizeMu.Unlock()
		if cacheFile != "" && cacheKey != "" {
			tmpC := fmt.Sprintf("%s.tmp.%d", cacheFile, os.Getpid())
			_ = os.MkdirAll(filepath.Dir(cacheFile), 0o700)
			bit := "0"
			if supported {
				bit = "1"
			}
			if os.WriteFile(tmpC, []byte(cacheKey+bit+"\n"), 0o600) == nil {
				if os.Rename(tmpC, cacheFile) != nil {
					_ = os.Remove(tmpC)
				}
			}
		}
	}
	return supported
}

// HandleSwitcherOp handles event-driven switcher pane hooks (focus, focus-ai, zero, zero-check, cleanup).
func HandleSwitcherOp(tc *tmux.Client, op, swSess string) int {
	if !constants.IsSwitcherSessionName(swSess) {
		return 0
	}
	normOp := strings.ToLower(strings.TrimSpace(op))
	switch normOp {
	case "cleanup":
		for i := 0; i < 10; i++ {
			time.Sleep(50 * time.Millisecond)
			att := strings.TrimSpace(tc.Out("display-message", "-p", "-t", "="+swSess+":", "#{session_attached}"))
			if !tc.SessionExists(swSess) || (att != "" && att != "0") {
				break
			}
			if !dock.SwitcherOwnerAlive(tc, swSess) {
				dock.CleanupSwitcherSession(tc, swSess)
				break
			}
		}
		return 0

	case "zero", "zero-check":
		_, swCl, swRF := tc.ResolveSwitcherContext(swSess)
		swDir := ""
		if swRF != "" {
			swDir = filepath.Dir(swRF)
		}
		if normOp == "zero" && swDir != "" {
			if _, err := os.Stat(filepath.Join(swDir, "rows.loaded")); err != nil {
				return 0
			}
			if _, err := os.Stat(filepath.Join(swDir, "zero.pending")); err != nil {
				return 0
			}
		}
		if swDir != "" {
			for _, fn := range []string{"seed.ans", "seed.ans.1", "seed.ans.meta.json"} {
				_ = os.Remove(filepath.Join(swDir, fn))
			}
		}
		if normOp == "zero" {
			dock.UndockSwitcherSession(tc, swSess)
			slotTarget := strings.TrimSpace(tc.Out("show-options", "-qv", "-t", "="+swSess+":", "@ide_sw_slot_pane"))
			if slotTarget == "" {
				slotTarget = "=" + swSess + ":"
			}
			slotTTY := strings.TrimSpace(tc.Out(
				"display-message", "-p", "-t", slotTarget,
				"#{?#{==:#{@ide_sw_placeholder},1},#{pane_tty},}",
			))
			tc.Runner.Run(
				"set-option", "-q", "-t", "="+swSess+":", "@ide_sw_selected_sess", "",
				";",
				"set-option", "-q", "-t", "="+swSess+":", "@ide_sw_label", "",
			)
			if slotTTY != "" {
				openFlags := syscall.O_WRONLY | syscall.O_NOCTTY | syscall.O_NONBLOCK | syscall.O_CLOEXEC
				if fd, err := syscall.Open(slotTTY, openFlags, 0); err == nil {
					_, _ = syscall.Write(fd, []byte("\x1b[?25l\x1b[H\x1b[2J"))
					_ = syscall.Close(fd)
				}
			}
		}
		remIde, serverUp := fleet.ListIdeSessionsWithServerStatus(tc)
		if serverUp && len(remIde) == 0 {
			dock.CloseSwitcherSession(tc, swSess, dock.CloseSwitcherOpts{Action: "none", ResFileHint: swRF})
			if swCl != "" {
				tc.Runner.Run("display-message", "-c", swCl, "No active IDE sessions.")
			}
		}
		return 0

	case "focus-ai":
		rawAI := tc.Out("display-message", "-p", "-t", "="+swSess+":", strings.Join([]string{
			"#{@ide_sw_docked_pane}", "#{@ide_sw_docked_sess}", "#{@ide_sw_selected_sess}",
			"#{@ide_sw_slot_pane}", "#{@ide_sw_mode}", "#{@ide_sw_done}",
		}, constants.TmuxSep))
		if strings.Contains(rawAI, constants.TmuxSep) {
			p := shellutil.SplitPadTrim(rawAI, constants.TmuxSep, 6)
			dp, ds, selS, sp, swM, swDone := p[0], p[1], p[2], p[3], p[4], p[5]
			if swM != "new" && swDone != "1" {
				wantS := shellutil.FirstNonEmpty(ds, selS)
				if (dp == "" || !tc.PaneExists(dp)) && wantS != "" {
					if dock.SessionIntoSwitcher(tc, swSess, wantS, nil) {
						dp = strings.TrimSpace(
							tc.Out("show-options", "-qv", "-t", "="+swSess+":", "@ide_sw_docked_pane"),
						)
						sp = strings.TrimSpace(tc.Out("show-options", "-qv", "-t", "="+swSess+":", "@ide_sw_slot_pane"))
						ds = wantS
					}
				}
				if strings.TrimSpace(tc.Out("show-options", "-qv", "-t", "="+swSess+":", "@ide_sw_done")) == "1" {
					return 0
				}
				if dp != "" && !tc.PaneExists(dp) {
					dock.UndockSwitcherSession(tc, swSess)
					return 0
				}
				candP := dp
				if candP == "" {
					candP = sp
				}
				targetP := ""
				if candP != "" {
					candSess := strings.TrimSpace(
						tc.Out("display-message", "-p", "-t", candP, "#{session_name}"),
					)
					if candSess == swSess {
						targetP = candP
					}
				}
				if targetP != "" {
					tc.Runner.Run(
						"set-option", "-q", "-t", "="+swSess+":", "@ide_sw_visited_ai", "1",
						";",
						"select-pane", "-t", targetP,
					)
					if dp != "" && targetP == dp && ds != "" {
						fleet.AckAISession(tc, []string{ds}, true, true, true)
					}
				} else if dp != "" && !tc.PaneExists(dp) {
					dock.UndockSwitcherSession(tc, swSess)
				}
			}
		}
		return 0

	case "focus":
		rawFoc := tc.Out("display-message", "-p", "-t", "="+swSess+":", strings.Join([]string{
			"#{pane_id}", "#{@ide_sw_fzf_pane}", "#{@ide_sw_docked_pane}", "#{@ide_sw_docked_sess}",
			"#{@ide_sw_selected_sess}", "#{@ide_sw_visited_ai}", "#{@ide_sw_mode}", "#{@ide_sw_done}",
		}, constants.TmuxSep))
		if !strings.Contains(rawFoc, constants.TmuxSep) {
			return 0
		}
		p := shellutil.SplitPadTrim(rawFoc, constants.TmuxSep, 8)
		actP, fzfP, dockedP, dockedS, selS, visitedAI, swMode, swDone := p[0], p[1], p[2], p[3], p[4], p[5], p[6], p[7]
		if swMode == "new" || swDone == "1" {
			return 0
		}
		if dockedP != "" && !tc.PaneExists(dockedP) {
			if undockedS := dock.UndockSwitcherSession(tc, swSess); undockedS != "" {
				previewS := shellutil.FirstNonEmpty(selS, undockedS, dockedS)
				if previewS != "" && swMode == "sessions" {
					preview.SyncSwitcherSlotPreview(tc, swSess, previewS, nil, "")
				}
				tc.Runner.Run("set-option", "-q", "-t", "="+swSess+":", "@ide_sw_visited_ai", "0")
				if fzfP != "" && tc.PaneExists(fzfP) {
					tc.Runner.Run("send-keys", "-t", fzfP, "C-r")
				}
			}
			return 0
		}
		if fzfP != "" && actP != fzfP {
			wantS := shellutil.FirstNonEmpty(dockedS, selS)
			if (dockedP == "" || !tc.PaneExists(dockedP)) && wantS != "" {
				if dock.SessionIntoSwitcher(tc, swSess, wantS, nil) {
					dockedP = strings.TrimSpace(
						tc.Out("show-options", "-qv", "-t", "="+swSess+":", "@ide_sw_docked_pane"),
					)
					dockedS = wantS
					if dockedP != "" && tc.PaneExists(dockedP) {
						tc.Runner.Run("select-pane", "-t", dockedP)
					}
				}
			}
			if dockedP != "" && dockedS != "" {
				tc.Runner.Run("set-option", "-q", "-t", "="+swSess+":", "@ide_sw_visited_ai", "1")
				fleet.AckAISession(tc, []string{dockedS}, true, true, true)
			}
		} else if fzfP != "" && actP == fzfP && swMode == "sessions" {
			undockedS := ""
			if dockedP != "" {
				undockedS = dock.UndockSwitcherSession(tc, swSess)
			}
			previewS := shellutil.FirstNonEmpty(selS, undockedS, dockedS)
			if previewS != "" && undockedS != "" {
				preview.SyncSwitcherSlotPreview(tc, swSess, previewS, nil, "")
			}
			if undockedS != "" || (dockedP == "" && visitedAI == "1") {
				tc.Runner.Run("set-option", "-q", "-t", "="+swSess+":", "@ide_sw_visited_ai", "0")
				if tc.PaneExists(fzfP) {
					tc.Runner.Run("send-keys", "-t", fzfP, "C-r")
				}
			}
		}
		return 0
	}
	return 0
}

// SessionsFzfOpts configures BuildSessionsFzfArgs.
type SessionsFzfOpts struct {
	FzfBin              string
	IdeSelf             string
	CurSess             string
	HexMap              map[string]string
	SupportsModernBinds bool
	SwSess              string
	PaneH               int
	PaneW               int
	SeedSess            string
	SeedFile            string
	SwTmpDir            string
}

// BuildSessionsFzfArgs constructs the fzf argument vector for single-pane or 2-pane ai-sw-* session switching.
func BuildSessionsFzfArgs(o SessionsFzfOpts) []string {
	paneH := o.PaneH
	if paneH <= 0 {
		paneH = 32
	}
	paneW := o.PaneW
	if paneW <= 0 {
		paneW = 120
	}
	selfQ := shellutil.ShellQuote(o.IdeSelf)
	reloadCmd := selfQ + " _internal sessions-lines"
	if o.CurSess != "" {
		reloadCmd += " " + shellutil.ShellQuote(o.CurSess)
	}
	quitRHS := fmt.Sprintf("execute-silent(%s quit {+1})+reload(%s)", selfQ, reloadCmd)
	reloadRHS := fmt.Sprintf("reload(%s)", reloadCmd)
	ackRHS := fmt.Sprintf("execute-silent(%s ack {+1})+reload(%s)", selfQ, reloadCmd)
	openPRRHS := fmt.Sprintf("execute-silent(%s pr {1})", selfQ)
	helpRHS := fmt.Sprintf("execute(%s keys >/dev/tty </dev/tty)", selfQ)

	zeroClearPfx := ""
	if o.SwSess != "" && o.SwTmpDir != "" {
		zeroFlagQ := shellutil.ShellQuote(filepath.Join(o.SwTmpDir, "zero.pending"))
		zeroClearPfx = fmt.Sprintf("rm -f %s 2>/dev/null || :; ", zeroFlagQ)
	}
	var previewCmd string
	if o.SeedSess != "" && o.SeedFile != "" {
		seedSessQ := shellutil.ShellQuote(o.SeedSess)
		seedQ := shellutil.ShellQuote(o.SeedFile)
		seedUsedQ := shellutil.ShellQuote(o.SeedFile + ".1")
		seedMetaQ := shellutil.ShellQuote(o.SeedFile + ".meta.json")
		previewCmd = fmt.Sprintf(
			"%sif [ %s = {1} ] && mv -f %s %s 2>/dev/null; "+
				"then cat %s; IDE_PREVIEW_SEEDED=%s IDE_PREVIEW_WHILE_WORKING=1 "+
				"exec %s _internal session-preview --follow -- {1}; fi; "+
				"rm -f %s %s %s 2>/dev/null || :; "+
				"IDE_PREVIEW_WHILE_WORKING=1 exec %s _internal session-preview --follow -- {1}",
			zeroClearPfx, seedSessQ, seedQ, seedUsedQ, seedUsedQ, seedUsedQ, selfQ,
			seedQ, seedUsedQ, seedMetaQ, selfQ,
		)
	} else {
		previewCmd = fmt.Sprintf(
			"%sIDE_PREVIEW_WHILE_WORKING=1 exec %s _internal session-preview --follow -- {1}",
			zeroClearPfx, selfQ,
		)
	}

	var switcherExtraBinds []string
	var resizeBinds []string
	var previewWindowSpec string
	if o.SwSess != "" {
		swQ := shellutil.ShellQuote(o.SwSess)
		metaRows := paneH / 4
		if metaRows < 4 {
			metaRows = 4
		}
		if metaRows > 7 {
			metaRows = 7
		}
		previewWindowSpec = fmt.Sprintf("down:%d:wrap:noinfo", metaRows)
		focusAIRHS := fmt.Sprintf("execute-silent(%s _internal switcher-op focus-ai %s)", selfQ, swQ)
		switcherExtraBinds = append(switcherExtraBinds, keymap.BuildActionFzfBinds("focus_ai", focusAIRHS)...)
		if o.SupportsModernBinds {
			if o.SwTmpDir != "" {
				loadedQ := shellutil.ShellQuote(filepath.Join(o.SwTmpDir, "rows.loaded"))
				zeroFlagQ := shellutil.ShellQuote(filepath.Join(o.SwTmpDir, "zero.pending"))
				zeroBind := fmt.Sprintf(
					"--bind=zero:execute-silent(if [ -f %s ]; then "+
						": > %s; exec %s _internal switcher-op zero %s; fi)",
					loadedQ, zeroFlagQ, selfQ, swQ,
				)
				switcherExtraBinds = append(switcherExtraBinds, zeroBind)
			} else {
				switcherExtraBinds = append(switcherExtraBinds,
					fmt.Sprintf("--bind=zero:execute-silent(%s _internal switcher-op zero %s)", selfQ, swQ))
			}
		} else {
			quitRHS = fmt.Sprintf(
				"execute-silent(%s quit {+1}; %s _internal switcher-op zero-check %s)+reload(%s)",
				selfQ, selfQ, swQ, reloadCmd,
			)
			reloadRHS = fmt.Sprintf(
				"execute-silent(%s _internal switcher-op zero-check %s)+reload(%s)",
				selfQ, swQ, reloadCmd,
			)
		}
	} else {
		if paneW > 0 && paneW < SideBySideMinCols {
			previewWindowSpec = "down:50%:wrap:noinfo"
		} else {
			previewWindowSpec = "right:56%:wrap:noinfo"
		}
		if o.SupportsModernBinds {
			resizeBinds = []string{"--bind=resize:refresh-preview"}
		}
	}

	footerLabel := keymap.FormatSessionsFooterLabel(paneW, o.SwSess != "", keymap.UIHintSep())
	noMotion := os.Getenv("NO_MOTION") != "" || os.Getenv("REDUCE_MOTION") != ""
	spinnerHex := o.HexMap["CYAN"]
	if noMotion {
		spinnerHex = o.HexMap["BASE03"]
	}
	var colorLabelArgs []string
	tier := theme.DetectColorTier()
	if tier != "nocolor" && tier != "mono" && tier != "16color" {
		colorLabelArgs = []string{
			"--color=label:" + o.HexMap["BASE01"],
			fmt.Sprintf("--color=border:%s,separator:%s,gutter:%s,preview-bg:%s,spinner:%s",
				o.HexMap["BASE01"], o.HexMap["BASE01"], o.HexMap["BASE03"], o.HexMap["BASE03"], spinnerHex),
		}
	}

	args := []string{
		o.FzfBin,
		"--ansi",
		"--delimiter=\t",
		"--with-nth=2..",
		"--multi",
		"--layout=reverse",
		"--info=inline-right",
		"--no-scrollbar",
		"--prompt=" + keymap.SessionsPrompt,
		"--border=rounded",
		"--border-label=" + footerLabel,
		"--border-label-pos=bottom",
	}
	args = append(args, colorLabelArgs...)
	args = append(args, "--expect="+keymap.SessionsExpectSpec(o.SwSess != ""))
	args = append(args, keymap.BuildActionFzfBinds("close", "abort")...)
	args = append(args, "--bind=f12:refresh-preview")
	args = append(args, resizeBinds...)
	args = append(args, switcherExtraBinds...)
	args = append(args, keymap.BuildActionFzfBinds("reload", reloadRHS)...)
	args = append(args, keymap.BuildActionFzfBinds("help", helpRHS)...)
	args = append(args, keymap.BuildActionFzfBinds("ack", ackRHS)...)
	args = append(args, keymap.BuildActionFzfBinds("pr", openPRRHS)...)
	args = append(args, keymap.BuildActionFzfBinds("quit", quitRHS)...)
	args = append(args, "--preview="+previewCmd, "--preview-window="+previewWindowSpec)
	return args
}

// ParseFzfSessionOutput parses (pressed, selectedLine, ok) from fzf --expect stdout.
func ParseFzfSessionOutput(returncode int, rawOut string) (pressed, selectedLine string, ok bool) {
	var outLines []string
	if rawOut != "" {
		rawOut = strings.TrimSuffix(rawOut, "\n")
		for _, ln := range strings.Split(rawOut, "\n") {
			outLines = append(outLines, strings.TrimRight(ln, "\r"))
		}
	}
	firstKey := ""
	if len(outLines) > 0 {
		firstKey = strings.TrimSpace(outLines[0])
	}
	if (returncode != 0 && returncode != 1) ||
		(returncode == 1 && !keymap.NoMatchLauncherExpectKeys[firstKey] && firstKey != keymap.AgentModalKey) ||
		len(outLines) == 0 {
		return "", "", false
	}
	if keymap.AllSessionExpectKeys[firstKey] {
		sel := ""
		if len(outLines) > 1 {
			sel = outLines[1]
		}
		return firstKey, sel, true
	}
	return "", outLines[0], true
}
