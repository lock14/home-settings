package main

import (
	"fmt"
	"os"
	"strings"

	"github.com/lock14/home-settings/internal/constants"
	"github.com/lock14/home-settings/internal/envpath"
	"github.com/lock14/home-settings/internal/layout"
	"github.com/lock14/home-settings/internal/links"
	"github.com/lock14/home-settings/internal/sessions"
	"github.com/lock14/home-settings/internal/tmux"
)

type leadingOpts struct {
	layoutMode    string
	action        string
	detachMode    bool
	hadEnvAICLI   bool
	aiCLI         string
	aiCLIFromFlag bool
	wantHelp      bool
	launchTargets []string
}

func printHelp(action string) {
	if txt, ok := constants.SubcommandUsage[action]; ok {
		fmt.Println(txt)
		return
	}
	fmt.Println(constants.UsageText)
}

func parseLeadingArgs(args []string) (leadingOpts, []string, int) {
	o := leadingOpts{
		layoutMode:  "3pane",
		action:      "launch",
		detachMode:  os.Getenv("IDE_NO_ATTACH") == "1",
		hadEnvAICLI: strings.TrimSpace(os.Getenv("IDE_AI_CLI")) != "",
		aiCLI:       os.Getenv("IDE_AI_CLI"),
	}
	if o.aiCLI == "" {
		o.aiCLI = "agy"
	}

	i, n := 0, len(args)
	endOfOpts := false
	for i < n {
		arg := args[i]
		switch {
		case endOfOpts:
			o.launchTargets = append(o.launchTargets, arg)
			i++
		case arg == "--":
			endOfOpts = true
			i++
		case arg == "-h" || arg == "--help":
			o.wantHelp = true
			i++
		case arg == "--2pane":
			o.layoutMode = "2pane"
			i++
		case arg == "--agent" || strings.HasPrefix(arg, "--agent="):
			val, nextI, ok := extractOptValue(args, i, "--agent", "an argument (agy, claude, or codex)")
			if !ok {
				return o, nil, 1
			}
			o.aiCLI = val
			o.aiCLIFromFlag = true
			i = nextI
		case arg == "-d" || arg == "--detach":
			o.detachMode = true
			i++
		case (arg == "-s" || arg == "switch") && len(o.launchTargets) == 0:
			o.action = "switch"
			i++
			goto doneLeading
		case (arg == "-n" || arg == "new") && len(o.launchTargets) == 0:
			o.action = "new"
			i++
			goto doneLeading
		case (arg == "-o" || arg == "dir" || arg == "open-dir") && len(o.launchTargets) == 0:
			o.action = "dir"
			i++
			goto doneLeading
		case publicSubcommands[arg] && len(o.launchTargets) == 0:
			o.action = arg
			i++
			goto doneLeading
		case strings.HasPrefix(arg, "-"):
			fmt.Fprintf(os.Stderr, "Error: Unknown option '%s' (run 'ide --help' for usage).\n", arg)
			return o, nil, 1
		default:
			o.launchTargets = append(o.launchTargets, arg)
			i++
		}
	}
doneLeading:
	subArgs := args[i:]
	if !o.wantHelp {
		for _, sa := range subArgs {
			if sa == "--" {
				break
			}
			if sa == "-h" || sa == "--help" {
				o.wantHelp = true
				break
			}
		}
	}
	return o, subArgs, 0
}

func runPickerAction(tc *tmux.Client, ideSelf string, o leadingOpts, subArgs []string) int {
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
			o.layoutMode = "2pane"
			j++
		case sa == "--agent" || strings.HasPrefix(sa, "--agent="):
			val, nextJ, ok := extractOptValue(subArgs, j, "--agent", "an argument (agy, claude, or codex)")
			if !ok || !normalizeAICLI(val, true) {
				return 1
			}
			o.aiCLI = os.Getenv("IDE_AI_CLI")
			o.aiCLIFromFlag = true
			j = nextJ
		case sa == "-d" || sa == "--detach":
			o.detachMode = true
			j++
		case strings.HasPrefix(sa, "-"):
			fmt.Fprintf(os.Stderr, "Error: Unknown 'ide %s' option '%s'.\n", o.action, sa)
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
		TargetArg: targetArg, IdeSelf: ideSelf, LayoutMode: o.layoutMode,
		AICLI: o.aiCLI, AICLIFromFlag: o.aiCLIFromFlag, HadEnvAICLI: o.hadEnvAICLI, DetachOnly: o.detachMode,
	}
	switch o.action {
	case "switch":
		return sessions.RunSessionsPicker(tc, opts, os.Stdout, os.Stderr)
	case "new":
		return sessions.RunNewWorkspaceCommand(tc, opts, os.Stderr)
	default:
		return sessions.RunOpenDirPicker(tc, opts, os.Stderr)
	}
}

func runAgent(tc *tmux.Client, ideSelf string, subArgs []string) int {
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
}

func runNext(tc *tmux.Client, subArgs []string) int {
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
}

func runCd(tc *tmux.Client, subArgs []string) int {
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
	cdTarget := envpath.SafeGetwd()
	if len(cdPos) >= 1 {
		cdTarget = cdPos[0]
	}
	cdSess := ""
	if len(cdPos) >= 2 {
		cdSess = cdPos[1]
	}
	return layout.CdIdeWorkspace(tc, cdTarget, cdSess, os.Stderr)
}

func runRefresh(tc *tmux.Client, ideSelf string, subArgs []string) int {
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
}

func runQuit(tc *tmux.Client, subArgs []string) int {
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
}

func runOpen(tc *tmux.Client, subArgs []string) int {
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
}

func runSend(tc *tmux.Client, subArgs []string) int {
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
}
