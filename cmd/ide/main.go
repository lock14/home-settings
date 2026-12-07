// Command ide is the compiled zero-dependency Go workspace CLI for
// home-settings (Tmux + Neovim MsgPack-RPC + parallel AI agents + unified VCS).
package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/lock14/home-settings/internal/constants"
	"github.com/lock14/home-settings/internal/keys"
	"github.com/lock14/home-settings/internal/layout"
	"github.com/lock14/home-settings/internal/links"
	"github.com/lock14/home-settings/internal/preview"
	"github.com/lock14/home-settings/internal/sessions"
	"github.com/lock14/home-settings/internal/tmux"
)

var publicSubcommands = map[string]bool{
	"list":     true,
	"switch":   true,
	"new":      true,
	"dir":      true,
	"open-dir": true,
	"agent":    true,
	"next":     true,
	"cd":       true,
	"refresh":  true,
	"quit":     true,
	"open":     true,
	"send":     true,
	"state":    true,
	"ack":      true,
	"pr":       true,
	"keys":     true,
	"monitor":  true,
	"vcs":      true,
}

func init() {
	layout.OnUndockPreview = func(tc *tmux.Client, swSess, targetSess string) {
		preview.SyncSwitcherSlotPreview(tc, swSess, targetSess, nil, "")
	}
}

func main() {
	os.Exit(run(os.Args[1:]))
}

func resolveIdeSelf() string {
	rawSelf := os.Getenv("IDE_SELF")
	_ = os.Unsetenv("IDE_SELF")
	if rawSelf != "" {
		if abs, err := filepath.Abs(rawSelf); err == nil {
			return abs
		}
		return rawSelf
	}
	if exe, err := os.Executable(); err == nil {
		if abs, aerr := filepath.Abs(exe); aerr == nil {
			return abs
		}
		return exe
	}
	return os.Args[0]
}

func run(args []string) int {
	ideSelf := resolveIdeSelf()

	// Ultra-fast paths before PATH calibration or tmux lookup.
	if len(args) == 1 {
		switch args[0] {
		case "-h", "--help":
			fmt.Println(constants.UsageText)
			return 0
		case "keys":
			return keys.Run()
		case "monitor":
			return runMonitor()
		}
	}

	constants.CalibratePath()
	_ = os.Setenv("FORCE_HYPERLINK", "1")

	if len(args) > 0 && args[0] == "_internal" {
		return dispatchInternal(args[1:])
	}

	layoutMode := "3pane"
	action := "launch"
	detachMode := os.Getenv("IDE_NO_ATTACH") == "1"
	hadEnvAICLI := strings.TrimSpace(os.Getenv("IDE_AI_CLI")) != ""
	aiCLI := os.Getenv("IDE_AI_CLI")
	if aiCLI == "" {
		aiCLI = "agy"
	}
	aiCLIFromFlag := false
	wantHelp := false

	i := 0
	n := len(args)
	endOfOpts := false
	var launchTargets []string

	for i < n {
		arg := args[i]
		switch {
		case endOfOpts:
			launchTargets = append(launchTargets, arg)
			i++
		case arg == "--":
			endOfOpts = true
			i++
		case arg == "-h" || arg == "--help":
			wantHelp = true
			i++
		case arg == "--2pane":
			layoutMode = "2pane"
			i++
		case arg == "--agent" || strings.HasPrefix(arg, "--agent="):
			val, nextI, ok := extractOptValue(args, i, "--agent", "an argument (agy, claude, or codex)")
			if !ok {
				return 1
			}
			aiCLI = val
			aiCLIFromFlag = true
			i = nextI
		case arg == "-d" || arg == "--detach":
			detachMode = true
			i++
		case (arg == "-s" || arg == "switch") && len(launchTargets) == 0:
			action = "switch"
			i++
			goto doneLeading
		case (arg == "-n" || arg == "new") && len(launchTargets) == 0:
			action = "new"
			i++
			goto doneLeading
		case (arg == "-o" || arg == "dir" || arg == "open-dir") && len(launchTargets) == 0:
			action = "dir"
			i++
			goto doneLeading
		case publicSubcommands[arg] && len(launchTargets) == 0:
			action = arg
			i++
			goto doneLeading
		case strings.HasPrefix(arg, "-"):
			fmt.Fprintf(os.Stderr, "Error: Unknown option '%s' (run 'ide --help' for usage).\n", arg)
			return 1
		default:
			launchTargets = append(launchTargets, arg)
			i++
		}
	}
doneLeading:
	subArgs := args[i:]

	if action == "vcs" {
		return runVCS(subArgs)
	}

	if !wantHelp {
		for _, sa := range subArgs {
			if sa == "--" {
				break
			}
			if sa == "-h" || sa == "--help" {
				wantHelp = true
				break
			}
		}
	}

	if wantHelp {
		if txt, ok := constants.SubcommandUsage[action]; ok {
			fmt.Println(txt)
		} else {
			fmt.Println(constants.UsageText)
		}
		return 0
	}

	if len(launchTargets) > 1 {
		fmt.Fprintf(os.Stderr, "Error: Unexpected extra argument '%s'.\n", launchTargets[1])
		return 1
	}

	if !normalizeAICLI(aiCLI, aiCLIFromFlag) {
		return 1
	}
	aiCLI = os.Getenv("IDE_AI_CLI")

	switch action {
	case "keys":
		if len(subArgs) > 0 {
			fmt.Fprintf(os.Stderr, "Error: Unknown 'ide keys' argument '%s'.\n", subArgs[0])
			return 1
		}
		return keys.Run()

	case "monitor":
		if len(subArgs) > 0 {
			fmt.Fprintf(os.Stderr, "Error: Unknown 'ide monitor' argument '%s'.\n", subArgs[0])
			return 1
		}
		return runMonitor()

	case "list":
		return runList(subArgs)
	}

	if !requireTmux() {
		return 1
	}
	tc := tmux.Default()

	switch action {
	case "switch", "new", "dir":
		targetArg := ""
		subEnd := false
		for j := 0; j < len(subArgs); {
			sa := subArgs[j]
			switch {
			case subEnd:
				if targetArg != "" {
					fmt.Fprintf(os.Stderr, "Error: Unexpected extra argument '%s'.\n", sa)
					return 1
				}
				targetArg = sa
				j++
			case sa == "--":
				subEnd = true
				j++
			case sa == "--2pane":
				layoutMode = "2pane"
				j++
			case sa == "--agent" || strings.HasPrefix(sa, "--agent="):
				val, nextJ, ok := extractOptValue(subArgs, j, "--agent", "an argument (agy, claude, or codex)")
				if !ok || !normalizeAICLI(val, true) {
					return 1
				}
				aiCLI = os.Getenv("IDE_AI_CLI")
				aiCLIFromFlag = true
				j = nextJ
			case sa == "-d" || sa == "--detach":
				detachMode = true
				j++
			case strings.HasPrefix(sa, "-"):
				fmt.Fprintf(os.Stderr, "Error: Unknown 'ide %s' option '%s'.\n", action, sa)
				return 1
			default:
				if targetArg != "" {
					fmt.Fprintf(os.Stderr, "Error: Unexpected extra argument '%s'.\n", sa)
					return 1
				}
				targetArg = sa
				j++
			}
		}
		opts := sessions.LaunchOpts{
			TargetArg: targetArg, IdeSelf: ideSelf, LayoutMode: layoutMode,
			AICLI: aiCLI, AICLIFromFlag: aiCLIFromFlag, HadEnvAICLI: hadEnvAICLI, DetachOnly: detachMode,
		}
		switch action {
		case "switch":
			return sessions.RunSessionsPicker(tc, opts, os.Stdout, os.Stderr)
		case "new":
			return sessions.RunNewWorkspaceCommand(tc, opts, os.Stderr)
		default:
			return sessions.RunOpenDirPicker(tc, opts, os.Stderr)
		}

	case "agent":
		var agentPos []string
		subEnd := false
		for _, sa := range subArgs {
			switch {
			case subEnd:
				agentPos = append(agentPos, sa)
			case sa == "--":
				subEnd = true
			case strings.HasPrefix(sa, "-"):
				fmt.Fprintf(os.Stderr, "Error: Unknown 'ide agent' option '%s'.\n", sa)
				return 1
			default:
				agentPos = append(agentPos, sa)
			}
		}
		if len(agentPos) > 2 {
			fmt.Fprintf(os.Stderr, "Error: Unexpected extra argument '%s'.\n", agentPos[2])
			return 1
		}
		reqCLI, reqSess := "", ""
		if len(agentPos) >= 1 {
			reqCLI = agentPos[0]
		}
		if len(agentPos) >= 2 {
			reqSess = agentPos[1]
		}
		if len(agentPos) == 1 && reqCLI != "restart" &&
			reqCLI != "agy" && reqCLI != "claude" && reqCLI != "codex" && reqCLI != "openai" {
			candSess := tc.ResolveTargetSession(reqCLI)
			if candSess != "" && tc.SessionExists(candSess) && tc.CheckIsIdeSession(candSess) {
				reqCLI, reqSess = "", candSess
			}
		}
		if reqCLI != "" && reqCLI != "restart" {
			if !normalizeAICLI(reqCLI, true) {
				return 1
			}
			reqCLI = os.Getenv("IDE_AI_CLI")
		}
		return sessions.RunAgentCommand(tc, reqCLI, reqSess, ideSelf, os.Stderr)

	case "next":
		if len(subArgs) > 1 || (len(subArgs) > 0 && strings.HasPrefix(subArgs[0], "-")) {
			bad := subArgs[0]
			if len(subArgs) > 1 && !strings.HasPrefix(subArgs[0], "-") {
				bad = subArgs[1]
			}
			fmt.Fprintf(os.Stderr, "Error: Unexpected 'ide next' argument '%s'.\n", bad)
			return 1
		}
		arg0 := ""
		if len(subArgs) > 0 {
			arg0 = subArgs[0]
		}
		return sessions.NextAttention(tc, arg0, os.Stdout, os.Stderr)

	case "cd":
		var cdPos []string
		subEnd := false
		for _, sa := range subArgs {
			switch {
			case subEnd:
				cdPos = append(cdPos, sa)
			case sa == "--":
				subEnd = true
			case sa == "--reset" || sa == "-":
				cdPos = append(cdPos, sa)
			case strings.HasPrefix(sa, "-"):
				fmt.Fprintf(os.Stderr, "Error: Unknown 'ide cd' option '%s'.\n", sa)
				return 1
			default:
				cdPos = append(cdPos, sa)
			}
		}
		if len(cdPos) > 2 {
			fmt.Fprintf(os.Stderr, "Error: Unexpected extra argument '%s'.\n", cdPos[2])
			return 1
		}
		cdTarget := constants.SafeGetwd()
		if len(cdPos) >= 1 {
			cdTarget = cdPos[0]
		}
		cdSess := ""
		if len(cdPos) >= 2 {
			cdSess = cdPos[1]
		}
		return layout.CdIdeWorkspace(tc, cdTarget, cdSess, os.Stderr)

	case "refresh":
		var pos []string
		for _, sa := range subArgs {
			if sa != "--" {
				pos = append(pos, sa)
			}
		}
		for _, a := range pos {
			if strings.HasPrefix(a, "-") {
				fmt.Fprintf(os.Stderr, "Error: Unexpected 'ide refresh' argument '%s'.\n", a)
				return 1
			}
		}
		if len(pos) > 1 {
			fmt.Fprintf(os.Stderr, "Error: Unexpected 'ide refresh' argument '%s'.\n", pos[1])
			return 1
		}
		arg0 := ""
		if len(pos) == 1 {
			arg0 = pos[0]
		}
		return layout.RefreshIdeSessions(tc, arg0, ideSelf, os.Stdout, os.Stderr)

	case "quit":
		forceQuit := false
		var quitTargets []string
		subEnd := false
		for _, sa := range subArgs {
			switch {
			case subEnd:
				quitTargets = append(quitTargets, sa)
			case sa == "--":
				subEnd = true
			case sa == "-f" || sa == "--force":
				forceQuit = true
			case strings.HasPrefix(sa, "-"):
				fmt.Fprintf(os.Stderr, "Error: Unknown 'ide quit' option '%s'.\n", sa)
				return 1
			default:
				quitTargets = append(quitTargets, sa)
			}
		}
		return layout.QuitIde(tc, quitTargets, forceQuit, forceQuit, os.Stdout, os.Stderr)

	case "open":
		focusOpen := true
		var openPos []string
		subEnd := false
		for _, sa := range subArgs {
			switch {
			case subEnd:
				openPos = append(openPos, sa)
			case sa == "--":
				subEnd = true
			case (sa == "-p" || sa == "--preview") && len(openPos) == 0:
				focusOpen = false
			case strings.HasPrefix(sa, "-") && !(len(openPos) > 0 && isPosLineArg(sa)):
				fmt.Fprintf(os.Stderr, "Error: Unknown 'ide open' option '%s'.\n", sa)
				return 1
			default:
				openPos = append(openPos, sa)
			}
		}
		if len(openPos) == 0 || openPos[0] == "" {
			fmt.Fprintln(os.Stderr, "Error: 'ide open' requires a file path.")
			return 1
		}
		openFile := openPos[0]
		openLine := ""
		openSess := ""
		restOpen := openPos[1:]
		if len(restOpen) > 0 && isPosLineArg(restOpen[0]) {
			candLine := restOpen[0]
			if strings.HasPrefix(candLine, "+") || len(restOpen) >= 2 || !tc.SessionExists(candLine) {
				openLine = strings.TrimLeft(candLine, "+")
				restOpen = restOpen[1:]
			}
		}
		if len(restOpen) > 1 {
			fmt.Fprintf(os.Stderr, "Error: Unexpected extra argument '%s'.\n", restOpen[1])
			return 1
		}
		if len(restOpen) == 1 {
			openSess = restOpen[0]
		}
		return links.OpenInEditor(tc, openFile, focusOpen, openSess, openLine, os.Stderr)

	case "send":
		sendMode, sendPayload := "", ""
		sendNoFocus, sendSwitch := false, false
		var sendPos []string
		subEnd := false
		for j := 0; j < len(subArgs); {
			sa := subArgs[j]
			switch {
			case subEnd:
				sendPos = append(sendPos, sa)
				j++
			case sa == "--":
				subEnd = true
				j++
			case sa == "--stdin":
				sendMode = "stdin"
				j++
			case sa == "--ref" || strings.HasPrefix(sa, "--ref="):
				if strings.Contains(sa, "=") {
					sendPayload = strings.SplitN(sa, "=", 2)[1]
					j++
				} else {
					if j+1 >= len(subArgs) {
						fmt.Fprintln(os.Stderr, "Error: '--ref' requires a file path.")
						return 1
					}
					sendPayload = subArgs[j+1]
					j += 2
				}
				sendMode = "ref"
			case sa == "--text" || strings.HasPrefix(sa, "--text="):
				if strings.Contains(sa, "=") {
					sendPayload = strings.SplitN(sa, "=", 2)[1]
					j++
				} else {
					if j+1 >= len(subArgs) {
						fmt.Fprintln(os.Stderr, "Error: '--text' requires a text string.")
						return 1
					}
					sendPayload = subArgs[j+1]
					j += 2
				}
				sendMode = "text"
			case sa == "--no-focus":
				sendNoFocus = true
				sendSwitch = false
				j++
			case sa == "--switch":
				sendSwitch = true
				sendNoFocus = false
				j++
			case strings.HasPrefix(sa, "-"):
				fmt.Fprintf(os.Stderr, "Error: Unknown 'ide send' option '%s'.\n", sa)
				return 1
			default:
				sendPos = append(sendPos, sa)
				j++
			}
		}
		if sendMode == "" && len(sendPos) > 0 {
			sendMode = "text"
			sendPayload = sendPos[0]
			sendPos = sendPos[1:]
		}
		if len(sendPos) > 1 {
			fmt.Fprintf(os.Stderr, "Error: Unexpected extra argument '%s'.\n", sendPos[1])
			return 1
		}
		sendSess := ""
		if len(sendPos) == 1 {
			sendSess = sendPos[0]
		}
		return links.SendToAI(tc, sendMode, sendPayload, sendNoFocus, sendSwitch, sendSess, os.Stdin, os.Stderr)

	case "state":
		return runState(tc, subArgs)

	case "ack":
		return runAck(tc, subArgs)

	case "pr":
		return runPR(tc, subArgs)
	}

	launchTarget := ""
	if len(launchTargets) > 0 {
		launchTarget = launchTargets[0]
	}
	tc.DiscoverDisplayEnv(launchTarget, os.Getenv("TMUX") == "")
	return layout.LaunchOrAttachWorkspace(tc, launchTarget, layoutMode, aiCLIFromFlag, detachMode, os.Stderr)
}
