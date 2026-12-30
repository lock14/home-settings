# Themes, terminals, and customization guide

This guide covers switching or creating color themes, using the pre-configured terminal emulators and shell prompt, and
adding personal settings without modifying tracked repository files. For exact command tables and flags, see
[docs/reference.md](reference.md).

## Color themes (`theme`)

Run `theme` with no arguments to open an interactive fuzzy picker with a live TrueColor preview of syntax highlighting,
diffs, and your shell prompt. Press `Enter` to apply your choice across terminals, editors, Tmux, prompts, and CLI
viewers at once, or run `theme <name>` (or `:Theme <name>` inside Neovim and Vim) to switch directly.

<!-- BEGIN GENERATED THEME CATALOG -->
- **Built-in palettes (22 managed themes)**:
  - **Classic developer palettes (14)**: `solarized-dark` (default), `solarized-light`, `catppuccin-mocha`,
    `catppuccin-latte`, `gruvbox-dark`, `gruvbox-light`, `rose-pine`, `rose-pine-dawn`, `everforest-dark`,
    `tokyonight-night`, `kanagawa-wave`, `dracula`, `nord`, and `onedark`.
  - **Major U.S. holiday palettes (8)**: `new-years`, `valentines`, `st-patricks`, `easter`, `independence-day`,
    `halloween`, `thanksgiving`, and `christmas`.
<!-- END GENERATED THEME CATALOG -->

- **Holiday mode**: Run `theme --holiday` (or `:Theme --holiday` in Neovim and Vim) to apply the nearest upcoming or
  active U.S. holiday palette automatically.
- **Preview or dry-run**: Run `theme --preview [name]` to print a swatch and syntax sample in your terminal, or run
  `theme --dry-run <name>` to preview planned config updates before applying them.
- **Create a personal theme**: Scaffold a custom palette with `theme --create <name> [--from <base>]` or drop any
  `.theme` or `.conf` file into `${XDG_CONFIG_HOME:-$HOME/.config}/themes/`. Custom themes appear automatically in
  `theme --list`, interactive previews, and `:Theme` tab completion.
- **Consistent across local and remote machines**: Applying a theme updates Ghostty, GNOME Terminal, macOS
  `Terminal.app`, Neovim, Vim, and Tmux. It also styles Jujutsu (`jj`), `bat`, `delta`, `btop`, `tealdeer`,
  Powerlevel10k, Bash, `fzf`, `eza`, `jq`, and `less`. Standalone Vim and Bash configs embed built-in palettes so remote
  SSH servers stay readable without extra dependencies.

See [Theme commands](reference.md#theme-commands) for the full flag table, or
[docs/color-architecture.md](color-architecture.md) for the 14-slot semantic color contract.

## Terminal emulators and system monitor

Workstation terminal profiles configure `MesloLGS Nerd Font Mono` (12pt), a steady block cursor, and calibrated
dim-text contrast so comments and command autosuggestions stay clearly readable:

- **Ghostty**: Enabled with `./setup.sh --gui` (or `--gui=ghostty`), installing via Homebrew Cask on macOS, COPR on
  Fedora, or APT and Snap on Ubuntu (with official Ghostty binary documentation fallback). Setup links config into
  `~/.config/ghostty/` and macOS `Application Support` with `Option` mapped to `Alt` on macOS:
  - Manage splits and tabs directly with `Ctrl+Shift+D` (new split), `Ctrl+Shift+W` (close surface), `Ctrl+Shift+Enter`
    (toggle split zoom), `Ctrl+Shift+H/J/K/L` (move focus across splits), and `Ctrl+Shift+T` (new tab).
  - Use `Alt+Left/Right/Up/Down` for shell word navigation and `Alt+Shift+Left/Right/Up/Down` to resize Tmux panes.
- **GNOME Terminal**: Run `gnome-terminal-solarized` (automatic during Linux setup) to install the TrueColor profile
  with calibrated ANSI dim-text colors and silent bell.
- **macOS Terminal.app**: Run `macos-terminal-solarized` (automatic on macOS) to install the default profile with
  `Option` as `Meta`.
- **Btop++ system monitor**: Uses matching TrueColor graphs and Vim navigation (`h/j/k/l` to move through processes,
  `g/G` to jump to the top or bottom).

See [Terminal and monitor keybindings](reference.md#terminal-and-monitor-keybindings) for the quick lookup table.

## Shell prompt, history search, and navigation

Interactive Zsh and Bash sessions share the same single-line prompt, syntax colors, and quick navigation tools:

- **Single-line prompt**: Displays your OS icon, working directory, Git host icon, branch status, clickable
  `<branch>@<N>` pull or merge request badges, and command duration without blocking prompt redraws.
- **Command colors and suggestions**: Zsh highlights valid commands in Green, strings in Cyan, numbers in Magenta,
  paths in Blue, and errors in Red while showing inline history suggestions as you type.
- **Fuzzy history search**: Press `Ctrl+R` to search command history with `fzf`. When `fzf` is unavailable in Bash, a
  built-in inline `Ctrl+R` drawer provides multi-token filtering and multi-line recall (set
  `HOME_SETTINGS_BASH_CTRL_R=native` to use stock Readline search instead).
- **Fast directory jumping**: Jump directly to frequent folders with `z <dir>` or open an interactive picker with `zi`.

See [Git and shell shortcuts](reference.md#git-and-shell-shortcuts) and
[Developer toolchains and modern CLI suite](reference.md#developer-toolchains-and-modern-cli-suite) for all aliases and
installed tools.

## Personal customization without editing tracked files

Keep personal or machine-specific settings in untracked local drop-in files so repository updates stay conflict-free:

- **Shell exports and path entries**: Place `*.sh` files in `~/.environment-variables.d/` to customize environment
  variables and `PATH`.
- **Personal aliases**: Place `*.sh` files in `~/.aliases.d/`.
- **Personal Zsh functions**: Place `*.zsh` files in `~/.zsh-functions.d/`.
- **Prompt overrides**: Place local Powerlevel10k settings in `~/.config/zsh/p10k.local.zsh` (such as custom folder
  markers, `POWERLEVEL9K_VCS_DISABLED_WORKDIR_PATTERN` for slow network mounts, `POWERLEVEL9K_VCS_JJ_ICON` to override
  the default crow `` glyph, or `SOLARIZED_JJ_IGNORE_WORKING_COPY=1` to skip prompt snapshotting).
- **Jujutsu overrides**: Place personal `[user]` identity and local overrides in `~/.config/jj/conf.d/*.toml`.
  `setup.sh` seeds `~/.config/jj/conf.d/user.toml` from your global Git identity when unset and leaves it untouched on
  re-runs and uninstall.
- **Custom color themes**: Place `.theme` files in `~/.config/themes/` (or scaffold with `theme --create <name>`).

### Custom workspace and link hooks (`~/.config/ide/links.sh`)

Define optional shell functions in `~/.config/ide/links.sh` (or point `$IDE_LINK_RULES` to another script) to teach
`ide` about custom project layouts, links, or version control tools:

- `ide_create_workspace NAME`: Creates a directory for `ide new` and `Alt+n` and prints its path on `stdout` (`120s`
  timeout via `$IDE_CREATE_TIMEOUT`, defaulting to `${IDE_WORKSPACE_PARENT:-$HOME}/<name>`).
- `ide_workspace_dirs`: Prints newline-delimited root directories for `ide dir`, `Alt+o`, and tab completion (`1.0s`
  timeout, merged with colon-separated `$IDE_WORKSPACE_DIRS`).
- `ide_resolve_workspace TARGET`: Resolves shorthand names (`ide <name>`, `ide <name>/<subpath>`) to directory paths
  (`1.0s` timeout).
- `ide_resolve_link WORD CWD`: Prints a URL for a clicked token and returns `0`.
- `ide_session_name DIR`: Prints a custom session name for a workspace directory.
- `ide_notify STATE SESSION AI_CLI WORKDIR TITLE BODY`: Dispatches custom notifications on `approval` and unacknowledged
  `done` transitions.
- `ide_vcs_summary WORKDIR`: Prints `branch|dirty|detail|url` for non-Git checkouts (`0.4s` timeout).

### AI CLI lifecycle hooks and notifications

Setup merges `ide state` hooks into `~/.gemini/config/hooks.json` (`agy`), `~/.claude/settings.json` (`claude`), and
`~/.codex/config.toml` (`codex`) alongside `alt+g` keybinding overrides using `flock`-locked atomic writes, a single
pre-mutation `.bak` backup, and TOML lexical plus `tomllib` validation without overwriting your custom hooks or
keybindings (skip this stage with `--skip hooks`). Outside `tmux`, hooks drain `stdin` cleanly to avoid broken pipes.
Enable local desktop banners by adding `export IDE_NOTIFY=1` to `~/.environment-variables.d/notify.sh`:

```json
{
  "hooks": {
    "SessionStart": [{
      "hooks": [{
        "type": "command",
        "command": "if [ -n \"${TMUX:-}\" ] && command -v ide >/dev/null 2>&1; then ide state idle </dev/null >/dev/null 2>&1 || true; else cat >/dev/null 2>&1 || true; fi"
      }]
    }],
    "UserPromptSubmit": [{
      "hooks": [{
        "type": "command",
        "command": "if [ -n \"${TMUX:-}\" ] && command -v ide >/dev/null 2>&1; then ide state running </dev/null >/dev/null 2>&1 || true; else cat >/dev/null 2>&1 || true; fi"
      }]
    }],
    "PreToolUse": [{
      "hooks": [{
        "type": "command",
        "command": "if [ -n \"${TMUX:-}\" ] && command -v ide >/dev/null 2>&1; then ide state running </dev/null >/dev/null 2>&1 || true; else cat >/dev/null 2>&1 || true; fi"
      }]
    }],
    "Notification": [{
      "hooks": [{
        "type": "command",
        "command": "if [ -n \"${TMUX:-}\" ] && command -v ide >/dev/null 2>&1; then ide state approval >/dev/null 2>&1 || true; else cat >/dev/null 2>&1 || true; fi"
      }]
    }],
    "Stop": [{
      "hooks": [{
        "type": "command",
        "command": "if [ -n \"${TMUX:-}\" ] && command -v ide >/dev/null 2>&1; then ide state done >/dev/null 2>&1 || true; else cat >/dev/null 2>&1 || true; fi"
      }]
    }]
  }
}
```

```toml
# ~/.codex/config.toml
notify = ["ide", "state", "done"]
```
