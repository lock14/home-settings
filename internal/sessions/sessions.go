// Package sessions implements FIFO attention jumping, workspace directory
// discovery and fzf picking, launcher modal flows, and the ide switch entrypoint.
package sessions

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/lock14/home-settings/internal/ansi"
	"github.com/lock14/home-settings/internal/constants"
	"github.com/lock14/home-settings/internal/dock"
	"github.com/lock14/home-settings/internal/envpath"
	"github.com/lock14/home-settings/internal/fleet"
	"github.com/lock14/home-settings/internal/hooks"
	"github.com/lock14/home-settings/internal/keymap"
	"github.com/lock14/home-settings/internal/launcher"
	"github.com/lock14/home-settings/internal/layout"
	"github.com/lock14/home-settings/internal/preview"
	"github.com/lock14/home-settings/internal/shellutil"
	"github.com/lock14/home-settings/internal/switcher"
	"github.com/lock14/home-settings/internal/theme"
	"github.com/lock14/home-settings/internal/tmux"
	"github.com/lock14/home-settings/internal/tty"
)

const flipNewSentinel = "__IDE_FLIP_NEW__"

func notifyTmuxOrStdout(tc *tmux.Client, msg, clientName, sess string, stdout io.Writer) {
	if clientName != "" || os.Getenv("TMUX") != "" || os.Getenv("IDE_CLIENT") != "" {
		cl := clientName
		if cl == "" {
			cl = tc.ResolveActiveClient(sess)
		}
		if cl != "" {
			tc.Runner.Run("display-message", "-c", cl, msg)
		} else if sess != "" && tc.SessionExists(sess) {
			tc.Runner.Run("display-message", "-t", "="+sess+":", msg)
		} else {
			tc.Runner.Run("display-message", msg)
		}
		return
	}
	_, _ = fmt.Fprintln(stdout, msg)
}

// NextAttention jumps to the oldest IDE session awaiting AI attention (ATTN ahead of DONE in FIFO order).
func NextAttention(tc *tmux.Client, targetArg string, stdout, stderr io.Writer) int {
	swSess := dock.CallerSwitcherSession(tc, targetArg)
	swClient, swResFile, originSess := "", "", ""
	if swSess != "" {
		dockedS, sc, srf := tc.ResolveSwitcherContext(swSess)
		swClient, swResFile = sc, srf
		swOrigin := strings.TrimSpace(tc.Out("show-options", "-qv", "-t", "="+swSess+":", "@ide_sw_origin"))
		originSess = shellutil.FirstNonEmpty(swOrigin, dockedS)
	} else {
		resolvedArg := ""
		if targetArg != "" {
			resolvedArg = tc.ResolveTargetSession(targetArg)
		}
		if resolvedArg != "" && tc.SessionExists(resolvedArg) {
			originSess = resolvedArg
		} else {
			originSess = tc.CurrentIdeSession()
		}
	}

	entries := fleet.Classify(tc, false, originSess)
	var attnEntries []fleet.Entry
	for _, e := range entries {
		if e.NeedsAttn {
			attnEntries = append(attnEntries, e)
		}
	}
	if len(attnEntries) == 0 {
		fleet.RefreshTopbar(tc, false)
		if swSess != "" {
			if swClient != "" {
				tc.Runner.Run("display-message", "-c", swClient, "No IDE agents waiting for attention.")
			} else {
				tc.Runner.Run("display-message", "-t", "="+swSess+":", "No IDE agents waiting for attention.")
			}
		} else {
			notifyTmuxOrStdout(tc, "No IDE agents waiting for attention.", "", originSess, stdout)
		}
		return 0
	}

	oldest := attnEntries[0].Sess
	if swSess != "" {
		dock.CloseSwitcherSession(tc, swSess, dock.CloseSwitcherOpts{
			Action: "switch", Target: oldest, Pressed: "ctrl-a", ResFileHint: swResFile,
		})
		if swResFile == "" {
			layout.ToggleMainPane(tc, "focus-ai", oldest, layout.ToggleOpts{}, stderr)
			fleet.RefreshTopbar(tc, false)
			if swClient != "" {
				tc.Runner.Run("switch-client", "-c", swClient, "-t", "="+oldest)
			}
		}
		return 0
	}
	layout.ToggleMainPane(tc, "focus-ai", oldest, layout.ToggleOpts{}, stderr)
	fleet.RefreshTopbar(tc, false)
	return dock.SwitchOrAttachSession(tc, oldest, originSess, "")
}

// BuildSessionsLines builds "<session>\t<ansi_display>" rows for fzf `ide switch`.
func BuildSessionsLines(tc *tmux.Client, curSess string) []string {
	if curSess != "" && !tc.SessionExists(curSess) {
		curSess = ""
	}
	if curSess == "" {
		if cl := strings.TrimSpace(os.Getenv("IDE_CLIENT")); cl != "" && !strings.HasPrefix(cl, "#{") {
			cand := strings.TrimSpace(tc.Out("display-message", "-p", "-c", cl, "#{session_name}"))
			if cand != "" && tc.CheckIsIdeSession(cand) {
				curSess = cand
			}
		}
		if curSess == "" {
			curSess = tc.CurrentIdeSession()
		}
	}
	entries := fleet.Classify(tc, true, curSess)
	if len(entries) == 0 {
		return nil
	}
	_, esc := theme.LoadActivePalette()
	paneW, _ := strconv.Atoi(strings.TrimSpace(os.Getenv("IDE_SESSIONS_PANE_W")))
	if paneW < 0 {
		paneW = 0
	}
	return preview.FormatFleetSessionsLines(entries, esc, paneW)
}

// LaunchOpts parameterizes RunNewWorkspaceCommand, RunOpenDirPicker, and RunSessionsPicker.
type LaunchOpts struct {
	TargetArg     string
	IdeSelf       string
	LayoutMode    string
	AICLI         string
	AICLIFromFlag bool
	HadEnvAICLI   bool
	DetachOnly    bool
}

func withOriginEnv(effOrigin string, fn func()) {
	if effOrigin == "" {
		fn()
		return
	}
	prev, had := os.LookupEnv("IDE_ORIGIN_SESSION")
	_ = os.Setenv("IDE_ORIGIN_SESSION", effOrigin)
	defer func() {
		if !had {
			_ = os.Unsetenv("IDE_ORIGIN_SESSION")
		} else {
			_ = os.Setenv("IDE_ORIGIN_SESSION", prev)
		}
	}()
	fn()
}

func withNewSourceDirEnv(srcDir string, fn func()) {
	if srcDir == "" {
		fn()
		return
	}
	prev, had := os.LookupEnv("IDE_NEW_SOURCE_DIR")
	_ = os.Setenv("IDE_NEW_SOURCE_DIR", srcDir)
	defer func() {
		if !had {
			_ = os.Unsetenv("IDE_NEW_SOURCE_DIR")
		} else {
			_ = os.Setenv("IDE_NEW_SOURCE_DIR", prev)
		}
	}()
	fn()
}

func resolveNewSourceDir(tc *tmux.Client, originSess string) string {
	if raw := strings.TrimSpace(os.Getenv("IDE_NEW_SOURCE_DIR")); raw != "" {
		return raw
	}
	if originSess != "" {
		wd := shellutil.FirstNonEmpty(
			tc.GetIdeVar(originSess, "@ide_workdir", "IDE_WORKDIR"),
			tc.GetIdeVar(originSess, "@ide_initial_root", "IDE_INITIAL_ROOT"),
			strings.TrimSpace(tc.Out("display-message", "-p", "-t", "="+originSess+":", "#{pane_current_path}")),
		)
		if wd != "" {
			return wd
		}
	}
	return envpath.SafeGetwd()
}

// RunNewWorkspaceCommand creates a new workspace (`ide new [NAME]` or Alt+n) and launches IDE.
func RunNewWorkspaceCommand(tc *tmux.Client, o LaunchOpts, stderr io.Writer) int {
	originSess, curSess := resolvePopupOriginSession(tc, "")
	effOrigin := shellutil.FirstNonEmpty(originSess, curSess)
	srcDir := resolveNewSourceDir(tc, effOrigin)

	if o.TargetArg != "" {
		createdDir, createErr := hooks.CreateWorkspaceDirectoryFrom(o.TargetArg, srcDir, 0, true)
		if createErr != "" || createdDir == "" {
			if createErr == "" {
				createErr = "Failed to create workspace."
			}
			_, _ = fmt.Fprintf(stderr, "Error: %s\n", createErr)
			return 1
		}
		return switcher.LaunchPickedWorkspace(
			tc, createdDir, o.IdeSelf, effOrigin, o.LayoutMode, o.AICLI, o.AICLIFromFlag, o.DetachOnly, "",
		)
	}

	fzfBin := envpath.ResolveMiseToolBin("fzf", "", "IDE_FZF_BIN")
	if !o.DetachOnly {
		innerArgs := []string{shellutil.ShellQuote(o.IdeSelf), "new"}
		if o.LayoutMode == "2pane" {
			innerArgs = append(innerArgs, "--2pane")
		}
		if o.AICLIFromFlag && o.AICLI != "" {
			innerArgs = append(innerArgs, "--agent", shellutil.ShellQuote(o.AICLI))
		}
		var popupRC int
		var handled bool
		withOriginEnv(effOrigin, func() {
			withNewSourceDirEnv(srcDir, func() {
				fb := fzfBin
				if fb == "" {
					fb = "sh"
				}
				popupRC, handled = switcher.MaybeReenterInTmuxPopup(
					tc, originSess, curSess, fb, o.HadEnvAICLI, innerArgs, nil,
				)
			})
		})
		if handled {
			return popupRC
		}
	}

	if !isInteractiveSession() {
		_, _ = fmt.Fprintln(stderr, "Error: 'ide new' requires a workspace NAME or an interactive terminal.")
		return 1
	}

	hexMap, _ := theme.LoadActivePalette()
	env := buildTmuxFzfEnv(tc, hexMap)
	effInitAgent := shellutil.FirstNonEmpty(o.AICLI, os.Getenv("IDE_AI_CLI"), "agy")
	var flowRes *modalFlowResult
	withNewSourceDirEnv(srcDir, func() {
		flowRes = runLauncherModalFlow(
			tc, "new", fzfBin, env, o.IdeSelf, curSess,
			effInitAgent, shellutil.FirstNonEmpty(o.LayoutMode, "3pane"), false, "", "",
		)
	})
	if flowRes == nil {
		return 0
	}
	agentOverridden := o.AICLIFromFlag || flowRes.Agent != effInitAgent
	return switcher.LaunchPickedWorkspace(
		tc, flowRes.Dir, o.IdeSelf, effOrigin, flowRes.Layout, flowRes.Agent, agentOverridden, o.DetachOnly, "",
	)
}

// RunOpenDirPicker opens the interactive fzf existing-directory picker (`ide dir [QUERY]` or Alt+o).
func RunOpenDirPicker(tc *tmux.Client, o LaunchOpts, stderr io.Writer) int {
	originSess, curSess := resolvePopupOriginSession(tc, "")
	effOrigin := shellutil.FirstNonEmpty(originSess, curSess)
	fzfBin := envpath.ResolveMiseToolBin("fzf", "", "IDE_FZF_BIN")

	if !o.DetachOnly && fzfBin != "" {
		innerArgs := []string{shellutil.ShellQuote(o.IdeSelf), "dir"}
		if o.LayoutMode == "2pane" {
			innerArgs = append(innerArgs, "--2pane")
		}
		if o.AICLIFromFlag && o.AICLI != "" {
			innerArgs = append(innerArgs, "--agent", shellutil.ShellQuote(o.AICLI))
		}
		if o.TargetArg != "" {
			innerArgs = append(innerArgs, "--", shellutil.ShellQuote(o.TargetArg))
		}
		var popupRC int
		var handled bool
		withOriginEnv(effOrigin, func() {
			popupRC, handled = switcher.MaybeReenterInTmuxPopup(
				tc, originSess, curSess, fzfBin, o.HadEnvAICLI, innerArgs, nil,
			)
		})
		if handled {
			return popupRC
		}
	}

	if fzfBin == "" {
		_, _ = fmt.Fprintln(stderr, "Error: 'fzf' is required for 'ide dir'.")
		return 1
	}
	if !isInteractiveSession() && os.Getenv("IDE_FZF_BIN") == "" {
		_, _ = fmt.Fprintln(stderr, "Error: 'ide dir' requires an interactive terminal.")
		return 1
	}

	hexMap, _ := theme.LoadActivePalette()
	env := buildTmuxFzfEnv(tc, hexMap)
	effInitAgent := shellutil.FirstNonEmpty(o.AICLI, os.Getenv("IDE_AI_CLI"), "agy")
	flowRes := runLauncherModalFlow(
		tc, "dir", fzfBin, env, o.IdeSelf, curSess,
		effInitAgent, shellutil.FirstNonEmpty(o.LayoutMode, "3pane"), false, o.TargetArg, "",
	)
	if flowRes == nil {
		return 0
	}
	agentOverridden := o.AICLIFromFlag || flowRes.Agent != effInitAgent
	return switcher.LaunchPickedWorkspace(
		tc, flowRes.Dir, o.IdeSelf, effOrigin, flowRes.Layout, flowRes.Agent, agentOverridden, o.DetachOnly, "",
	)
}

// RunAgentCommand switches or restarts an IDE session's AI Agent CLI (`ide agent [<CLI>|restart] [SESSION]`).
func RunAgentCommand(tc *tmux.Client, cliArg, sessArg, ideSelf string, stderr io.Writer) int {
	if cliArg != "" {
		return layout.SwitchOrRestartSessionAgent(tc, sessArg, cliArg, false, stderr)
	}
	envOrig := strings.TrimSpace(os.Getenv("IDE_ORIGIN_SESSION"))
	sess := tc.ResolveTargetSession(shellutil.FirstNonEmpty(sessArg, envOrig))
	if sess == "" || !tc.SessionExists(sess) || !tc.CheckIsIdeSession(sess) {
		_, _ = fmt.Fprintf(stderr, "Error: %s\n", tmux.MissingSessionMsg(shellutil.FirstNonEmpty(sess, sessArg)))
		return 1
	}
	if os.Getenv("TMUX") != "" && os.Getenv("IDE_IN_POPUP") != "1" && os.Getenv("IDE_NO_POPUP") != "1" {
		if clName := tc.ResolveActiveClient(sess); clName != "" {
			dims := strings.TrimSpace(tc.Out(
				"display-message", "-p", "-c", clName, "#{client_width}\t#{client_height}",
			))
			cwS, chS, _ := strings.Cut(dims, "\t")
			cw, errW := strconv.Atoi(strings.TrimSpace(cwS))
			if errW != nil || cw <= 0 {
				cw = 80
			}
			ch, errH := strconv.Atoi(strings.TrimSpace(chS))
			if errH != nil || ch <= 0 {
				ch = 24
			}
			popW := strconv.Itoa(min(cw, min(64, max(38, cw-4))))
			popH := strconv.Itoa(min(ch, min(13, max(11, ch-2))))
			popEnv := append(switcher.BuildPopupEnv(clName, false), "IDE_ORIGIN_SESSION="+shellutil.ShellQuote(sess))
			innerCmd := fmt.Sprintf("env %s %s agent", strings.Join(popEnv, " "), shellutil.ShellQuote(ideSelf))
			_, rc := tc.Runner.Run("display-popup", "-c", clName, "-E", "-w", popW, "-h", popH, innerCmd)
			if rc == 0 || rc == 130 {
				return 0
			}
			return rc
		}
	}
	if !isInteractiveSession() {
		_, _ = fmt.Fprintln(stderr, "Error: 'ide agent' requires '<CLI>' or 'restart' when non-interactive.")
		return 1
	}
	curCLI := shellutil.FirstNonEmpty(tc.GetIdeVar(sess, "@ide_ai_cli", "IDE_AI_CLI"), "agy")
	entries := fleet.Classify(tc, false, sess)
	curSt := ""
	for _, e := range entries {
		if e.Sess == sess {
			curSt = e.State
			break
		}
	}
	picked := launcher.RunAgentPickerDialog(sess, curCLI, curSt, "cancel")
	if picked == "" {
		return 0
	}
	return layout.SwitchOrRestartSessionAgent(tc, sess, picked, false, stderr)
}

// RunSessionsPicker opens the interactive multi-session workspace switcher (`ide -s` / `ide switch`).
func RunSessionsPicker(tc *tmux.Client, o LaunchOpts, stdout, stderr io.Writer) int {
	forwardAI := o.HadEnvAICLI || o.AICLIFromFlag
	fzfBin := envpath.ResolveMiseToolBin("fzf", "", "IDE_FZF_BIN")
	swSess := strings.TrimSpace(os.Getenv("IDE_SWITCHER_SESSION"))
	swResFile := strings.TrimSpace(os.Getenv("IDE_SWITCHER_RESULT"))
	inSwitcher := swSess != "" && constants.IsSwitcherSessionName(swSess)
	startAltN := os.Getenv("IDE_SW_START_ALT_N") == "1"
	_ = os.Unsetenv("IDE_SW_START_ALT_N")
	startAltO := os.Getenv("IDE_SW_START_ALT_O") == "1"
	_ = os.Unsetenv("IDE_SW_START_ALT_O")
	startAltR := strings.TrimSpace(os.Getenv("IDE_SW_START_ALT_R"))
	_ = os.Unsetenv("IDE_SW_START_ALT_R")

	var outerSnap *switcher.OuterSwitcherSnapshot
	var originSess, curSess string
	if !inSwitcher && os.Getenv("IDE_IN_POPUP") != "1" && os.Getenv("IDE_NO_POPUP") != "1" {
		outerSnap = switcher.QueryOuterSwitcherSnapshot(tc, o.TargetArg)
		originSess = outerSnap.OriginSess
		curSess = outerSnap.CurSess
		if os.Getenv("TMUX") != "" {
			clientName := outerSnap.ClientName
			if switcher.PopupSessRe.MatchString(outerSnap.RawCur) {
				if clientName != "" {
					tc.Runner.Run("detach-client", "-t", clientName)
				} else {
					tc.Runner.Run("detach-client")
				}
				return 0
			}
			if clientName != "" && outerSnap.ExistingSw != "" {
				dock.CloseSwitcherSession(tc, outerSnap.ExistingSw, dock.CloseSwitcherOpts{Action: "none"})
				return 0
			}
			if clientName != "" && fzfBin != "" {
				if len(outerSnap.RawIdeSessions) > 0 {
					if swRC, ok := switcher.RunInteractiveSwitcherSession(tc, switcher.RunSwitcherOpts{
						OriginSess: originSess, CurSess: curSess, IdeSelf: o.IdeSelf, FzfBin: fzfBin,
						ForwardAICLI: forwardAI, Snap: outerSnap, ClientName: clientName,
						LayoutMode: o.LayoutMode, AICLI: o.AICLI, AICLIFromFlag: o.AICLIFromFlag,
					}); ok {
						return swRC
					}
				}
				innerArgs := []string{shellutil.ShellQuote(o.IdeSelf), "switch"}
				if o.LayoutMode == "2pane" {
					innerArgs = append(innerArgs, "--2pane")
				}
				if o.AICLIFromFlag && o.AICLI != "" {
					innerArgs = append(innerArgs, "--agent", shellutil.ShellQuote(o.AICLI))
				}
				if o.DetachOnly {
					innerArgs = append(innerArgs, "--detach")
				}
				if curSess != "" {
					innerArgs = append(innerArgs, shellutil.ShellQuote(curSess))
				}
				popRC, ok := switcher.MaybeReenterInTmuxPopup(
					tc, originSess, curSess, fzfBin, forwardAI, innerArgs, &clientName,
				)
				if ok {
					return popRC
				}
			}
		} else if tty.IsStdioTTY() && fzfBin != "" &&
			filepath.Base(fzfBin) == "fzf" && len(outerSnap.RawIdeSessions) > 0 {
			if swRC, ok := switcher.RunInteractiveSwitcherSession(tc, switcher.RunSwitcherOpts{
				OriginSess: originSess, CurSess: curSess, IdeSelf: o.IdeSelf, FzfBin: fzfBin,
				ForwardAICLI: forwardAI, Snap: outerSnap, ClientName: "",
				LayoutMode: o.LayoutMode, AICLI: o.AICLI, AICLIFromFlag: o.AICLIFromFlag,
			}); ok {
				return swRC
			}
		}
	} else {
		resolvedArg := ""
		if o.TargetArg != "" {
			resolvedArg = tc.ResolveTargetSession(o.TargetArg)
		}
		if resolvedArg != "" && tc.SessionExists(resolvedArg) {
			originSess = resolvedArg
		}
		if originSess != "" && tc.CheckIsIdeSession(originSess) {
			curSess = originSess
		} else {
			curSess = tc.CurrentIdeSession()
		}
	}

	outerClient := ""
	if outerSnap != nil {
		outerClient = outerSnap.ClientName
	}

	if fzfBin == "" {
		hasSessions := false
		if outerSnap != nil {
			hasSessions = len(outerSnap.RawIdeSessions) > 0
		} else {
			hasSessions = len(BuildSessionsLines(tc, curSess)) > 0
		}
		if !hasSessions {
			notifyTmuxOrStdout(
				tc, "No active IDE sessions.", outerClient, shellutil.FirstNonEmpty(originSess, curSess), stdout,
			)
			return 0
		}
		stOut, errOut := os.Stdout.Stat()
		return fleet.PrintList(tc, stdout, false, false, errOut == nil && stOut.Mode()&os.ModeCharDevice != 0)
	}

	hexMap, _ := theme.LoadActivePalette()
	env := buildTmuxFzfEnv(tc, hexMap)
	isInteractive := isInteractiveSession()
	effInitAgent := shellutil.FirstNonEmpty(o.AICLI, os.Getenv("IDE_AI_CLI"), "agy")
	effInitLayout := shellutil.FirstNonEmpty(o.LayoutMode, "3pane")

	runSwitcherAgentModal := func(targetS string) {
		if targetS == "" || !tc.SessionExists(targetS) {
			return
		}
		if inSwitcher {
			sepM := uiHintSepForEnv(env)
			ell := "…"
			if sepM == " | " {
				ell = "."
			}
			shortT := ansi.TruncVisible(targetS, 32, ell)
			enterSwitcherNewMode(tc, swSess, "AI Agent"+sepM+shortT,
				keymap.SwitcherSubmodalHint("agent", false, true, sepM))
		}
		curC := shellutil.FirstNonEmpty(tc.GetIdeVar(targetS, "@ide_ai_cli", "IDE_AI_CLI"), "agy")
		fl := fleet.Classify(tc, false, curSess)
		curSt := ""
		for _, e := range fl {
			if e.Sess == targetS {
				curSt = e.State
				break
			}
		}
		if pickedC := launcher.RunAgentPickerDialog(targetS, curC, curSt, "back to sessions"); pickedC != "" {
			layout.SwitchOrRestartSessionAgent(tc, targetS, pickedC, false, stderr)
		}
	}

	var initialRows []string
	firstIter := false
	switch {
	case (startAltN || startAltO) && inSwitcher:
		sm := "dir"
		if startAltN {
			sm = "new"
		}
		flowRes0 := runLauncherModalFlow(
			tc, sm, fzfBin, env, o.IdeSelf, curSess, effInitAgent, effInitLayout, true, "", swSess,
		)
		if flowRes0 != nil {
			ag := ""
			if o.AICLIFromFlag || flowRes0.Agent != effInitAgent {
				ag = flowRes0.Agent
			}
			dock.CloseSwitcherSession(tc, swSess, dock.CloseSwitcherOpts{
				Action:      "launch",
				Target:      flowRes0.Dir,
				Pressed:     flowRes0.Key,
				ResFileHint: swResFile,
				Agent:       ag,
				Layout:      flowRes0.Layout,
			})
			return 0
		}
	case startAltR != "" && inSwitcher:
		runSwitcherAgentModal(startAltR)
	default:
		if outerSnap == nil || len(outerSnap.RawIdeSessions) > 0 {
			initialRows = BuildSessionsLines(tc, curSess)
		}
		if len(initialRows) == 0 {
			if !isInteractive {
				notifyTmuxOrStdout(
					tc, "No active IDE sessions.", outerClient, shellutil.FirstNonEmpty(originSess, curSess), stdout,
				)
				return 0
			}
			swArg := ""
			if inSwitcher {
				swArg = swSess
			}
			flowZero := runLauncherModalFlow(
				tc, "dir", fzfBin, env, o.IdeSelf, curSess, effInitAgent, effInitLayout, false, "", swArg,
			)
			if flowZero == nil {
				if inSwitcher {
					dock.CloseSwitcherSession(tc, swSess, dock.CloseSwitcherOpts{
						Action:      "none",
						ResFileHint: swResFile,
					})
				}
				return 0
			}
			if inSwitcher {
				ag := ""
				if o.AICLIFromFlag || flowZero.Agent != effInitAgent {
					ag = flowZero.Agent
				}
				dock.CloseSwitcherSession(tc, swSess, dock.CloseSwitcherOpts{
					Action:      "launch",
					Target:      flowZero.Dir,
					Pressed:     flowZero.Key,
					ResFileHint: swResFile,
					Agent:       ag,
					Layout:      flowZero.Layout,
				})
				return 0
			}
			return switcher.LaunchPickedWorkspace(
				tc, flowZero.Dir, o.IdeSelf, shellutil.FirstNonEmpty(originSess, curSess),
				flowZero.Layout, flowZero.Agent,
				o.AICLIFromFlag || flowZero.Agent != effInitAgent,
				o.DetachOnly, "",
			)
		}
		firstIter = true
	}

	supportsModernBinds := switcher.FzfSupportsResizeBind(fzfBin, nil)

	for {
		wasFirst := firstIter
		firstIter = false

		if inSwitcher && !wasFirst {
			zoomed := strings.TrimSpace(tc.Out(
				"display-message", "-p", "-t", "="+swSess+":", "#{window_zoomed_flag}",
			))
			if zoomed == "1" {
				tc.Runner.Run("resize-pane", "-Z", "-t", "="+swSess+":")
			}
		}

		paneH, paneW := 32, 160
		if inSwitcher {
			targetP := os.Getenv("TMUX_PANE")
			if targetP == "" {
				targetP = "=" + swSess + ":"
			}
			dims := strings.TrimSpace(tc.Out("display-message", "-p", "-t", targetP, "#{pane_height}\t#{pane_width}"))
			phS, pwS, _ := strings.Cut(dims, "\t")
			if v, err := strconv.Atoi(strings.TrimSpace(phS)); err == nil && v > 0 {
				paneH = v
			}
			if v, err := strconv.Atoi(strings.TrimSpace(pwS)); err == nil && v > 0 {
				paneW = v
			} else {
				paneW = 64
			}
			_ = os.Setenv("IDE_SESSIONS_PANE_W", strconv.Itoa(paneW))
			env["IDE_SESSIONS_PANE_W"] = strconv.Itoa(paneW)
		} else {
			tw, th := tty.TerminalSize()
			if tw >= 40 {
				paneW = tw
			}
			if th >= 12 {
				paneH = th
			}
		}

		rows := initialRows
		if !wasFirst {
			rows = BuildSessionsLines(tc, curSess)
		}
		if len(rows) == 0 {
			swCl := ""
			if inSwitcher {
				_, swCl, _ = tc.ResolveSwitcherContext(swSess)
				dock.CloseSwitcherSession(tc, swSess, dock.CloseSwitcherOpts{Action: "none", ResFileHint: swResFile})
			}
			notifyTmuxOrStdout(
				tc, "No active IDE sessions.",
				shellutil.FirstNonEmpty(swCl, outerClient), shellutil.FirstNonEmpty(originSess, curSess), stdout,
			)
			return 0
		}

		if inSwitcher && !wasFirst {
			tc.Runner.Run(
				"set-option", "-q", "-t", "="+swSess+":", "@ide_sw_mode", "sessions", ";",
				"set-option", "-q", "-t", "="+swSess+":", "@ide_sw_hint", "",
			)
			topSess, _, _ := strings.Cut(rows[0], "\t")
			preview.SyncSwitcherSlotPreview(tc, swSess, strings.TrimSpace(topSess), nil, "")
		}

		swArg := ""
		if inSwitcher {
			swArg = swSess
		}
		fzfArgs := switcher.BuildSessionsFzfArgs(switcher.SessionsFzfOpts{
			FzfBin: fzfBin, IdeSelf: o.IdeSelf, CurSess: curSess, HexMap: hexMap,
			SupportsModernBinds: supportsModernBinds, SwSess: swArg, PaneH: paneH, PaneW: paneW,
		})
		runEnv := make(map[string]string, len(env)+1)
		for k, v := range env {
			runEnv[k] = v
		}
		runEnv["SHELL"] = "/bin/sh"
		outStr, rc := runFzfInteractive(
			fzfArgs[0], fzfArgs[1:], strings.Join(rows, "\n")+"\n", theme.EnvMapToSlice(runEnv),
		)
		pressed, selectedLine, ok := switcher.ParseFzfSessionOutput(rc, outStr)
		if !ok {
			if inSwitcher {
				dock.CloseSwitcherSession(tc, swSess, dock.CloseSwitcherOpts{Action: "none", ResFileHint: swResFile})
			}
			return 0
		}

		if keymap.NoMatchLauncherExpectKeys[pressed] {
			sm := "dir"
			if pressed == keymap.DirPickerFlipNewKey {
				sm = "new"
			}
			flowRes := runLauncherModalFlow(
				tc, sm, fzfBin, env, o.IdeSelf, curSess, effInitAgent, effInitLayout, true, "", swArg,
			)
			if flowRes == nil {
				continue
			}
			if inSwitcher {
				ag := ""
				if o.AICLIFromFlag || flowRes.Agent != effInitAgent {
					ag = flowRes.Agent
				}
				dock.CloseSwitcherSession(tc, swSess, dock.CloseSwitcherOpts{
					Action:      "launch",
					Target:      flowRes.Dir,
					Pressed:     flowRes.Key,
					ResFileHint: swResFile,
					Agent:       ag,
					Layout:      flowRes.Layout,
				})
				return 0
			}
			return switcher.LaunchPickedWorkspace(
				tc, flowRes.Dir, o.IdeSelf, shellutil.FirstNonEmpty(originSess, curSess),
				flowRes.Layout, flowRes.Agent,
				o.AICLIFromFlag || flowRes.Agent != effInitAgent,
				o.DetachOnly, "",
			)
		}

		if pressed == keymap.AgentModalKey {
			candR, _, _ := strings.Cut(selectedLine, "\t")
			candR = strings.TrimSpace(candR)
			if candR != "" && tc.SessionExists(candR) {
				runSwitcherAgentModal(candR)
			}
			continue
		}

		chosenSess, _, _ := strings.Cut(selectedLine, "\t")
		chosenSess = strings.TrimSpace(chosenSess)
		if chosenSess == "" || !tc.SessionExists(chosenSess) {
			if inSwitcher {
				dock.CloseSwitcherSession(tc, swSess, dock.CloseSwitcherOpts{Action: "none", ResFileHint: swResFile})
			}
			return 0
		}
		if inSwitcher {
			dock.CloseSwitcherSession(tc, swSess, dock.CloseSwitcherOpts{
				Action: "switch", Target: chosenSess, Pressed: pressed, ResFileHint: swResFile,
			})
			return 0
		}
		if jumpMode := keymap.PaneJumpModeForKey(pressed); jumpMode != "" {
			layout.ToggleMainPane(tc, jumpMode, chosenSess, layout.ToggleOpts{}, stderr)
		}
		swRC := dock.SwitchOrAttachSession(tc, chosenSess, shellutil.FirstNonEmpty(originSess, curSess), "")
		fleet.AckAISession(tc, []string{chosenSess}, true, false, false)
		return swRC
	}
}

func buildTmuxFzfEnv(tc *tmux.Client, hexMap map[string]string) map[string]string {
	return theme.BuildFzfEnv(hexMap, func() string {
		if envpath.WhichExecutable("tmux") == "" {
			return ""
		}
		return tc.Out("show-environment", "-g", "FZF_DEFAULT_OPTS")
	})
}

func uiHintSepForEnv(env map[string]string) string {
	termLC := strings.ToLower(strings.TrimSpace(env["TERM"]))
	ascLC := strings.ToLower(strings.TrimSpace(env["IDE_ASCII"]))
	if termLC == "dumb" || termLC == "linux" || ascLC == "1" || ascLC == "true" || ascLC == "on" || ascLC == "yes" {
		return " | "
	}
	return " · "
}

func isInteractiveSession() bool {
	return tty.IsStdioTTY() || os.Getenv("IDE_IN_POPUP") == "1"
}
