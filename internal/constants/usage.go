package constants

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// TmuxWordSeps lists delimiters used for mouse-word link extraction in tmux.
const TmuxWordSeps = " ()[]{}<>\"'`,;*"

// UsageText is the top-level CLI usage text for `ide --help`.
const UsageText = `Usage:
  ide [OPTIONS] [DIR | SESSION]
  ide <COMMAND> [ARGS...]

Launch or attach to a Solarized Dark Tmux, Neovim, and AI IDE workspace, or manage active sessions.

Launch Options:
  --2pane                  Launch 2-pane side-by-side layout (default: 3-pane inverted-T)
  --agent <CLI>            Select AI CLI agent: agy (default), claude, or codex (overrides $IDE_AI_CLI)
  -d, --detach             Create or update workspace session in background without attaching
  -h, --help               Show help (pass after a command for command-specific help)

Workspace and Fleet Commands:
  list [--plain | --json]  List active IDE sessions (status table, raw names, or JSON array)
  switch, -s [SESSION]     Open interactive multi-session IDE workspace switcher (Alt+w)
  new, -n [NAME]           Create a new workspace via hook or mkdir and launch IDE (Alt+n)
  dir, -o [QUERY]          Open interactive existing-directory workspace picker (Alt+o)
  agent [<CLI>|restart] [SESSION]
                           Switch or restart an IDE session's AI Agent CLI (agy, claude, codex)
  next [SESSION]           Jump to oldest IDE session waiting for AI attention (Alt+Shift+W)
  cd [DIR | --reset]       Set working directory across Editor and Shell panes
  refresh [SESSION]        Refresh Tmux chrome, Editor themes, and CWDs across IDE sessions
  quit [-f | --force] [SESSION...]
                           Safely close IDE sessions after checking unsaved Neovim buffers

Agent and Editor RPC Commands:
  open [-p | --preview] <FILE>[:LINE] [SESSION]
                           Open or focusless-preview a file in the Main Editor pane via RPC
  send [--stdin | --ref <PATH>[:L1[-L2]] | --text <TEXT>] [--no-focus | --switch] [SESSION]
                           Stage prompt context into an IDE session's AI Agent pane
  state <STATE> [-m | --message <TEXT>] [SESSION]
                           Record AI lifecycle state: running, approval, quota, done, or idle
  ack [SESSION...]         Acknowledge AI attention across one or more IDE sessions
  pr [SESSION]             Open cached pull or merge request URL for an IDE session

Utilities:
  keys                     Display interactive IDE keybinding cheatsheet (Alt+? or F1)
  monitor                  Launch system monitor with btop, htop, or top fallback (Alt+Shift+M)
  vcs <summary|pr-url|pr-badge|stale> [DIR]
                           Inspect Git and forge PR/MR status for prompts and status bars

Without SESSION, session commands act only on the ide session of the calling pane
(outside tmux: the current directory's session), never on any other tmux session.

Environment Variables:
  IDE_AI_CLI               AI CLI tool for the AI Agent pane: agy (default), claude, or codex
  IDE_BROWSER              Optional browser executable for opening HTTP or HTTPS links
  IDE_NOTIFY               Local desktop banner policy: 0 (default), 1 or unfocused, or always
  IDE_NERD_FONTS           Set to 0 or off to omit Nerd Font PUA icons across ide TUI surfaces` +
	` (off automatically on TERM=dumb)
  IDE_WORKSPACE_PARENT     Parent directory for newly created bare workspace names (default: $HOME)
  IDE_WORKSPACE_DIRS       Optional colon-separated workspace directories surfaced in launcher and completions
  IDE_LINK_RULES           Untracked Ctrl+click link, workspace, session-naming, notification, and VCS hooks` +
	` (default: ${XDG_CONFIG_HOME:-~/.config}/ide/links.sh)
                           defining ` +
	"`ide_create_workspace`, `ide_resolve_link`, `ide_session_name`, " +
	"`ide_workspace_dirs`, `ide_resolve_workspace`, `ide_notify`, or `ide_vcs_summary`"

// SubcommandUsage maps public subcommand names to their detailed help text.
var SubcommandUsage = map[string]string{
	"list": `Usage: ide list [--plain | --json]

List active IDE workspace sessions in urgency order (ATTN, DONE, WORKING, QUOTA, IDLE, SHELL).

Options:
  --plain    Print session names only (one per line)
  --json     Print machine-readable JSON array with keys:
             session, agent, state, state_label, state_ts, needs_attention, attention_ts,
             message, workdir, git_branch, git_dirty, git_detail, git_pr_url,
             worktree_root, worktree_peers, active_role, attached, is_current, quit_error`,
	"switch": `Usage: ide switch [OPTIONS] [SESSION]
Alias: ide -s [SESSION]

Open the interactive two-pane fzf IDE workspace switcher (opens 'ide dir' if zero sessions exist).

Options:
  --2pane          Use 2-pane layout when launching a new workspace
  --agent <CLI>    Select AI CLI (agy, claude, codex) when launching a new workspace
  -d, --detach     Create new workspace in background without attaching`,
	"new": `Usage: ide new [OPTIONS] [NAME]
Alias: ide -n [NAME]

Create a new workspace directory via ` + "`ide_create_workspace`" + ` in links.sh (or mkdir under
${IDE_WORKSPACE_PARENT:-$HOME}) and launch its IDE session. Omit NAME to open the interactive
New Workspace prompt card (Tab cycles agy/claude/codex; Alt+o flips to existing directories).

Options:
  --2pane          Launch new workspace in 2-pane layout
  --agent <CLI>    Select AI CLI (agy, claude, codex)
  -d, --detach     Create workspace session in background without attaching`,
	"dir": `Usage: ide dir [OPTIONS] [QUERY]
Alias: ide -o [QUERY]

Open the interactive fzf existing-directory picker across zoxide, workspace roots,
$IDE_WORKSPACE_PARENT, and $HOME subdirectories with VCS/file preview (Alt+n flips to New Workspace).

Options:
  --2pane          Launch selected workspace in 2-pane layout
  --agent <CLI>    Select AI CLI (agy, claude, codex)
  -d, --detach     Create workspace in background without attaching`,
	"agent": `Usage: ide agent [<CLI> | restart] [SESSION]

Switch an IDE session's AI Agent CLI (agy, claude, codex, or custom executable) or restart the
current agent CLI in place (recovering exited SHELL or QUOTA-blocked panes). Omit <CLI> in an
interactive terminal to open the AI Agent picker dialog.`,
	"next": `Usage: ide next [SESSION]

Jump to the oldest IDE session waiting for AI attention (ATTN blockers ahead of DONE in FIFO order).`,
	"cd": `Usage: ide cd [DIR | --reset] [SESSION]

Set the working directory across the session's Main Editor and Shell panes without restarting AI.
Pass --reset or ~ to return to the session's initial launch root.`,
	"refresh": `Usage: ide refresh [SESSION]

Reload Tmux top bar and theme config, heal Editor RPC sockets and CWDs, and reload Neovim themes.`,
	"quit": `Usage: ide quit [-f | --force] [SESSION...]

Safely close one or more IDE sessions after checking Neovim for unsaved buffer modifications.

Options:
  -f, --force    Skip the unsaved-buffer check and terminate immediately`,
	"open": `Usage: ide open [-p | --preview] <FILE>[:LINE] [+LINE] [SESSION]

Open a file (at optional line number) in the session's Main Neovim Editor pane over MsgPack-RPC.

Options:
  -p, --preview  Preview the file in the Main Editor without changing active pane focus`,
	"send": `Usage: ide send [SOURCE] [--no-focus | --switch] [SESSION]

Stage prompt text or file references into the target IDE session's AI Agent prompt without submitting.

Source Options:
  --stdin                    Read payload from standard input
  --ref <PATH>[:L1[-L2]]     Format a workspace-relative @file#L1-L2 reference
  --text <TEXT>              Send literal text (or pass <TEXT> positionally)

Focus Options:
  --no-focus                 Keep current pane focus instead of focusing the AI pane
  --switch                   Focus the target AI pane and switch client to SESSION`,
	"state": `Usage: ide state <STATE> [-m | --message <TEXT>] [SESSION]

Record deterministic AI lifecycle state: running, approval, quota, done, or idle.
Reads optional hook JSON from non-TTY stdin or trailing '{...}' arguments.`,
	"ack": `Usage: ide ack [SESSION...]

Acknowledge AI attention across one or more IDE sessions (DONE transitions to IDLE; ATTN mutes alert).`,
	"pr": `Usage: ide pr [SESSION]

Open the cached pull or merge request deliverable URL for an IDE session.`,
	"keys": `Usage: ide keys

Display the 80x24-fitted Solarized Dark IDE keybinding cheatsheet.`,
	"monitor": `Usage: ide monitor

Launch an interactive system monitor with btop, htop, and top fallback.`,
	"vcs": `Usage: ide vcs <summary [--json] | pr-url | pr-badge | stale> [DIR]

Inspect Git branch, dirty status, and 5-forge PR/MR metadata for shell prompts and status bars.`,
}

// WhichExecutable locates an executable on PATH (or explicit path) and returns empty if absent.
func WhichExecutable(name string) string {
	if name == "" {
		return ""
	}
	if strings.ContainsRune(name, '/') {
		if st, err := os.Stat(name); err == nil && !st.IsDir() && st.Mode()&0o111 != 0 {
			return name
		}
		return ""
	}
	p, err := exec.LookPath(name)
	if err != nil {
		return ""
	}
	return p
}

// ShellQuote wraps s safely for POSIX shells (matching Python shlex.quote).
func ShellQuote(s string) string {
	if s == "" {
		return "''"
	}
	safe := true
	for i := 0; i < len(s); i++ {
		c := s[i]
		if !((c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') ||
			c == '_' || c == '@' || c == '%' || c == '+' || c == '=' ||
			c == ':' || c == ',' || c == '.' || c == '/' || c == '-') {
			safe = false
			break
		}
	}
	if safe {
		return s
	}
	return "'" + strings.ReplaceAll(s, "'", `'"'"'`) + "'"
}

// ExpandUser expands a leading "~" or "~/" path prefix against $HOME.
func ExpandUser(p string) string {
	if p == "" || p[0] != '~' {
		return p
	}
	if len(p) > 1 && p[1] != '/' {
		return p
	}
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		return p
	}
	if p == "~" {
		return home
	}
	return filepath.Join(home, p[2:])
}

// SplitShellWords splits a simple command line respecting single/double quotes and backslashes.
func SplitShellWords(s string) []string {
	var out []string
	var cur strings.Builder
	inSingle, inDouble, escaped, hasToken := false, false, false, false
	for i := 0; i < len(s); i++ {
		c := s[i]
		if escaped {
			cur.WriteByte(c)
			escaped = false
			hasToken = true
			continue
		}
		if inSingle {
			if c == '\'' {
				inSingle = false
			} else {
				cur.WriteByte(c)
			}
			continue
		}
		if inDouble {
			if c == '"' {
				inDouble = false
			} else if c == '\\' && i+1 < len(s) && strings.ContainsRune(`"$`+"\\`", rune(s[i+1])) {
				escaped = true
			} else {
				cur.WriteByte(c)
			}
			continue
		}
		switch c {
		case '\\':
			escaped = true
			hasToken = true
		case '\'':
			inSingle = true
			hasToken = true
		case '"':
			inDouble = true
			hasToken = true
		case ' ', '\t', '\n', '\r':
			if hasToken {
				out = append(out, cur.String())
				cur.Reset()
				hasToken = false
			}
		default:
			cur.WriteByte(c)
			hasToken = true
		}
	}
	if hasToken {
		out = append(out, cur.String())
	}
	return out
}
