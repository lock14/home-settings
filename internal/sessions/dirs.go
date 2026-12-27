package sessions

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/lock14/home-settings/internal/ansi"
	"github.com/lock14/home-settings/internal/dock"
	"github.com/lock14/home-settings/internal/envpath"
	"github.com/lock14/home-settings/internal/fleet"
	"github.com/lock14/home-settings/internal/hooks"
	"github.com/lock14/home-settings/internal/keymap"
	"github.com/lock14/home-settings/internal/launcher"
	"github.com/lock14/home-settings/internal/shellutil"
	"github.com/lock14/home-settings/internal/switcher"
	"github.com/lock14/home-settings/internal/theme"
	"github.com/lock14/home-settings/internal/tmux"
	"github.com/lock14/home-settings/internal/tty"
)

// CollectLauncherDirs collects candidate workspace directories ranked by zoxide frecency, hooks, and $HOME.
func CollectLauncherDirs() []string {
	var dirs []string
	seen := make(map[string]bool)
	parentCache := make(map[string]map[string]bool)
	hookWSRoots, managedParents, _ := hooks.CollectConfiguredWorkspaceRoots(parentCache, true)
	hookWSSet := make(map[string]bool, len(hookWSRoots))
	for _, r := range hookWSRoots {
		hookWSSet[r] = true
	}

	if zoxideBin := envpath.ResolveMiseToolBin("zoxide", "", "IDE_ZOXIDE_BIN"); zoxideBin != "" {
		ctx, cancel := context.WithTimeout(context.Background(), 1*time.Second)
		out, err := exec.CommandContext(ctx, zoxideBin, "query", "-l", "--all").Output()
		cancel()
		if err != nil {
			ctx2, cancel2 := context.WithTimeout(context.Background(), 1*time.Second)
			out, err = exec.CommandContext(ctx2, zoxideBin, "query", "-l").Output()
			cancel2()
		}
		if err == nil && len(out) > 0 {
			for _, raw := range strings.Split(string(out), "\n") {
				candRaw := strings.TrimSpace(raw)
				if candRaw == "" {
					continue
				}
				norm, aerr := filepath.Abs(envpath.ExpandUser(candRaw))
				if aerr != nil {
					continue
				}
				matchedWS := ""
				if len(hookWSSet) > 0 {
					cur := norm
					for {
						if hookWSSet[cur] {
							matchedWS = cur
							break
						}
						parent := filepath.Dir(cur)
						if parent == cur {
							break
						}
						cur = parent
					}
				}
				if matchedWS != "" {
					if !seen[matchedWS] {
						seen[matchedWS] = true
						dirs = append(dirs, matchedWS)
					}
					continue
				}

				if len(managedParents) > 0 {
					deadManagedChild := false
					cur := norm
					for {
						parent := filepath.Dir(cur)
						if parent == cur {
							break
						}
						if managedParents[parent] {
							children := hooks.ScandirChildDirs(parent, parentCache)
							if !children[filepath.Base(cur)] {
								deadManagedChild = true
								break
							}
						}
						cur = parent
					}
					if deadManagedChild {
						continue
					}
				}

				if !seen[norm] && envpath.IsDir(norm) {
					seen[norm] = true
					dirs = append(dirs, norm)
				}
			}
		}
	}

	for _, wsRoot := range hookWSRoots {
		if !seen[wsRoot] {
			seen[wsRoot] = true
			dirs = append(dirs, wsRoot)
		}
	}

	home, _ := os.UserHomeDir()
	absHome := ""
	if home != "" {
		absHome, _ = filepath.Abs(home)
	}
	wsParent := hooks.DefaultWorkspaceParent()
	if wsParent != "" && wsParent != absHome && envpath.IsDir(wsParent) {
		appendSortedSubdirs(wsParent, seen, &dirs)
	}
	if home != "" && envpath.IsDir(home) {
		appendSortedSubdirs(home, seen, &dirs)
		if len(dirs) == 0 && absHome != "" {
			dirs = append(dirs, absHome)
		}
	}
	return dirs
}

func appendSortedSubdirs(parent string, seen map[string]bool, dirs *[]string) {
	entries, err := os.ReadDir(parent)
	if err != nil {
		return
	}
	names := make([]string, 0, len(entries))
	for _, e := range entries {
		if !strings.HasPrefix(e.Name(), ".") {
			names = append(names, e.Name())
		}
	}
	sort.Strings(names)
	for _, nm := range names {
		cand := filepath.Join(parent, nm)
		norm, _ := filepath.Abs(cand)
		if !seen[norm] && envpath.IsDir(cand) {
			seen[norm] = true
			*dirs = append(*dirs, norm)
		}
	}
}

// PickWorkspaceDirectory runs the fzf existing-directory picker using unit-separator (\x1f) framing.
func PickWorkspaceDirectory(
	tc *tmux.Client,
	fzfBin string,
	env map[string]string,
	backToSessions bool,
	initialQuery, ideSelf, curSess string,
	allowFlipNew bool,
) string {
	dirs := CollectLauncherDirs()
	if len(dirs) == 0 && !allowFlipNew {
		return ""
	}
	hexMap, esc := theme.LoadActivePalette()
	tier := theme.DetectColorTier()
	useColor := tier != "nocolor"
	nf := ansi.UseNerdFonts()
	curGlyph, attnGlyph := "*", "!"
	if nf {
		curGlyph, attnGlyph = "▸", "󰂚"
	}

	entries := fleet.Classify(tc, false, curSess)
	activeByDir := make(map[string]*fleet.Entry, len(entries)*2)
	for i := range entries {
		rawD := entries[i].Workdir
		if rawD == "" {
			continue
		}
		if absD, err := filepath.Abs(rawD); err == nil {
			if _, ok := activeByDir[absD]; !ok {
				activeByDir[absD] = &entries[i]
			}
		}
		if realD, err := filepath.EvalSymlinks(rawD); err == nil {
			if _, ok := activeByDir[realD]; !ok {
				activeByDir[realD] = &entries[i]
			}
		}
	}

	badgeSep := uiHintSepForEnv(env)
	rows := make([]string, 0, len(dirs))
	for _, d := range dirs {
		shortD := ansi.SanitizeTerminalText(envpath.ShortenHome(d))
		actE := activeByDir[d]
		if actE == nil {
			if realD, err := filepath.EvalSymlinks(d); err == nil {
				actE = activeByDir[realD]
			}
		}
		if actE != nil {
			stLbl := actE.StateLabel
			if stLbl == "" {
				stLbl = actE.State
			}
			if useColor {
				attnC := esc["ORANGE"]
				if actE.State == "DONE" {
					attnC = esc["GREEN"]
				}
				mPfx := ""
				if actE.IsCurrent {
					mPfx = esc["CYAN"] + curGlyph + esc["RESET"] + " "
				} else if actE.NeedsAttn {
					mPfx = attnC + attnGlyph + esc["RESET"] + " "
				} else if len(activeByDir) > 0 {
					mPfx = "  "
				}
				cPath := esc["BLUE"]
				if actE.IsCurrent {
					cPath = esc["BASE1"]
				}
				cSt := theme.StateColor(actE.State, esc)
				badge := fmt.Sprintf(
					"  %s[%s%s%s%s%s%s%s]%s",
					esc["BASE01"], esc["BASE0"], actE.AICLI, esc["BASE01"],
					badgeSep, cSt, stLbl, esc["BASE01"], esc["RESET"],
				)
				rows = append(rows, fmt.Sprintf("%s\x1f%s%s%s%s%s", d, mPfx, cPath, shortD, esc["RESET"], badge))
			} else {
				mPfx := ""
				if actE.IsCurrent {
					mPfx = "* "
				} else if actE.NeedsAttn {
					mPfx = "! "
				} else if len(activeByDir) > 0 {
					mPfx = "  "
				}
				rows = append(rows, fmt.Sprintf("%s\x1f%s%s  [%s%s%s]", d, mPfx, shortD, actE.AICLI, badgeSep, stLbl))
			}
		} else {
			padPfx := ""
			if len(activeByDir) > 0 {
				padPfx = "  "
			}
			if useColor {
				rows = append(rows, fmt.Sprintf("%s\x1f%s%s%s%s", d, padPfx, esc["BLUE"], shortD, esc["RESET"]))
			} else {
				rows = append(rows, fmt.Sprintf("%s\x1f%s%s", d, padPfx, shortD))
			}
		}
	}

	pickerCols := 0
	for _, rawW := range []string{env["FZF_COLUMNS"], env["COLUMNS"], os.Getenv("COLUMNS")} {
		if v, err := strconv.Atoi(strings.TrimSpace(rawW)); err == nil && v > 0 {
			pickerCols = v
			break
		}
	}
	if pickerCols <= 0 {
		tw, _ := tty.TerminalSize()
		if tw > 0 {
			pickerCols = tw
		} else {
			pickerCols = 120
		}
	}

	footerLbl := keymap.FormatDirPickerFooter(pickerCols, backToSessions, allowFlipNew, badgeSep)
	var colorLabelArgs []string
	if tier != "nocolor" && tier != "mono" && tier != "16color" {
		colorLabelArgs = []string{
			"--color=label:" + hexMap["BASE01"],
			fmt.Sprintf(
				"--color=border:%s,separator:%s,gutter:%s",
				hexMap["BASE01"], hexMap["BASE01"], hexMap["BASE03"],
			),
		}
	}
	var extraArgs []string
	if allowFlipNew {
		extraArgs = append(extraArgs, "--expect="+keymap.DirPickerFlipNewKey)
	}
	if initialQuery != "" {
		extraArgs = append(extraArgs, "--query="+initialQuery)
	}
	if ideSelf != "" {
		if st, err := os.Stat(ideSelf); err == nil && !st.IsDir() {
			sessFlag := ""
			if curSess != "" {
				sessFlag = " --session " + shellutil.ShellQuote(curSess)
			}
			prevCmd := fmt.Sprintf("exec %s _internal dir-preview%s -- {1}", shellutil.ShellQuote(ideSelf), sessFlag)
			prevWin := "right:50%:wrap:noinfo"
			if pickerCols > 0 && pickerCols < switcher.SideBySideMinCols {
				prevWin = "down:45%:wrap:noinfo"
			}
			extraArgs = append(extraArgs, "--preview="+prevCmd, "--preview-window="+prevWin)
			if switcher.FzfSupportsResizeBind(fzfBin, nil) {
				extraArgs = append(extraArgs, "--bind=resize:refresh-preview")
			}
		}
	}

	dirArgs := []string{
		"--ansi",
		"--delimiter=\x1f",
		"--with-nth=2..",
		"--layout=reverse",
		"--info=inline-right",
		"--prompt=" + keymap.OpenDirPrompt,
		"--border=rounded",
		"--border-label=" + footerLbl,
		"--border-label-pos=bottom",
	}
	dirArgs = append(dirArgs, colorLabelArgs...)
	dirArgs = append(dirArgs, keymap.BuildActionFzfBinds("close", "abort")...)
	dirArgs = append(dirArgs, extraArgs...)

	var inputStr string
	if len(rows) > 0 {
		inputStr = strings.Join(rows, "\n") + "\n"
	}
	runEnv := make(map[string]string, len(env)+1)
	for k, v := range env {
		runEnv[k] = v
	}
	runEnv["SHELL"] = "/bin/sh"
	outStr, rc := runFzfInteractive(fzfBin, dirArgs, inputStr, theme.EnvMapToSlice(runEnv))

	var outLines []string
	if outStr != "" {
		for _, ln := range strings.Split(strings.TrimSuffix(outStr, "\n"), "\n") {
			outLines = append(outLines, strings.TrimRight(ln, "\r"))
		}
	}
	var rawSel string
	if allowFlipNew {
		firstK := ""
		if len(outLines) > 0 {
			firstK = strings.TrimSpace(outLines[0])
		}
		if (rc == 0 || rc == 1) && firstK == keymap.DirPickerFlipNewKey {
			return flipNewSentinel
		}
		if rc != 0 || len(outLines) == 0 {
			return ""
		}
		if (firstK == "" || firstK == "enter") && len(outLines) > 1 {
			rawSel = outLines[1]
		} else {
			rawSel = outLines[0]
		}
	} else {
		if rc != 0 || len(outLines) == 0 {
			return ""
		}
		rawSel = outLines[0]
	}
	first, _, _ := strings.Cut(rawSel, "\x1f")
	first = strings.TrimRight(first, "\r\n")
	if first != "" && envpath.IsDir(first) {
		return first
	}
	return ""
}

func runFzfInteractive(fzfBin string, args []string, stdinData string, env []string) (string, int) {
	cmd := exec.Command(fzfBin, args...)
	cmd.Stdin = strings.NewReader(stdinData)
	var outBuf bytes.Buffer
	cmd.Stdout = &outBuf
	cmd.Stderr = os.Stderr
	cmd.Env = env
	err := cmd.Run()
	rc := 0
	if err != nil {
		var ee *exec.ExitError
		if errors.As(err, &ee) {
			rc = ee.ExitCode()
		} else {
			rc = 1
		}
	}
	return outBuf.String(), rc
}

func enterSwitcherNewMode(tc *tmux.Client, swSess, title, hint string) {
	dock.UndockSwitcherSession(tc, swSess)
	tc.Runner.Run(
		"set-option", "-q", "-t", "="+swSess+":", "@ide_sw_mode", "new", ";",
		"set-option", "-q", "-t", "="+swSess+":", "@ide_sw_new_title", title, ";",
		"set-option", "-q", "-t", "="+swSess+":", "@ide_sw_hint", hint,
	)
	if strings.TrimSpace(tc.Out("display-message", "-p", "-t", "="+swSess+":", "#{window_zoomed_flag}")) == "0" {
		tc.Runner.Run("resize-pane", "-Z", "-t", "="+swSess+":")
	}
}

func resolvePopupOriginSession(tc *tmux.Client, explicitArg string) (string, string) {
	candArg := shellutil.FirstNonEmpty(explicitArg, strings.TrimSpace(os.Getenv("IDE_ORIGIN_SESSION")))
	resolvedArg := ""
	if candArg != "" {
		resolvedArg = tc.ResolveTargetSession(candArg)
	}
	originSess := ""
	if resolvedArg != "" && tc.SessionExists(resolvedArg) {
		originSess = resolvedArg
	}
	curSess := tc.CurrentIdeSession()
	if originSess != "" && tc.CheckIsIdeSession(originSess) {
		curSess = originSess
	}
	return originSess, curSess
}

type modalFlowResult struct {
	Dir    string
	Agent  string
	Layout string
	Key    string
}

func runLauncherModalFlow(
	tc *tmux.Client,
	startMode, fzfBin string,
	env map[string]string,
	ideSelf, curSess, initialAgent, layoutMode string,
	backToSessions bool,
	initialQuery, swSess string,
) *modalFlowResult {
	mode := startMode
	curAgent := strings.TrimSpace(initialAgent)
	if curAgent == "" {
		curAgent = "agy"
	}
	curLayout := "3pane"
	if layoutMode == "2pane" {
		curLayout = "2pane"
	}
	query := initialQuery
	backLbl := "cancel"
	if backToSessions {
		backLbl = "back to sessions"
	}

	for {
		hintSep := uiHintSepForEnv(env)
		if mode == "new" {
			if swSess != "" {
				enterSwitcherNewMode(tc, swSess, "New Workspace",
					keymap.SwitcherSubmodalHint("new", fzfBin != "", backToSessions, hintSep))
			}
			res := launcher.RunCreateWorkspaceDialog(curAgent, curLayout, backLbl, fzfBin != "", "")
			if res == nil {
				return nil
			}
			curAgent, curLayout = res.Agent, res.Layout
			if res.Mode == "flip-open" && fzfBin != "" {
				mode = "dir"
				continue
			}
			return &modalFlowResult{Dir: res.Dir, Agent: curAgent, Layout: curLayout, Key: keymap.DirPickerFlipNewKey}
		}

		if fzfBin == "" {
			return nil
		}
		if swSess != "" {
			enterSwitcherNewMode(tc, swSess, "Open Directory",
				keymap.SwitcherSubmodalHint("dir", true, backToSessions, hintSep))
		}
		chosenDir := PickWorkspaceDirectory(tc, fzfBin, env, backToSessions, query, ideSelf, curSess, true)
		query = ""
		if chosenDir == flipNewSentinel {
			mode = "new"
			continue
		}
		if chosenDir == "" {
			return nil
		}
		return &modalFlowResult{Dir: chosenDir, Agent: curAgent, Layout: curLayout, Key: keymap.CreateWSFlipOpenKey}
	}
}
