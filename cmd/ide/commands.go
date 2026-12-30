package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"

	"github.com/lock14/home-settings/internal/constants"
	"github.com/lock14/home-settings/internal/envpath"
	"github.com/lock14/home-settings/internal/fleet"
	"github.com/lock14/home-settings/internal/keymap"
	"github.com/lock14/home-settings/internal/launcher"
	"github.com/lock14/home-settings/internal/layout"
	"github.com/lock14/home-settings/internal/links"
	"github.com/lock14/home-settings/internal/nvimrpc"
	"github.com/lock14/home-settings/internal/preview"
	"github.com/lock14/home-settings/internal/sessions"
	"github.com/lock14/home-settings/internal/switcher"
	"github.com/lock14/home-settings/internal/tmux"
	"github.com/lock14/home-settings/internal/tty"
	"github.com/lock14/home-settings/internal/vcs"
)

func isPosLineArg(raw string) bool {
	s := strings.TrimPrefix(raw, "+")
	if s == "" || s[0] == '0' {
		return false
	}
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}

func extractOptValue(args []string, idx int, optName, hint string) (string, int, bool) {
	arg := args[idx]
	if strings.Contains(arg, "=") {
		val := strings.SplitN(arg, "=", 2)[1]
		if val == "" {
			fmt.Fprintf(os.Stderr, "Error: '%s' requires %s.\n", optName, hint)
			return "", idx, false
		}
		return val, idx + 1, true
	}
	if idx+1 >= len(args) || args[idx+1] == "" || strings.HasPrefix(args[idx+1], "-") {
		fmt.Fprintf(os.Stderr, "Error: '%s' requires %s.\n", arg, hint)
		return "", idx, false
	}
	return args[idx+1], idx + 2, true
}

func normalizeAICLI(aiCLI string, fromFlag bool) bool {
	switch aiCLI {
	case "agy", "claude", "codex":
		_ = os.Setenv("IDE_AI_CLI", aiCLI)
		return true
	case "openai":
		_ = os.Setenv("IDE_AI_CLI", "codex")
		return true
	}
	if envpath.WhichExecutable(aiCLI) != "" || envpath.IsExecFile(aiCLI) {
		_ = os.Setenv("IDE_AI_CLI", aiCLI)
		return true
	}
	if !fromFlag {
		fb := "agy"
		for _, c := range []string{"agy", "claude", "codex"} {
			if envpath.WhichExecutable(c) != "" {
				fb = c
				break
			}
		}
		_ = os.Setenv("IDE_AI_CLI", fb)
		return true
	}
	fmt.Fprintf(
		os.Stderr,
		"Error: Invalid AI CLI '%s'. Supported values are: agy, claude, codex (or an executable on PATH).\n",
		aiCLI,
	)
	return false
}

func parseOpenLinkArgs(rem []string) (href, word, cwd, target string) {
	hasNamedFlag := false
	var pos []string
	endOpts := false
	for i := 0; i < len(rem); i++ {
		a := rem[i]
		if endOpts {
			pos = append(pos, a)
			continue
		}
		if a == "--" {
			endOpts = true
			continue
		}
		consumeFlag := func(name string, dst *string) bool {
			if a == name {
				hasNamedFlag = true
				if i+1 < len(rem) {
					*dst = rem[i+1]
					i++
				}
				return true
			}
			if strings.HasPrefix(a, name+"=") {
				hasNamedFlag = true
				*dst = a[len(name)+1:]
				return true
			}
			return false
		}
		switch {
		case consumeFlag("--href", &href),
			consumeFlag("--word", &word),
			consumeFlag("--cwd", &cwd),
			consumeFlag("--session", &target):
		default:
			pos = append(pos, a)
		}
	}
	if hasNamedFlag {
		for _, p := range pos {
			switch {
			case cwd == "" && envpath.IsDir(p):
				cwd = p
			case word == "":
				word = p
			case target == "":
				target = p
			}
		}
		return href, word, cwd, target
	}
	switch {
	case len(rem) >= 3 && envpath.IsDir(rem[2]) &&
		(len(rem) >= 4 || !(filepath.IsAbs(rem[1]) && envpath.IsDir(rem[1]) && !filepath.IsAbs(rem[2]))):
		href, word, cwd = rem[0], rem[1], rem[2]
		if len(rem) >= 4 {
			target = rem[3]
		}
	case len(rem) >= 2 && envpath.IsDir(rem[1]):
		word, cwd = rem[0], rem[1]
		if len(rem) >= 3 {
			target = rem[2]
		}
	case len(rem) >= 1 && envpath.IsDir(rem[0]):
		cwd = rem[0]
		if len(rem) >= 2 {
			target = rem[1]
		}
	default:
		if len(rem) >= 1 {
			href = rem[0]
		}
		if len(rem) >= 2 {
			word = rem[1]
		}
		if len(rem) >= 3 {
			cwd = rem[2]
		}
		if len(rem) >= 4 {
			target = rem[3]
		}
	}
	return href, word, cwd, target
}

func dumpKeymapJSON() int {
	sAct, sInact, liveFull, liveShort, prevFull := keymap.SwitcherPaneBorderHints(" · ")
	args1P := switcher.BuildSessionsFzfArgs(switcher.SessionsFzfOpts{
		FzfBin: "fzf", IdeSelf: "/bin/ide", CurSess: "ws",
		HexMap: constants.DefaultThemeHex, SupportsModernBinds: true, SwSess: "", PaneW: 120,
	})
	args2P := switcher.BuildSessionsFzfArgs(switcher.SessionsFzfOpts{
		FzfBin: "fzf", IdeSelf: "/bin/ide", CurSess: "ws",
		HexMap: constants.DefaultThemeHex, SupportsModernBinds: true, SwSess: "ai-sw-1-1", PaneW: 62,
	})
	widths := []int{4, 6, 12, 20, 28, 36, 40, 46, 54, 58, 62, 80, 90, 120, 160, 190}
	footers1P := make(map[string]string, len(widths))
	footers2P := make(map[string]string, len(widths))
	for _, w := range widths {
		k := strconv.Itoa(w)
		footers1P[k] = keymap.FormatSessionsFooterLabel(w, false, " · ")
		footers2P[k] = keymap.FormatSessionsFooterLabel(w, true, " · ")
	}
	payload := map[string]any{
		"usage_text":                 constants.UsageText,
		"topbar_role_specs":          keymap.TopbarRoleSpecs,
		"topbar_zoom_chord":          keymap.TopbarZoomChord,
		"open_dir_prompt":            keymap.OpenDirPrompt,
		"switcher_pane_border_hints": []string{sAct, sInact, liveFull, liveShort, prevFull},
		"sessions_expect_1p":         keymap.SessionsExpectSpec(false),
		"sessions_expect_2p":         keymap.SessionsExpectSpec(true),
		"fzf_args_1p":                args1P,
		"fzf_args_2p":                args2P,
		"actions":                    keymap.SwitcherSessionActions,
		"footers_1p":                 footers1P,
		"footers_2p":                 footers2P,
		"dir_picker_footer_no_flip":  keymap.FormatDirPickerFooter(120, true, false, " · "),
		"submodal_hints": map[string]string{
			"new":   keymap.SwitcherSubmodalHint("new", true, true, " · "),
			"dir":   keymap.SwitcherSubmodalHint("dir", true, true, " · "),
			"agent": keymap.SwitcherSubmodalHint("agent", false, true, " · "),
		},
		"agent_footer_4": keymap.AgentPickerFooterHints("cancel", 4),
	}
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	if err := enc.Encode(payload); err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		return 1
	}
	fmt.Print(buf.String())
	return 0
}

func syncSwitcherPreview(tc *tmux.Client, swSess, targetSess string) {
	preview.SyncSwitcherSlotPreview(tc, swSess, targetSess, nil, "")
}

func requireTmux() bool {
	if envpath.WhichExecutable("tmux") == "" {
		fmt.Fprintln(os.Stderr, "Error: 'tmux' is not installed. Run './setup.sh' to install core packages.")
		return false
	}
	return true
}

func dispatchInternal(rem []string) int {
	if len(rem) > 0 && rem[0] == "dump-keymap" {
		return dumpKeymapJSON()
	}
	if !requireTmux() {
		return 1
	}
	if len(rem) == 0 {
		fmt.Fprintln(os.Stderr, "Error: 'ide _internal' requires an operation.")
		return 1
	}
	op := rem[0]
	rest := rem[1:]
	tc := tmux.Default()

	switch op {
	case "refresh-attn":
		return fleet.RefreshTopbar(tc, false)

	case "ack-hook":
		return fleet.AckAISession(tc, rest, true, false, false)

	case "sessions-lines":
		cur := ""
		if len(rest) > 0 {
			cur = rest[0]
		}
		for _, row := range sessions.BuildSessionsLines(tc, cur) {
			fmt.Println(row)
		}
		return 0

	case "session-preview":
		follow := false
		j := 0
		for j < len(rest) {
			if rest[j] == "--" {
				j++
				break
			}
			if rest[j] == "--follow" {
				follow = true
				j++
				continue
			}
			if strings.HasPrefix(rest[j], "-") {
				fmt.Fprintf(os.Stderr, "Error: Unknown option '%s' for 'ide _internal session-preview'.\n", rest[j])
				return 1
			}
			break
		}
		if j >= len(rest) {
			fmt.Fprintln(os.Stderr, "Error: 'ide _internal session-preview' requires a session name.")
			return 1
		}
		return preview.RenderSessionPreview(tc, rest[j], follow, 0, 0)

	case "switcher-op":
		if len(rest) < 2 {
			fmt.Fprintln(os.Stderr, "Error: 'ide _internal switcher-op' requires an operation and switcher session.")
			return 1
		}
		return switcher.HandleSwitcherOp(tc, rest[0], rest[1])

	case "heal-socket":
		arg0 := ""
		if len(rest) > 0 {
			arg0 = rest[0]
		}
		return nvimrpc.HealTargetSessionSocket(tc, arg0)

	case "refresh-images":
		arg0 := ""
		if len(rest) > 0 {
			arg0 = rest[0]
		}
		return nvimrpc.RefreshTargetSessionImages(tc, arg0)

	case "copy", "paste":
		arg0 := ""
		if len(rest) > 0 {
			arg0 = rest[0]
		}
		tmux.SetAllowTmuxEnvFallback(true)
		tc.DiscoverDisplayEnv(arg0, false)
		if op == "copy" {
			tc.CopyToSystemClipboard(os.Stdin, arg0)
		} else {
			tc.PasteFromSystemClipboard(arg0)
		}
		return 0

	case "open-link":
		href, word, cwd, target := parseOpenLinkArgs(rest)
		return links.OpenIdeLink(tc, href, word, cwd, target, os.Stderr)

	case "dir-preview":
		curSess := ""
		j := 0
		for j < len(rest) {
			if rest[j] == "--" {
				j++
				break
			}
			if rest[j] == "--session" && j+1 < len(rest) {
				curSess = rest[j+1]
				j += 2
				continue
			}
			if strings.HasPrefix(rest[j], "--session=") {
				curSess = strings.SplitN(rest[j], "=", 2)[1]
				j++
				continue
			}
			if strings.HasPrefix(rest[j], "-") {
				fmt.Fprintf(os.Stderr, "Error: Unknown option '%s' for 'ide _internal dir-preview'.\n", rest[j])
				return 1
			}
			break
		}
		rawDir := ""
		if j < len(rest) {
			rawDir = rest[j]
		}
		return launcher.RenderDirectoryPreview(tc, rawDir, curSess, os.Stdout)

	case "status-click":
		xVal, sess := "0", ""
		if len(rest) >= 1 {
			xVal = rest[0]
		}
		if len(rest) >= 2 {
			sess = rest[1]
		}
		return layout.StatusClick(tc, xVal, sess, os.Stderr)

	case "toggle":
		arg0 := ""
		if len(rest) > 0 {
			arg0 = rest[0]
		}
		return layout.ToggleMainPane(
			tc, "toggle", arg0, layout.ToggleOpts{OnUndockPreview: syncSwitcherPreview}, os.Stderr,
		)

	case "show", "focus", "park":
		if len(rest) == 0 || (rest[0] != "ai" && rest[0] != "editor" && rest[0] != "term") {
			fmt.Fprintf(os.Stderr, "Error: 'ide _internal %s' requires a role (ai, editor, or term).\n", op)
			return 1
		}
		role := rest[0]
		sess := ""
		if len(rest) >= 2 {
			sess = rest[1]
		}
		switch op {
		case "show":
			return layout.ToggleMainPane(
				tc, role, sess, layout.ToggleOpts{OnUndockPreview: syncSwitcherPreview}, os.Stderr,
			)
		case "focus":
			skipCheck := os.Getenv("IDE_SKIP_CHECKTIME") == "1"
			return layout.ToggleMainPane(
				tc, "focus-"+role, sess,
				layout.ToggleOpts{SkipChecktime: skipCheck, OnUndockPreview: syncSwitcherPreview},
				os.Stderr,
			)
		default:
			return layout.ToggleMainPane(
				tc, "toggle-"+role, sess,
				layout.ToggleOpts{OnUndockPreview: syncSwitcherPreview},
				os.Stderr,
			)
		}

	case "swap":
		if len(rest) == 0 || strings.HasPrefix(rest[0], "-") {
			fmt.Fprintln(os.Stderr, "Error: 'ide _internal swap' requires a direction (left, down, up, or right).")
			return 1
		}
		sess := ""
		if len(rest) >= 2 {
			sess = rest[1]
		}
		return layout.SwapIdePane(tc, rest[0], sess, os.Stderr)

	default:
		fmt.Fprintf(os.Stderr, "Error: Unknown internal operation '%s'.\n", op)
		return 1
	}
}

func runList(args []string) int {
	plain, jsonOut := false, false
	for _, a := range args {
		switch a {
		case "--plain":
			plain = true
		case "--json":
			jsonOut = true
		default:
			fmt.Fprintf(os.Stderr, "Error: Unknown 'ide list' option '%s' (expected: --plain or --json).\n", a)
			return 1
		}
	}
	if plain && jsonOut {
		fmt.Fprintln(os.Stderr, "Error: '--plain' and '--json' cannot be combined.")
		return 1
	}
	if envpath.WhichExecutable("tmux") == "" {
		if jsonOut {
			fmt.Println("[]")
			return 0
		}
		if plain {
			return 0
		}
		fmt.Fprintln(os.Stderr, "Error: 'tmux' is not installed. Run './setup.sh' to install core packages.")
		return 1
	}
	tc := tmux.Default()
	return fleet.PrintList(tc, os.Stdout, plain, jsonOut, tty.IsCharTTY(os.Stdout))
}

func looksLikeJSONObj(raw string) bool {
	s := strings.TrimSpace(raw)
	return len(s) >= 2 && strings.HasPrefix(s, "{") && strings.HasSuffix(s, "}")
}

func runState(tc *tmux.Client, subArgs []string) int {
	var stateVal, msg, sess string
	var jsonArgs []string
	subEnd := false
	for j := 0; j < len(subArgs); j++ {
		a := subArgs[j]
		switch {
		case !subEnd && a == "--":
			subEnd = true
		case !subEnd && (a == "-m" || a == "--message"):
			if j+1 >= len(subArgs) {
				fmt.Fprintln(os.Stderr, "Error: '--message' requires a text string.")
				return 1
			}
			msg = subArgs[j+1]
			j++
		case !subEnd && strings.HasPrefix(a, "--message="):
			msg = a[len("--message="):]
		case !subEnd && strings.HasPrefix(a, "-"):
			fmt.Fprintf(os.Stderr, "Error: Unknown 'ide state' option '%s'.\n", a)
			return 1
		case stateVal == "":
			stateVal = a
		case looksLikeJSONObj(a):
			jsonArgs = append(jsonArgs, a)
		case sess == "":
			sess = a
		default:
			fmt.Fprintf(os.Stderr, "Error: Unexpected extra argument '%s'.\n", a)
			return 1
		}
	}
	if stateVal == "" {
		fmt.Fprintln(os.Stderr, "Error: 'ide state' requires a state (running, approval, quota, done, or idle).")
		return 1
	}
	stdinRaw := fleet.DrainHookStdin(os.Stdin)
	return fleet.SetAgentState(tc, stateVal, sess, msg, jsonArgs, stdinRaw, os.Stderr)
}

func runAck(tc *tmux.Client, subArgs []string) int {
	var targets []string
	subEnd := false
	for _, a := range subArgs {
		switch {
		case subEnd:
			targets = append(targets, a)
		case a == "--":
			subEnd = true
		case strings.HasPrefix(a, "-"):
			fmt.Fprintf(os.Stderr, "Error: Unknown 'ide ack' option '%s'.\n", a)
			return 1
		default:
			targets = append(targets, a)
		}
	}
	return fleet.AckAISession(tc, targets, false, true, false)
}

func runPR(tc *tmux.Client, subArgs []string) int {
	var pos []string
	for _, a := range subArgs {
		if a == "--" {
			continue
		}
		if strings.HasPrefix(a, "-") {
			fmt.Fprintf(os.Stderr, "Error: Unexpected 'ide pr' argument '%s'.\n", a)
			return 1
		}
		pos = append(pos, a)
	}
	if len(pos) > 1 {
		fmt.Fprintf(os.Stderr, "Error: Unexpected 'ide pr' argument '%s'.\n", pos[1])
		return 1
	}
	target := ""
	if len(pos) == 1 {
		target = pos[0]
	}
	return fleet.OpenSessionPR(tc, target, os.Stderr)
}

func runVCS(args []string) int {
	if len(args) == 0 || args[0] == "-h" || args[0] == "--help" {
		fmt.Println(vcsUsage)
		return 0
	}
	switch args[0] {
	case "summary":
		jsonOut := false
		dir := ""
		for _, a := range args[1:] {
			switch a {
			case "--json":
				jsonOut = true
			case "-h", "--help":
				fmt.Println(vcsUsage)
				return 0
			default:
				if dir == "" {
					dir = a
				}
			}
		}
		if dir == "" {
			dir = envpath.SafeGetwd()
		}
		res := vcs.Summary(dir)
		if jsonOut {
			raw, _ := json.Marshal(res)
			fmt.Println(string(raw))
			return 0
		}
		dirtyStr := "0"
		if res.Dirty {
			dirtyStr = "1"
		}
		fmt.Printf("%s|%s|%s|%s\n", res.BranchBadge, dirtyStr, res.Detail, res.PRURL)
		return 0

	case "pr-url":
		if len(args) < 3 {
			fmt.Fprintln(os.Stderr, "Usage: ide vcs pr-url <remote-url> <pr-number> [forge-hint]")
			return 1
		}
		hint := ""
		if len(args) >= 4 {
			hint = args[3]
		}
		url := vcs.BuildForgePRURL(args[1], args[2], hint)
		if url == "" {
			return 1
		}
		fmt.Println(url)
		return 0

	case "pr-badge":
		if len(args) < 4 {
			fmt.Fprintln(os.Stderr, "Usage: ide vcs pr-badge <branch> <upstream> <gitdir> [commondir] [worktree-root]")
			return 1
		}
		commonDir := args[3]
		if len(args) >= 5 && args[4] != "" {
			commonDir = args[4]
		}
		wtRoot := ""
		if len(args) >= 6 {
			wtRoot = args[5]
		}
		num, url := vcs.ResolveGitPRBadge(args[1], args[2], args[3], commonDir, wtRoot)
		if num == "" {
			return 0
		}
		fmt.Printf("%s|%s\n", num, url)
		return 0

	case "stale":
		dir := ""
		if len(args) >= 2 {
			dir = args[1]
		} else {
			dir = envpath.SafeGetwd()
		}
		vcs.MarkGitPRCacheStale(dir)
		return 0

	default:
		fmt.Fprintf(os.Stderr, "Error: Unknown 'ide vcs' subcommand '%s'.\n", args[0])
		return 1
	}
}

func runMonitor() int {
	envpath.CalibratePath()
	for _, mon := range []string{"btop", "htop", "top"} {
		if path, err := exec.LookPath(mon); err == nil {
			_ = syscall.Exec(path, []string{mon}, os.Environ())
		}
	}
	fmt.Fprintln(os.Stderr, "Error: Neither 'btop', 'htop', nor 'top' is installed.")
	return 1
}

const vcsUsage = `Usage: ide vcs <SUBCOMMAND> [ARGS...]

Unified Jujutsu and Git repository, five-forge PR/MR URL, and status helper shared by Zsh, Bash, and ide.

Subcommands:
  summary [--json] [DIR]                                Print branch, bookmark, dirty state, detail, and PR URL
  pr-url <URL> <PR> [FORGE]                             Build forge PR or MR URL across 5 Git forges
  pr-badge <BRANCH> <UPSTREAM> <GITDIR> [COMMON] [WT]   Resolve PR badge from .git/config or Tier 0.5 cache
  stale [DIR]                                           Mark git-pr-prompt cache timestamps stale`
