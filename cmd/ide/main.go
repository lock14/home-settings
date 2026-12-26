// Command ide is the compiled zero-dependency Go workspace CLI for
// home-settings (Tmux + Neovim MsgPack-RPC + parallel AI agents + unified VCS).
package main

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/lock14/home-settings/internal/envpath"
	"github.com/lock14/home-settings/internal/keys"
	"github.com/lock14/home-settings/internal/layout"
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
			printHelp("")
			return 0
		case "keys":
			return keys.Run()
		case "monitor":
			return runMonitor()
		}
	}

	envpath.CalibratePath()
	_ = os.Setenv("FORCE_HYPERLINK", "1")

	if len(args) > 0 && args[0] == "_internal" {
		return dispatchInternal(args[1:])
	}

	opts, subArgs, rc := parseLeadingArgs(args)
	if rc != 0 {
		return rc
	}
	if opts.action == "vcs" {
		return runVCS(subArgs)
	}
	if opts.wantHelp {
		printHelp(opts.action)
		return 0
	}
	if len(opts.launchTargets) > 1 {
		fmt.Fprintf(os.Stderr, "Error: Unexpected extra argument '%s'.\n", opts.launchTargets[1])
		return 1
	}
	if !normalizeAICLI(opts.aiCLI, opts.aiCLIFromFlag) {
		return 1
	}
	opts.aiCLI = os.Getenv("IDE_AI_CLI")

	switch opts.action {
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

	switch opts.action {
	case "switch", "new", "dir":
		return runPickerAction(tc, ideSelf, opts, subArgs)
	case "agent":
		return runAgent(tc, ideSelf, subArgs)
	case "next":
		return runNext(tc, subArgs)
	case "cd":
		return runCd(tc, subArgs)
	case "refresh":
		return runRefresh(tc, ideSelf, subArgs)
	case "quit":
		return runQuit(tc, subArgs)
	case "open":
		return runOpen(tc, subArgs)
	case "send":
		return runSend(tc, subArgs)
	case "state":
		return runState(tc, subArgs)
	case "ack":
		return runAck(tc, subArgs)
	case "pr":
		return runPR(tc, subArgs)
	}

	launchTarget := ""
	if len(opts.launchTargets) > 0 {
		launchTarget = opts.launchTargets[0]
	}
	tc.DiscoverDisplayEnv(launchTarget, os.Getenv("TMUX") == "")
	return layout.LaunchOrAttachWorkspace(
		tc, launchTarget, opts.layoutMode, opts.aiCLIFromFlag, opts.detachMode, os.Stderr,
	)
}
