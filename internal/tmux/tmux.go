// Package tmux wraps tmux IPC behind an injectable Runner interface with
// exact =NAME: session targeting for safe unit testing and zero prefix collisions.
package tmux

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"strings"
	"time"

	"github.com/lock14/home-settings/internal/ansi"
	"github.com/lock14/home-settings/internal/constants"
)

const defaultTmuxTimeout = 10 * time.Second

func isLongLivedTmuxCmd(args []string) bool {
	i := 0
	for i < len(args) {
		a := args[i]
		if a == "-S" || a == "-L" || a == "-f" {
			i += 2
			continue
		}
		if strings.HasPrefix(a, "-") {
			i++
			continue
		}
		switch a {
		case "display-popup", "wait-for":
			return true
		case "attach-session":
			for _, rest := range args[i+1:] {
				if rest == "-c" {
					return false
				}
			}
			return true
		}
		return false
	}
	return false
}

// EscapeTmuxFormat escapes '#' and '%' and strips control bytes so tmux display-message
// never expands '#(...)' shell commands or strftime directives.
func EscapeTmuxFormat(s string) string {
	clean := ansi.SanitizeTerminalText(s)
	clean = strings.ReplaceAll(clean, "#", "##")
	clean = strings.ReplaceAll(clean, "%", "%%")
	return clean
}

// Runner executes tmux CLI invocations and returns (stdout, exitCode).
type Runner interface {
	Run(args ...string) (string, int)
}

// ExecRunner invokes the live tmux binary on PATH.
type ExecRunner struct{}

// Run executes `tmux args...` with stdin closed and stderr discarded.
func (ExecRunner) Run(args ...string) (string, int) {
	return (ExecRunner{}).RunWithInput(nil, args...)
}

// RunWithInput executes `tmux args...` with optional stdin bytes and stderr discarded.
func (ExecRunner) RunWithInput(input []byte, args ...string) (string, int) {
	var cmd *exec.Cmd
	var cancel context.CancelFunc
	if isLongLivedTmuxCmd(args) {
		cmd = exec.Command("tmux", args...)
	} else {
		var ctx context.Context
		ctx, cancel = context.WithTimeout(context.Background(), defaultTmuxTimeout)
		defer cancel()
		cmd = exec.CommandContext(ctx, "tmux", args...)
	}
	if input != nil {
		cmd.Stdin = bytes.NewReader(input)
	}
	var stdout bytes.Buffer
	cmd.Stdout = &stdout
	err := cmd.Run()
	if err == nil {
		return stdout.String(), 0
	}
	if ee, ok := err.(*exec.ExitError); ok {
		return stdout.String(), ee.ExitCode()
	}
	return "", 1
}

// InputRunner is an optional Runner extension supporting stdin payloads.
type InputRunner interface {
	RunWithInput(input []byte, args ...string) (string, int)
}

// RunInput runs tmux with stdin payload when supported by the underlying Runner.
func (c *Client) RunInput(input []byte, args ...string) (string, int) {
	if ir, ok := c.Runner.(InputRunner); ok {
		return ir.RunWithInput(input, args...)
	}
	return c.Runner.Run(args...)
}

// Client wraps a Runner with high-level IDE session queries.
type Client struct {
	Runner Runner
}

// Default returns a Client backed by the live tmux binary.
func Default() *Client {
	return &Client{Runner: ExecRunner{}}
}

// Out runs tmux and returns stdout stripped of trailing CR/LF.
func (c *Client) Out(args ...string) string {
	out, _ := c.Runner.Run(args...)
	return strings.TrimRight(out, "\r\n")
}

// SessionExists returns true when an exact tmux session =sess exists.
func (c *Client) SessionExists(sess string) bool {
	if sess == "" {
		return false
	}
	_, rc := c.Runner.Run("has-session", "-t", "="+sess)
	return rc == 0
}

// IsPopupSessionName returns true for ephemeral popup/switcher sessions (ai-*, agy-*).
func IsPopupSessionName(name string) bool {
	return strings.HasPrefix(name, "ai-") || strings.HasPrefix(name, "agy-")
}

// IsIdeSessionMeta returns true when tmux metadata marks a managed IDE session.
func IsIdeSessionMeta(sessName, ideSess, ideSock, ideWin string) bool {
	if sessName == "" || IsPopupSessionName(sessName) {
		return false
	}
	return ideSess != "" || ideSock != "" || ideWin != "" || strings.HasPrefix(sessName, "ide-")
}

// CurrentIdeSession resolves the caller's exact IDE session via $TMUX_PANE or $TMUX.
func (c *Client) CurrentIdeSession() string {
	tmuxEnv := os.Getenv("TMUX")
	if tmuxEnv == "" {
		return ""
	}
	parts := strings.Split(tmuxEnv, ",")
	if len(parts) < 3 {
		return ""
	}
	serverPID := parts[len(parts)-2]
	lastPart := strings.TrimPrefix(parts[len(parts)-1], "$")
	target := os.Getenv("TMUX_PANE")
	if target == "" && lastPart != "" {
		target = "$" + lastPart
	}
	if target == "" {
		return ""
	}
	fmtStr := strings.Join([]string{
		"#{pid}",
		"#{session_name}",
		"#{@ide_session}",
		"#{@ide_socket}",
		"#{@ide_main_win}",
		"#{@ide_owner_sess}",
		"#{@ide_sw_docked_sess}",
		"#{@ide_sw_selected_sess}",
	}, constants.TmuxSep)
	found := c.Out("display-message", "-p", "-t", target, fmtStr)
	if !strings.Contains(found, constants.TmuxSep) {
		return ""
	}
	cols := strings.Split(found, constants.TmuxSep)
	for len(cols) < 8 {
		cols = append(cols, "")
	}
	if serverPID != "" && cols[0] != "" && cols[0] != serverPID {
		return ""
	}
	if IsIdeSessionMeta(cols[1], cols[2], cols[3], cols[4]) {
		return cols[1]
	}
	if constants.IsSwitcherSessionName(cols[1]) {
		cands := []string{
			strings.TrimSpace(cols[5]),
			strings.TrimSpace(cols[6]),
			strings.TrimSpace(cols[7]),
		}
		for _, cand := range cands {
			if cand != "" && c.CheckIsIdeSession(cand) {
				return cand
			}
		}
	}
	return ""
}

// SessionHasFocusedClient returns true when an attached client on sess has focus.
func (c *Client) SessionHasFocusedClient(sess string) bool {
	if sess == "" {
		return false
	}
	out := c.Out("list-clients", "-t", "="+sess, "-F", "#{client_flags}")
	if out == "" {
		return false
	}
	for _, ln := range strings.Split(out, "\n") {
		for _, tok := range strings.Split(strings.TrimSpace(ln), ",") {
			if tok == "focused" {
				return true
			}
		}
	}
	return false
}
