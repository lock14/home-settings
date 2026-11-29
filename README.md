# home-settings

`home-settings` automates workstation setup, Solarized Dark prompt and tool themes, polyglot developer toolchains, and
dotfiles across modern Unix platforms:

- **Debian-based Linux**: Ubuntu 22.04+ and 24.04+ LTS (Jammy, Noble), Debian 12+, Pop!_OS, and Linux Mint.
- **RHEL-based Linux**: Fedora 38+ and 40+, RHEL 9+, CentOS Stream, Rocky Linux, and AlmaLinux.
- **macOS**: Sonoma and Sequoia on Apple Silicon and Intel.

Host machines require `bash` (4+), `git`, `curl`, and `sudo` for system packages. [Mise](https://mise.jdx.dev/)
(`.mise.toml`) manages polyglot language runtimes and CLI utilities declaratively in user-space.

## Table of contents

- [Quick start and installation](#quick-start-and-installation)
  - [Turnkey bootstrap (new machines)](#turnkey-bootstrap-new-machines)
  - [Standard workflows (Makefile)](#standard-workflows-makefile)
  - [CLI orchestrator (`./setup.sh`)](#cli-orchestrator-setupsh)
- [Command-line options (`./setup.sh`)](#command-line-options-setupsh)
- [Architecture overview](#architecture-overview)
- [Integrated development environment and AI workspace](#integrated-development-environment-and-ai-workspace)
  - [IDE workspace keybindings and navigation](#ide-workspace-keybindings-and-navigation)
- [Interactive shell and Powerlevel10k prompt](#interactive-shell-and-powerlevel10k-prompt)
- [Developer toolchains and modern CLI suite](#developer-toolchains-and-modern-cli-suite)
- [Terminal emulators and system monitoring](#terminal-emulators-and-system-monitoring)
  - [Color theme management (`theme`)](#color-theme-management-theme)
- [Extensibility and customization](#extensibility-and-customization)
- [Git and shell shortcuts](#git-and-shell-shortcuts)
- [Standalone utilities (`bin/`)](#standalone-utilities-bin)
- [Development and testing](#development-and-testing)

## Quick start and installation

Provision a new machine via the single-command remote bootstrapper, run lifecycle targets through `make`, or invoke
`./setup.sh` directly with component flags.

### Turnkey bootstrap (new machines)

Stream and run directly in Bash without pre-cloning:

```bash
curl -fsSL https://raw.githubusercontent.com/lock14/home-settings/main/setup.sh | bash
```

### Standard workflows (Makefile)

After cloning the repository, run `Makefile` targets to install user-space configs, provision system packages, or run
verification suites:

```bash
git clone https://github.com/lock14/home-settings.git
cd home-settings

# User-space installation (dotfiles, bin, fonts, tools, shell) without sudo
make install

# Full machine provisioning with native OS packages (requires sudo)
make system

# Clean uninstallation of managed dotfiles, binaries, and fonts
make uninstall

# Run complete test suite (500+ tests across 10 modules)
make test

# Run ShellCheck, shell syntax, Python AST, and documentation checks
make lint

# Run both lint and test suites
make check

# Display available Makefile targets (default when running bare make)
make help
```

### CLI orchestrator (`./setup.sh`)

Run `./setup.sh` directly to pass granular component flags or preview changes in dry-run mode:

```bash
# Full machine provisioning
./setup.sh

# User-space only (equivalent to make install)
./setup.sh --user

# Preview changes without modifying the system
./setup.sh --dry-run
```

## Command-line options (`./setup.sh`)

`./setup.sh` accepts modular flags to override OS detection, opt into database daemons or desktop GUI apps, skip
provisioning stages, or uninstall managed artifacts:

| Option | Default | Description |
| :--- | :--- | :--- |
| `(default)` | on | Full machine setup: native OS packages via `apt`, `dnf`, or `brew` plus user environment (requires `sudo`) |
| `--user` | off | Configure user dotfiles, utilities, MesloLGS Nerd Font Mono, and tools only (no `sudo` required) |
| `--system-only` | off | Provision native OS packages and system runtimes only |
| `--uninstall[=<target>]` | off | Remove managed artifacts: `all` (default when bare) or comma-separated `dotfiles,fonts,bin` |
| `--os <distro>` | auto | Target OS family override: `ubuntu` (Debian and `apt`), `fedora` (RHEL and `dnf`), or `macos` (Homebrew) |
| `--db <engine,...>` | `none` | Database server daemons to install: `postgres`, `mariadb`, `all`, or `none` (client CLIs install unless `db` is in `--skip`) |
| `--gui[=<app,...>]` | `none` | Optional desktop applications: bare `--gui` (or `all`) installs `ghostty,chrome,code`, or pass comma-separated `ghostty,chrome,code,intellij,intellij-ultimate,none` |
| `--theme <name>` | `solarized-dark` | Initial color theme to apply across terminal, editor, multiplexer, and CLI tools |
| `--skip <stage,...>` | none | Skip comma-separated provisioning stages: `packages,db,dotfiles,bin,fonts,tools,nvim,vim,zsh,bash,completions,terminal,hooks` |
| `-n, --dry-run` | off | Preview actions without modifying the system |
| `-h, --help` | off | Display CLI help and usage information |

## Architecture overview

The repository separates entrypoints, standalone tools, private Python packages, provisioning stages, dotfiles, themes,
docs, and tests into clear top-level directories:

```text
home-settings/
├── setup.sh                         # Zero-prerequisite provisioning CLI and remote bootstrapper
├── Makefile                         # Declarative task runner (install, system, uninstall, lint, test, check)
├── .mise.toml                       # Mise toolchains (Java, Node, Go, Python, Rust, Lean 4, Terraform, CLIs)
├── AGENTS.md                        # Core architecture invariants and agent workflow guide
│
├── bin/                             # Pure standalone Unix utilities (symlinked 1:1 to ~/.local/bin/)
│   ├── gen-passwd                   # Password generator with custom character sets
│   ├── gnome-terminal-solarized     # GNOME Terminal TrueColor profile provisioner
│   ├── ide                          # Tmux, Neovim, and AI Agent (agy, claude, codex) IDE workspace launcher
│   ├── macos-terminal-solarized     # macOS Terminal.app TrueColor profile provisioner
│   ├── repeat-until-success         # Command retry loop with configurable delay
│   ├── sum                          # High-performance AWK number summation and stats
│   ├── theme                        # Multi-theme color scheme manager with interactive fzf preview
│   └── update-system                # Cross-platform system package, Snap, Flatpak, and toolchain updater
│
├── libexec/                         # Private Python 3.9+ packages backing bin/ utilities
│   ├── ide_lib/                     # Domain package backing bin/ide (layout, fleet, tmux, git, RPC, links)
│   └── theme_lib/                   # Domain package backing bin/theme and terminal profile provisioners
│
├── setup/                           # Provisioning engine internals
│   ├── lib/                         # Shared installer Bash libraries (log, os, pkg, shell-env, symlink)
│   └── modules/                     # Stage-based provisioning runners (00-packages.sh through 99-uninstall.sh)
│
├── dotfiles/                        # Declarative mirror of $HOME (auto-discovered and linked)
│   ├── .aliases                     # Custom Git, CLI, and Terraform aliases (auto-loads ~/.aliases.d/*.sh)
│   ├── .bashrc-addendum             # Modular Bash prompt, Readline history drawer, theme switcher, zoxide
│   ├── .environment-variables       # Env, COLORTERM, and PATH (auto-loads ~/.environment-variables.d/*.sh)
│   ├── .p10k.zsh                    # Powerlevel10k single-line prompt configuration
│   ├── .tmux.conf                   # Solarized Dark TrueColor Tmux multiplexer and IDE pane bindings
│   ├── .vimrc                       # Standalone TrueColor Vim configuration and :Theme switcher
│   ├── .zsh-completions             # Fpath completion registration and CLI completion loader
│   ├── .zsh-functions               # Git sync (gsync), search (fs), IDE opener (v, icd), and theme switcher
│   ├── .zshenv-addendum             # Non-interactive Zsh PATH and XDG toolchain bootstrap
│   ├── .zshrc-addendum              # Zsh integration hook, zoxide, and plugin loader
│   ├── .dir-colors/dircolors        # Solarized Dark dircolors database
│   └── .config/
│       ├── btop/                    # Btop++ system monitor configuration and TrueColor themes
│       │   ├── btop.conf
│       │   └── themes/*.theme
│       ├── clangd/config.yaml       # Modern C23 and C++20 fallback compiler flags for clangd
│       ├── fontconfig/conf.d/       # Fontconfig alias mapping MesloLGS NF to MesloLGS Nerd Font Mono
│       ├── ghostty/                 # Ghostty terminal configuration and TrueColor themes
│       ├── git/config               # XDG Git configuration with Delta TrueColor diff pager
│       ├── nvim/                    # Modern Lua Neovim (Lazy.nvim, Native LSP, Tree-sitter, Telescope)
│       │   ├── init.lua
│       │   ├── lazy-lock.json
│       │   ├── lua/solarized/
│       │   ├── ftplugin/java.lua
│       │   ├── queries/
│       │   └── after/queries/
│       ├── shell/                   # Modular Bash, Zsh, completion, and Powerlevel10k runtime scripts
│       └── tealdeer/config.toml     # Tealdeer tldr cheatsheet viewer with TrueColor styling
│
├── colors/                          # 24-bit TrueColor themes and terminal profiles
│   ├── themes/*.theme                    # Canonical 16-slot palette definitions for built-in themes
│   ├── *-TrueColor.tmTheme               # TextMate and bat TrueColor themes synced via make sync-themes
│   ├── Solarized-Dark.terminal           # macOS Terminal.app Solarized Dark profile
│   └── gnome-terminal-solarized.dconf    # GNOME Terminal Solarized Dark dconf profile
│
├── syntaxes/                        # Enhanced Sublime syntax packages for bat (37 languages)
│   └── *.sublime-syntax             # Self-contained grammars for C, C++, Go, Java, Python, Rust, SQL, and more
│
├── docs/                            # Deep architectural and style reference specifications
│   ├── color-architecture.md        # Semantic color contract, design pillars, and syntax engine rules
│   ├── ide-architecture.md          # Tmux, Neovim RPC, AI lifecycle state machine, and shell parity specs
│   └── writing-style.md             # Diátaxis documentation structure and typography guidelines
│
├── .agents/                         # AI agent rules and Monospace TUI design skills
│   ├── rules/monospace-tui.md       # Glob-scoped mono-tui v0.2.5 standard and project overrides
│   └── skills/                      # Design and audit workflows (mono-tui-design, mono-tui-audit)
│
└── tests/                           # Automated test suites, standalone runners, linters, and fixtures
    ├── run.sh                       # Parallel and targeted test suite runner
    ├── lint.sh                      # Shell syntax, ShellCheck, Python AST, and documentation linter
    ├── test-helper.sh               # Shared assertion, sandbox, tmux, and headless Neovim library
    ├── sync-treesitter.lua          # Headless Tree-sitter parser installer reading treesitter.lua
    ├── lint/                        # Standalone Python 3.9+ documentation and AST linters
    ├── fixtures/sample-code/        # Polyglot sample files for bat, Vim, and Neovim syntax tests
    └── test-*.{sh,zsh}              # 10 domain test suites (500+ assertions)
```

## Integrated development environment and AI workspace

`bin/ide` combines Tmux, Neovim, and AI CLIs (`agy`, `claude`, and `codex`) into an isolated terminal workspace. Select
an agent with `ide --agent <cli>`, `ide agent <cli>`, or `$IDE_AI_CLI`. Launch or reattach by directory, session name,
or workspace shorthand with `ide [dir|name]` (pass `-d` or `--detach` for background creation), create new workspaces
with `ide -n [name]` (`ide new`), or browse existing directories interactively with `ide -o [query]` (`ide dir`).

### Spatial window architecture

`bin/ide`, `libexec/ide_lib/`, and `dotfiles/.tmux.conf` arrange every workspace inside one Tmux window (`ide`):

- **Single-window geometry**:
  - **3-pane layout**: Launches by default via `ide` or `ide3` with a top-left AI Agent (50%×75%, focused on launch),
    top-right Main Editor (50%×75%, single Neovim server), and full-width bottom Interactive Shell (100%×25%).
  - **2-pane layout**: Launches via `ide2` or `ide --2pane` with a side-by-side 50% AI Agent and 50% Main Editor.
- **Interactive top status bar**:
  - **Left session badge**: Displays the session name at a fixed width. Click to open the workspace switcher
    (`ide switch`), falling back to the standard Tmux session tree (`choose-tree -Zs`) outside IDE sessions.
  - **Center role switcher**: Displays `AI`, `Editor`, and `Shell` pills with states for focused, unfocused, parked,
    and zoomed (`Alt+z`), condensing `(Alt+*)` hints below `95` columns (`80×24` viewports). Unfocused `AI` pills tint
    Orange for approval, Green for unacknowledged completion, Yellow for quota waits, and Cyan while running without
    shifting width. Left-click focuses, restores, or unzooms; right-click opens the workspace menu.
  - **Right contextual hints and status**: Surfaces inline key hints during Tmux prefix (`Ctrl+b`) and copy modes. In
    normal mode, it displays clickable attention (`ide next`) and fleet (`ide switch`) counters alongside `SYNC`, SSH
    host, subdirectory, and `Help` (`Alt+?`) badges, condensing secondary badges below `120` and `105` columns. Outer
    terminal titles prepend `[!] <summary>` whenever workspaces need attention.
- **Multi-session workspace switcher**:
  - **Opening and urgency ordering**: Press `Alt+w`, `Space s`, `Prefix + w`, or `Prefix + s` (or run `ide -s` or
    `ide switch`) to open the switcher popup. Sessions sort into five urgency tiers: `ATTN` blockers first, then
    unacknowledged `DONE`, `WORKING` and `QUOTA`, `IDLE`, and bare `SHELL`. When zero sessions exist in a TTY, `ide -s`
    opens the existing-directory picker directly; non-interactive runs print `No active IDE sessions.`.
  - **Responsive two-pane preview**: At `90` columns or wider, the left pane shows the `fzf` list above a workspace
    metadata card while the right pane streams `<session> · <agent> · <STATE> [PREVIEW]` without resizing panes or
    resetting scrollback. Narrower `80×24` terminals stack both panes vertically. Rows show the session name, AI CLI,
    elapsed state duration (`ATTN 26m`, `WORKING 8m`), branch and `<branch>@<N>` review badge, and path (appending `!`
    and a `Shared worktree` warning when two `WORKING` agents share one worktree).
  - **Live AI docking**: Press `Alt+l`, `Alt+a`, or click the right pane to dock (`[LIVE]`) and interact with the
    highlighted AI pane directly (answering approvals, scrolling with `Alt+u`, or following `Ctrl+Click` file links).
    Press `Alt+h` or `Alt+a` to undock back to the list, or press `Alt+e` or `Alt+t` to close the popup and jump into
    that workspace's Editor or Shell.
  - **Switcher actions and batch triage**: From the `fzf` list, `Enter` switches sessions and `Ctrl+a`, `Ctrl+e`, and
    `Ctrl+t` jump straight into the target AI, Editor, or Shell pane (`Alt+a` jumps in single-pane mode below `90`
    columns and toggles docking in two-pane mode). `Tab` multi-selects sessions for batch `Ctrl+y` acknowledgment
    (`ide ack`) or `Ctrl+x` safe quit (surfacing unsaved-buffer errors inline). `Ctrl+o` opens the cached pull or merge
    request URL (`ide pr`), `Alt+r` switches or restarts the AI CLI (`ide agent`), `Ctrl+r` or `F5` reloads, `F1` or
    `Alt+?` opens `ide keys`, and `Alt+w` closes the popup.
  - **Workspace creation and directory pickers**: Press `Alt+n` (`ide new`) for the New Workspace card (`Tab` cycles
    agents, `Alt+2` toggles layout, running `ide_create_workspace` or `mkdir` under `${IDE_WORKSPACE_PARENT:-$HOME}`).
    Press `Alt+o` (`ide dir`) for the `Open IDE >` directory picker across `zoxide`, custom roots (`ide_workspace_dirs`
    and `$IDE_WORKSPACE_DIRS`), `$IDE_WORKSPACE_PARENT`, and `$HOME` subdirectories (`Escape` returns, and `Alt+n` or
    `Alt+o` flips modes). Press `Alt+Shift+W`, `Prefix + W`, or `Prefix + S` (`ide next`) from any session to jump to
    the oldest `ATTN` blocker ahead of unacknowledged `DONE` sessions.
- **Deterministic AI lifecycle hooks and notifications**:
  - **Hook provisioning**: `setup/modules/75-ai-hooks.sh` idempotently merges `ide state <state> [-m <text>]` hooks
    into `~/.gemini/config/hooks.json` (`agy`), `~/.claude/settings.json` (`claude`), and `~/.codex/config.toml`
    (`codex`) without symlinking mutable user files. It also adds conflict-free `Alt+g` (`alt+g`) keybinding overrides
    for `agy` (`subagent.jump_to_waiting`) and `claude` (`chat:thinkingToggle`).
  - **State handling and focus tracking**: `ide state` accepts piped JSON `stdin` (`agy`, `claude`) and trailing JSON
    arguments (`codex`), ignores `idle_prompt` reminders, downgrades `agy` `USER_CANCELED` stops to `idle`, and surfaces
    sanitized summaries in `Alt+w` previews. Focusing an `AI` pane clears urgent alerts while preserving unanswered
    `approval` blockers when switching to the Editor. Unfocused `done` turns trigger attention until the `AI` pane
    regains focus or exits back to `SHELL`.
  - **Notifications, icons, and inspection**: Set `IDE_NOTIFY=1` (`unfocused`) for desktop banners on hidden or
    unfocused `approval` and `done` turns (`IDE_NOTIFY=always` notifies on every transition). Set `IDE_NERD_FONTS=0` to
    omit Nerd Font icons (`NO_COLOR` and `TERM=dumb` degrade automatically). Run `ide list` (`--plain` for raw names,
    `--json` for structured workspace objects) to inspect active sessions, and pass `--help` after any `ide <command>`
    for subcommand usage.
- **Pane parking, swapping, splitting, and resizing**:
  - **Parking and monitoring**: Hide and restore the AI Agent (`Alt+Shift+A`), Editor (`Alt+Shift+E`), or Shell
    (`Alt+Shift+T`) without stopping running processes. Switch or restart an exited `SHELL` or `QUOTA`-blocked agent in
    place via `ide agent [<cli>|restart]`, open the floating system monitor (`btop`, `htop`, and `top` fallback) with
    `Alt+Shift+M` or `Prefix + m` (`ide monitor`), or toggle the top bar with `Prefix + b` (`set-option status`).
  - **Layout adjustments and refresh**: Swap panes directionally with `Alt+Shift+H/J/K/L` and split panes in the current
    directory with `Prefix + |` or `Prefix + -`. Resize by dragging borders or pressing `Alt+Shift+Left/Down/Up/Right`
    (`Prefix + H/J/K/L`, keeping `Alt+Arrow` free for word jumps). Refresh active IDE sessions with `Prefix + r`
    (`ide refresh`), reloading Tmux themes and healing stale Editor CWDs over RPC while preserving custom pane sizes
    across focus changes, parking, and zoom (`Alt+z`).
- **Session isolation and quitting**:
  - IDE commands target only the active workspace session or explicit session names so unrelated Tmux sessions stay
    untouched. Zsh completions resolve subcommands, active sessions (`ide`, `ide2`, `ide3`, `quit`, `qide`, `idek`), and
    custom workspace basenames.
  - Standard Neovim quit commands (`:q`, `:wq`, `:qa`, `:wqa`) close only editor buffers and splits.
  - Workspace quit commands (`:Q`, `:Quit`, `Space q`, `Alt+q`, `quit`, `qide`, or `ide quit`) check for unsaved
    buffers across the current or named sessions (`quit <name> [name...]`, `:Q [name...]`). Force-quit commands (`:Q!`,
    `Alt+Shift+Q`, `idek`, and `ide quit --force`) close immediately.

### Four-layer keybinding architecture

Shortcuts separate cleanly into four non-overlapping layers across shells, Tmux, and Neovim:

- **Layer 1 (app-local)**: Reserves `Ctrl` shortcuts for foreground apps. Tmux never binds root `Ctrl+h/j/k/l`, keeping
  clear screen, newline, cut line, and backspace intact in shells and AI CLIs. Inside Neovim, `Ctrl+h/j/k/l` move across
  editor splits and `Ctrl+j/k` move through Telescope results.
- **Layer 2 (workspace navigation)**: Reserves `Alt` shortcuts for workspace-wide control, leaving `Alt+s`, `Alt+m`, and
  `Alt+Arrow` free for foreground AI CLIs and shells:
  - `Alt+h/j/k/l` move focus across Neovim splits and Tmux panes from any mode.
  - `Alt+a` (or `Space a` in normal mode), `Alt+e`, and `Alt+t` (or `Space t` in normal mode) focus the AI Agent,
    Editor, or Shell pane and bounce back when pressed again.
  - `Alt+w` (or `Space s`, `Prefix + w`, `Prefix + s`) opens `ide switch`, `Alt+n` (or `Space n`) opens `ide new`,
    `Alt+o` (or `Space o`) opens `ide dir`, and `Alt+Shift+W` (or `Prefix + W`, `Prefix + S`) runs `ide next`.
  - `Alt+u` (or `Prefix + v`) enters Tmux scrollback `copy-mode`, `Alt+Shift+M` (or `Prefix + m`) opens `ide monitor`,
    and `Alt+?`, `Space ?`, or `Prefix + ?` opens `ide keys`.
- **Layer 3 (editor, explorer, context dispatch, and live reload)**: Uses the `Space` leader key inside Neovim:
  - **File explorer**: `Space e` opens `mini.files` at the buffer directory (`Space E` opens at the working directory)
    with a right-hand preview pane that scales inside narrow `< 80`-column splits and renders inline images on Ghostty
    or Kitty. Navigate with `h/j/k/l` or arrow keys, press `Enter` or double-click to open, `=` to apply edits, `g?` for
    help, and `q` to close.
  - **AI context dispatch**: Visual `Space a` sends a `@file#L1-L2` reference (`ide send --ref`, or selected text for
    unnamed buffers) and focuses the AI pane, while `Space A` stages with `--no-focus`. Normal `Space il` sends the
    current line, `Space if` sends the whole file, `Space ia` stages the whole file with `--no-focus`, and `Space id`
    sends buffer LSP diagnostics (`ide send --text`; `--switch` focuses the target session, and
    `ide open [--preview] <file>[:line]` opens or previews files via RPC). `:IdeSend [session]` stages context into
    another session (`:IdeSend!` also switches focus).
  - **Editing and navigation**: `Space w` saves (`:w`), `Space h` clears search highlight (`:nohlsearch`), `H` and `L`
    cycle buffers, `Home` toggles between the first non-blank character and column 1, and `Space cd` (`:IdeCd` or shell
    `icd`) syncs working directories across panes.
  - **Markdown, Git status, and live reload**: `Space m` toggles `render-markdown.nvim` with soft wrapping, count-aware
    `j` and `k` screen-line motion, and capability-gated inline images (`snacks.image` on Ghostty and Kitty). `Space gs`
    opens Telescope `git_status`, and `autoread` reloads AI-edited files while healing reconnected network mounts.
- **Layer 4 (clickable links, jumplist, and clipboard)**:
  - **Terminal links**: `Ctrl+Click` or `Alt+Click` on URLs or prompt review badges in Shell or AI panes opens them in
    the local browser (or `$IDE_BROWSER`), or copies them over SSH via OSC 52. Clicking paths, compiler errors
    (`file:line:col`), Markdown links, or custom `~/.config/ide/links.sh` matches (`$IDE_LINK_RULES`) opens the target
    file and line in the Editor.
  - **In-buffer navigation**: Inside Neovim, `Ctrl+Click`, `Alt+Click`, and `gx` follow concealed Markdown links,
    `![alt](...)` images, `#heading` anchors, relative paths, and URLs, falling back to LSP go-to-definition on code
    symbols. In Markdown buffers, `gd` and `Enter` also follow links and images under the cursor.
  - **Single-step jump back**: Link jumps record one context mark before moving, so `Mouse4`, `Mouse5`, `Ctrl+O`, and
    `Ctrl+I` step backward and forward cleanly.
  - **Unified clipboard and selection dispatch**: Mouse selection copies immediately locally and over SSH (OSC 52) while
    keeping highlight active. Enter scrollback via `Alt+u` or `Prefix + v`, then press `Alt+c` to copy and clear,
    `Escape` to clear, or `a` in `copy-mode-vi` to stage output into the AI prompt (`ide send --stdin`). `Alt+v` pastes
    from the clipboard, preserving local `agy` media paste and filtering Wayland `wl-paste` to text in shells.

### LSP, Tree-sitter, and Neovim toolchains

Neovim pairs Native 0.11+ LSP with pinned Tree-sitter grammars and responsive Telescope pickers:

- **Native LSP**: `.mise.toml` provisions servers for Python, TypeScript, JavaScript, Bash, YAML, JSON, and Lean 4
  (`leanls`), while `mason.nvim` with `nvim-lspconfig` provisions C, C++, Rust, Go, Lua, Terraform, and Java
  (`nvim-jdtls`). Attached buffers bind `gd` (definition), `gr` (references), `K` (hover), `Space rn` (rename),
  `Space ca` (code action), and `Space d` (line diagnostics). Java buffers (`ftplugin/java.lua`) isolate JDTLS caches
  per root hash, skip Bazel-only repos without Maven or Gradle builds, and bind `Space jo` (organize imports),
  `Space jv` (extract variable), `Space jc` (extract constant), and `Space jm` (extract method).
- **Tree-sitter, Markdown, and inline images**: Solarized Dark queries align 1:1 with `bat`, and `setup/modules/50-nvim.sh`
  syncs pinned `nvim-treesitter` `main` revisions from `lazy-lock.json`. `Space m` toggles live Markdown rendering, and
  `snacks.image` (with `ImageMagick`) renders inline Markdown images and `mini.files` previews on Ghostty and Kitty
  while staying silent on other terminals.
- **Telescope**: Fuzzy finders cover files (`Space ff`), live grep (`Space fg`), open buffers (`Space fb`), and Git
  status (`Space gs`), using `flex` layout (`flip_columns = 110`) to stack vertically in narrow splits.
- **Editor aliases**: `vi`, `vim`, and `v` launch `nvim` (falling back to `vim`). Inside an IDE session,
  `v [+line] [-c <cmd>] <file>` opens files in the main Editor pane and re-binds restarted Editor RPC sockets, while
  standalone flags such as `v -R` or `v -O` open locally.

### IDE workspace keybindings and navigation

The table below indexes all keyboard shortcuts, mouse actions, editor commands, and environment variables across the IDE
workspace:

| Keybinding or action | Context | Description |
| :--- | :--- | :--- |
| `Alt+h/j/k/l` | Universal | Move focus across Neovim splits and Tmux panes |
| `Ctrl+h/j/k/l` | Neovim normal | Move focus across internal Neovim splits (`Ctrl+j/k` move through Telescope results) |
| `Alt+a` or `Space a` | Universal and Neovim normal | Focus or unpark AI Agent pane; press again to bounce back |
| `Alt+e` | Universal | Focus or unpark Editor pane; press again to bounce back |
| `Alt+t` or `Space t` | Universal and Neovim normal | Focus or unpark Shell pane; press again to bounce back |
| `Alt+w`, `Space s`, `Prefix + w`, or `Prefix + s` | Universal | Open two-pane workspace switcher (`ide switch` or `ide -s`) with `fzf` list on left and live AI Agent preview on right (`Ctrl+a`, `Ctrl+e`, `Ctrl+t` select pane, `Ctrl+x` quits, `Ctrl+r` or `F5` reloads, `F1` help) |
| `Alt+n` or `Space n` | Universal and Neovim normal | Open New Workspace prompt card (`ide new`, with `Tab` agent cycle, `Alt+2` layout toggle, and `Alt+o` flip to existing directories) |
| `Alt+o` or `Space o` | Universal and Neovim normal | Open `fzf` existing-directory picker (`ide dir`, with active-session badges, VCS and file preview, and `Alt+n` flip to New Workspace) |
| `Alt+l`, `Alt+h`, or `Alt+a` | `ide switch` (`Alt+w`) | Dock and focus the live AI Agent terminal pane (`Alt+l` or click), undock back to the `fzf` session list (`Alt+h`), or toggle between them (`Alt+a`; `Alt+e` and `Alt+t` jump out to Editor or Shell) |
| `Ctrl+y`, `Ctrl+o`, or `Alt+r` | `ide switch` (`Alt+w`) | Acknowledge highlighted or `Tab`-selected sessions (`Ctrl+y`), open cached pull or merge request URL (`Ctrl+o`), or switch and restart the session AI Agent CLI (`Alt+r`) |
| `Alt+Shift+W`, `Prefix + W`, or `Prefix + S` | Universal | Jump to the oldest `ATTN` blocker first, then the oldest unacknowledged `DONE` session (`ide next`) |
| `Alt+g` (`alt+g`) | AI Agent (`agy` and `claude`) | Jump to the next waiting subagent in `agy` (`subagent.jump_to_waiting`) or toggle extended thinking in `claude` (`chat:thinkingToggle`), freeing `Alt+t` for the IDE Shell pane |
| `Space a` or `Space A` | Neovim visual | Send visual line-range reference (`@file#L1-L2`, or selected text in unnamed buffers) to the AI Agent (`Space A` stages with `--no-focus` while keeping Editor focus) |
| `Space il`, `Space if`, `Space ia`, or `Space id` | Neovim normal | Send current line (`Space il`), send whole file (`Space if`), stage whole file without leaving Editor (`Space ia`), or send buffer LSP diagnostics (`Space id`) to the AI Agent |
| `:IdeSend [name]` or `:IdeSend! [name]` | Neovim normal or visual | Stage current line or visual range into `<name>` AI prompt (`!` switches client focus to `<name>`) |
| `Alt+u` or `Prefix + v` | Universal | Enter Tmux scrollback `copy-mode` (`Alt+u` inside `copy-mode-vi` pages up half a screen) |
| `a` | Tmux `copy-mode-vi` | Send highlighted terminal selection directly to the session's AI Agent (`ide send --stdin`) |
| `Alt+Shift+A` | Universal | Hide or restore the AI Agent pane (`ide _internal park ai`) |
| `Alt+Shift+E` | Universal | Hide or restore the Editor pane (`ide _internal park editor`) |
| `Alt+Shift+T` | Universal | Hide or restore the Shell pane (`ide _internal park term`) |
| `Alt+Shift+M` or `Prefix + m` | Universal | Open floating system monitor popup (`ide monitor` with `btop`, `htop`, and `top` fallback) |
| `Alt+Shift+H/J/K/L` | Tmux | Swap active pane left, down, up, or right (`ide _internal swap`) |
| `Alt+z` | Tmux | Toggle full-window pane zoom |
| `Alt+Shift+Left/Down/Up/Right` or `Prefix + H/J/K/L` | Tmux | Resize active pane by 5 cells (or drag borders with the mouse) |
| `Prefix + \|` or `Prefix + -` | Tmux | Split active pane horizontally (`\|`) or vertically (`-`) in current directory |
| `Prefix + b` | Tmux | Toggle top Tmux status bar visibility (`set-option status`) |
| `Prefix + r` | Tmux | Refresh active IDE sessions (`ide refresh`) or reload `~/.tmux.conf` |
| `Alt+?`, `Space ?`, or `Prefix + ?` | Universal | Open interactive keybinding cheatsheet popup (`ide keys`, `108×34` spacious two-column modal with `80×24` compact fallback; `F1` inside `ide -s` or cheatsheet) |
| `Click status bar` | Tmux mouse | Left-click session or fleet badge for workspace switcher, attention badge for next waiting AI, pane badges to focus, or `Help`; right-click for workspace menu |
| `Alt+c` or `Alt+v` | Universal | Copy selection to clipboard and clear highlight (`Escape` clears) or paste from clipboard |
| `Ctrl+Click` or `Alt+Click` | Shell, AI, and Editor | Open terminal paths, compiler locations, or URLs; follow Markdown links, images, `#anchors`, or LSP definitions in Neovim |
| `gx` | Neovim normal | Open link or image target under cursor (`#anchor`, path, or URL), falling back to LSP definition |
| `gd`, `gr`, or `K` | Neovim LSP | Go to definition (`gd`), find references (`gr`), or show hover documentation (`K`) |
| `gd` or `Enter` | Neovim Markdown | Follow Markdown link or image under cursor, falling back to LSP definition (`gd`) or newline (`Enter`) |
| `Space rn`, `Space ca`, or `Space d` | Neovim LSP | Rename symbol (`Space rn`), run code action (`Space ca`), or show line diagnostics float (`Space d`) |
| `Space jo`, `Space jv`, `Space jc`, or `Space jm` | Neovim Java (JDTLS) | Organize imports (`Space jo`), extract variable (`Space jv`), extract constant (`Space jc`), or extract method (`Space jm`) |
| `Mouse4` or `Mouse5` | Universal and Editor | Jump backward (`Ctrl+O`) or forward (`Ctrl+I`) in the Editor jumplist |
| `Alt+q` or `Space q` | Universal | Quit the IDE workspace after checking for unsaved changes (`Alt+Shift+Q` forces quit) |
| `Space w` or `Space h` | Neovim and Vim normal | Save current buffer (`Space w`) or clear search highlight (`Space h`) |
| `Space e` or `Space E` | Neovim normal | Open `mini.files` explorer at buffer directory or working directory (`h/j/k/l` navigate, `Enter` or double-click open, `=` apply edits, `g?` help, `q` close) |
| `Space ff`, `Space fg`, or `Space fb` | Neovim normal | Find files (`Space ff`), live grep (`Space fg`), or switch buffers (`Space fb`) via Telescope |
| `Space gs` | Neovim normal | Open Telescope `git_status` picker to review modified files |
| `Space m` | Neovim normal | Toggle in-buffer Markdown rendering (`:RenderMarkdown toggle`) |
| `Space cd` or `:IdeCd [dir]` | Neovim normal | Synchronize Editor and Shell working directory |
| `H` or `L` | Neovim normal | Cycle previous or next buffer |
| `Home` | Neovim and Vim (`n/v/i`) | Smart-home: jump to first non-blank character on the line, or toggle to column 1 if already there |
| `:q`, `:wq`, `:qa`, or `:wqa` | Neovim command | Close Neovim window, buffer, or editor normally |
| `:Q [name...]` or `:Q! [name...]` | Neovim command | Quit current or named IDE workspace sessions (`:Quit`; `!` forces quit) |
| `quit [name...]`, `qide [name...]`, or `ide quit [-f] [name...]` | Shell | Safely quit current or named IDE workspace sessions (`-f` or `--force` discards unsaved buffers) |
| `idek [name...]` | Shell | Force-kill current or named IDE workspace sessions without checking unsaved buffers (`ide quit --force`) |
| `ide -n` or `ide new [name]` | Shell | Create a new workspace via `ide_create_workspace` or `mkdir` under `${IDE_WORKSPACE_PARENT:-$HOME}` and launch IDE (opens New Workspace prompt card without `<name>`) |
| `ide -o` or `ide dir [query]` | Shell | Open interactive `fzf` existing-directory picker across `zoxide` history, custom workspace roots, `$IDE_WORKSPACE_PARENT`, and `$HOME` subdirectories |
| `ide agent [<cli> \| restart] [name]` | Shell | Switch or restart an IDE session's AI Agent CLI (`agy`, `claude`, `codex`) and synchronize `@ide_ai_cli` |
| `ide -s` or `ide switch [name]` | Shell | Open two-pane `fzf` workspace switcher with live embedded AI Agent pane and streaming session previews (or open the existing-directory picker when none are running) |
| `ide next [name]` | Shell | Jump to the oldest `ATTN` blocker first, then the oldest unacknowledged `DONE` session |
| `ide list [--plain \| --json]` | Shell | List active IDE workspace sessions as an aligned table, raw session names (`--plain`), or structured JSON array (`--json`) |
| `ide open [-p \| --preview] <file>[:line] [name]` | Shell | Open or focusless-preview a file at an optional line number in the session's Main Editor pane via RPC |
| `ide send (--stdin \| --ref <path> \| --text <str>) [--no-focus \| --switch] [name]` | Shell | Stage stdin, workspace-relative `@file#L1-L2` reference, or text into the AI Agent prompt (`--switch` focuses target AI pane and switches sessions) |
| `ide state <state> [-m <str>] [name]` | Shell | Record deterministic AI lifecycle state (`running`, `approval`, `quota`, `done`, or `idle`) for an IDE session |
| `ide ack [name...]` | Shell | Acknowledge AI attention across one or more IDE sessions (`DONE` transitions to `IDLE`; `approval` mutes urgent alerts) |
| `ide pr [name]` | Shell | Open cached pull or merge request deliverable URL for an IDE session |
| `ide --agent <cli>` | Shell | Select AI CLI agent (`agy`, `claude`, or `codex`, overriding `$IDE_AI_CLI`) |
| `ide monitor` | Shell | Launch system monitor with `btop`, `htop`, and `top` fallback |
| `icd [dir\|--reset]` | Shell | Synchronize working directory across Editor and Shell panes |
| `v [+line] <file>` | Shell | Open file in the IDE Editor pane at optional line number (`-R`, `-O`, `-p`, and other `-*` flags run locally) |
| `IDE_AI_CLI`, `IDE_NOTIFY`, `IDE_NERD_FONTS`, `IDE_BROWSER`, `IDE_WORKSPACE_PARENT`, `IDE_WORKSPACE_DIRS`, `IDE_CREATE_TIMEOUT`, `IDE_LINK_RULES` | Environment | Configure default AI agent CLI, desktop banner policy (`0`, `1` or `unfocused`, `always`), Nerd Font icon output (`0` omits PUA glyphs), browser executable, default parent for `ide new`, colon-separated workspace roots, creation timeout (`120s`), or custom workspace hooks script |

## Interactive shell and Powerlevel10k prompt

Interactive Zsh and Bash sessions deliver sub-10 ms startup times, fast tab completion, and Solarized Dark styling:

- **Zsh engine and completion**:
  - Loads `fpath` tab completions, turns off XON and XOFF flow control (`NO_FLOW_CONTROL` so `Ctrl+s` works cleanly),
    binds `Alt+Left` and `Alt+Right` word jumps, and loads untracked local `*.d/` drop-ins.
  - `.zshenv-addendum` bootstraps non-interactive `PATH` and XDG toolchains ahead of OS defaults for SSH commands and
    `zsh -c` subshells without overriding caller `PATH` prefixes.
  - Both Zsh and Bash recover stale working directories automatically when a network workspace mount reconnects.
- **Powerlevel10k and Bash Git prompts** (`.p10k.zsh`, `.bashrc-addendum`, and `.config/shell/`):
  - **Single-line shelf prompt**: Renders the Solarized Dark Base02 shelf with OS icon, working directory, Git host
    icon, branch status, and command timing in both Zsh and Bash.
  - **Daemon-free Git status**: Queries `git status --porcelain=v2` directly without `gitstatusd`, supporting standard,
    SHA-256, and `reftable` repositories.
  - **Clickable pull and merge request badges**: Renders `<branch>@<N>` as a clickable link on GitHub, GitLab,
    Bitbucket, Gitea, Forgejo, and Codeberg. Background lookups via forge CLIs or `git ls-remote` keep the prompt
    non-blocking.
- **Syntax highlighting**: 24-bit `zsh-syntax-highlighting` colors valid commands Green, strings Cyan, numbers Magenta,
  paths Blue, and errors Red while keeping flags and operators neutral Base0 grey.
- **Autosuggestions and history search**: Zsh pairs asynchronous `zsh-autosuggestions` and prefix arrow search with
  `Ctrl+R` fuzzy history search via `fzf`. When `fzf` is absent in Bash, `.bashrc-addendum` provides a zero-dependency
  inline `Ctrl+R` drawer with smart-case filtering, multi-line restoration, active theme colors, and prompt-time history
  persistence (set `HOME_SETTINGS_BASH_CTRL_R=native` for stock Readline search).
- **Smart directory jumping**: `zoxide` provides frecency directory jumping (`z <dir>`) with interactive tree previews
  (`zi`).

## Developer toolchains and modern CLI suite

[Mise](https://mise.jdx.dev/) (`.mise.toml`) manages all polyglot runtimes, language servers, and 24-bit TrueColor CLI
tools declaratively in user-space:

| Tool | Command or shortcut | Role and Solarized Dark integration |
| :--- | :--- | :--- |
| `java` | `java`, `javac` | LTS Java runtime and compiler (`java = "lts"`, targeting Java 21 and 25 LTS) |
| `maven` | `mvn <goal>` | Apache Maven build automation and dependency manager for Java projects |
| `node` | `node`, `npm`, `npx` | LTS Node.js JavaScript and TypeScript runtime (`node = "lts"`) |
| `npm:typescript` | `tsc`, `tsserver` | TypeScript 6 compiler and `tsserver.js` runtime engine backing `ts_ls` in Neovim |
| `npm:typescript-language-server` | `typescript-language-server` | TypeScript and JavaScript language server (`ts_ls`) with automatic workspace and Mise `tsserver.js` resolution |
| `npm:pyright` | `pyright`, `pyright-langserver` | Static type checker and language server (`pyright`) for Python |
| `npm:bash-language-server` | `bash-language-server` | Language server (`bashls`) for Bash and POSIX shell scripts with `shellcheck` diagnostics |
| `npm:yaml-language-server` | `yaml-language-server` | Language server (`yamlls`) for YAML configuration and workflow files |
| `npm:vscode-langservers-extracted` | `vscode-json-language-server` | Language server suite (`jsonls`) for JSON and JSONC configuration documents |
| `go` | `go <cmd>` | Stable Go toolchain with XDG-compliant `GOPATH` and `GOCACHE` |
| `python` | `python3`, `pip` | Stable Python runtime and package tooling |
| `rust` | `cargo`, `rustc`, `rustup` | Stable Rust compiler and Cargo build toolchain |
| `elan` | `elan`, `lean`, `lake`, `leanc` | Lean 4 theorem prover and functional programming toolchain manager with XDG-compliant `ELAN_HOME` |
| `terraform` | `terraform`, `tf` | Infrastructure-as-code CLI with Zsh and Bash tab completion |
| `neovim` | `nvim`, `vi`, `vim`, `v` | Modern Lua editor (`neovim = "latest"`) with Native LSP, Tree-sitter, and Solarized Dark theme |
| `tree-sitter` | `tree-sitter <cmd>` | Tree-sitter parser generator CLI required to compile custom pinned grammar revisions |
| `bat` | `bat <file>`, `b <file>` | TrueColor syntax-highlighting pager with 37 custom syntaxes matching Neovim Tree-sitter (`cat` remains pure coreutils) |
| `delta` | `git diff`, `git show` | TrueColor diff pager with word-level intra-line highlights, line numbers, and subtle Solarized tints |
| `dust` | `ds` | Graphical proportional disk space visualizer (Rust `du -sh` alternative) |
| `tealdeer` | `tldr <cmd>` | Fast offline cheatsheet viewer with Solarized Dark TrueColor styling |
| `glow` | `glow <file>` | Terminal Markdown reader and renderer |
| `zoxide` | `z <dir>`, `zi` | Frecency directory jumper with destination path echo and interactive `eza` previews |
| `fzf` | `Ctrl+R`, `Ctrl+T` | Fuzzy finder powering command history, file navigation, and Telescope pickers |
| `ripgrep` | `rg <pattern>` | Recursive regular expression search powering `fzf` file discovery and Neovim Telescope live grep |
| `fd` | `fd <query>`, `fs` | Fast file and directory tree search |
| `eza` | `e`, `el`, `et` | Modern `ls` replacement with Nerd Font icons, Git status, and directory tree views |
| `sd` | `sd 'find' 'replace' <file>` | Intuitive regular expression find-and-replace CLI (escaping-free `sed` alternative) |
| `jq` | `jq <filter>` | CLI JSON processor with calibrated Solarized Dark syntax colors |
| `yq` | `yq <filter>` | Portable processor for YAML, JSON, XML, CSV, and Java Properties files |
| `btop` | `btop` | System resource monitor with custom TrueColor Solarized Dark gradients and Vim keys |
| `gh` | `gh <cmd>` | Official GitHub CLI for pull requests, issues, and workflow inspection |
| `mise` | `mise <cmd>` | Polyglot runtime manager for all language toolchains and CLI utilities declared in `.mise.toml` |
| `shellcheck` | `shellcheck <script>` | Static analysis linter for POSIX and Bash shell scripts |

## Terminal emulators and system monitoring

Terminal profiles and system monitors ship with Ethan Schoonover's Solarized Dark palette, calibrated dim-text contrast
(`#586E75`), and `MesloLGS Nerd Font Mono` typography:

- **Ghostty** (`dotfiles/.config/ghostty/config` and `dotfiles/.config/ghostty/keybinds.conf`):
  - Applies 24-bit Solarized Dark colors, `MesloLGS Nerd Font Mono` (12pt), steady block cursor (`no-cursor,ssh-env`
    shell integration for safe remote `TERM` negotiation), flush edges, and `macos-option-as-alt = true`.
  - Manages splits and tabs natively: `Ctrl+Shift+D` opens a split, `Ctrl+Shift+W` closes the surface,
    `Ctrl+Shift+Enter` toggles split zoom, `Ctrl+Shift+H/J/K/L` move across splits, and `Ctrl+Shift+T` opens a tab.
  - Forwards ESC-prefixed sequences for `Alt+Left/Right/Up/Down` (word navigation) and `Alt+Shift+Left/Right/Up/Down`
    (Tmux pane resizing). Symlinks into `~/.config/ghostty/` and macOS `Application Support`.
- **GNOME Terminal** (`bin/gnome-terminal-solarized`):
  - Provisions the Solarized Dark TrueColor profile into `dconf` with `MesloLGS Nerd Font Mono 12`, block cursor, and
    silent bell.
  - Calibrates ANSI Color 8 to Solarized Base01 (`#586E75`) so dim text and autosuggestions stay clearly readable.
- **macOS Terminal.app** (`bin/macos-terminal-solarized`):
  - Provisions `colors/Solarized-Dark.terminal` as the default profile with `MesloLGS Nerd Font Mono` (12pt),
    `useOptionAsMetaKey` on, and calibrated dim-text contrast.
- **Btop++ system monitor** (`dotfiles/.config/btop/btop.conf`):
  - Configures `themes/solarized_dark.theme` with Braille graphs, rounded borders, and Vim keys (`h/j/k/l` and `g/G`).

| Keybinding | Application | Description |
| :--- | :--- | :--- |
| `Ctrl+Shift+D` | Ghostty | Open a new split automatically (`new_split:auto`) |
| `Ctrl+Shift+W` | Ghostty | Close the active terminal surface (`close_surface`) |
| `Ctrl+Shift+Enter` | Ghostty | Toggle zoom on the active split (`toggle_split_zoom`) |
| `Ctrl+Shift+H/J/K/L` | Ghostty | Move focus across left, bottom, top, or right Ghostty splits |
| `Ctrl+Shift+T` | Ghostty | Open a new terminal tab (`new_tab`) |
| `Alt+Left/Right/Up/Down` | Ghostty | Forward ESC-prefixed arrow sequences for prompt and shell word navigation (with `macos-option-as-alt = true`) |
| `Alt+Shift+Left/Right/Up/Down` | Ghostty | Forward ESC-prefixed shifted arrow sequences (`\x1b[1;4*`) to Tmux for 1-chord pane resizing |
| `h/j/k/l`, `g/G` | Btop++ | Navigate process lists and jump to top or bottom using Vim keys |

### Color theme management (`theme`)

The `theme` command switches the active color scheme across all terminal emulators, editors, prompts, and CLI tools at
once. It persists state to `${XDG_CONFIG_HOME:-$HOME/.config}/home-settings/theme` and generates shell exports in
`${XDG_CONFIG_HOME:-$HOME/.config}/home-settings/theme-env.sh`:

<!-- BEGIN GENERATED THEME CATALOG -->
- **Built-in palettes (22 managed themes)**:
  - **Classic developer palettes (14)**: `solarized-dark` (default), `solarized-light`, `catppuccin-mocha`,
    `catppuccin-latte`, `gruvbox-dark`, `gruvbox-light`, `rose-pine`, `rose-pine-dawn`, `everforest-dark`,
    `tokyonight-night`, `kanagawa-wave`, `dracula`, `nord`, and `onedark`.
  - **Major U.S. holiday palettes (8)**: `new-years`, `valentines`, `st-patricks`, `easter`, `independence-day`,
    `halloween`, `thanksgiving`, and `christmas`.
<!-- END GENERATED THEME CATALOG -->
- **Interactive fuzzy picker**: Running bare `theme` opens an `fzf` selector pre-positioned on the active theme with a
  live TrueColor swatch, diff, prompt, and syntax preview (`theme --preview {1}`), applying the choice on `Enter`.
- **Unified multi-tool synchronization**: Applying a theme via `theme <name>` or `:Theme <name>` updates every managed
  surface in one pass:
  - **Terminal emulators**: Ghostty, GNOME Terminal (`dconf`), macOS `Terminal.app`, and live OSC 10, 11, 12, and 4
    palette sequences.
  - **Editors and multiplexers**: Neovim (with live RPC hot-reload across active IDE sockets), Vim, and Tmux (with live
    server reload).
  - **CLI viewers and prompts**: `bat` (`colors/*.tmTheme`), `delta`, `btop`, `tealdeer`, Powerlevel10k, Bash prompt
    and history drawer, `fzf`, `eza`, `jq`, `less`, `LS_COLORS`, and Zsh syntax highlighting.
  - **Portable fallbacks**: Standalone `dotfiles/.vimrc` embeds all built-in palettes in one file.
    `dotfiles/.bashrc-addendum` paired with `dotfiles/.config/shell/` keeps zero-dependency Bash theme and prompt parity
    on remote servers and degrades cleanly when sourced alone.
- **User-defined custom themes**: Place any `.theme` or `.conf` file in `${XDG_CONFIG_HOME:-$HOME/.config}/themes/` (or
  scaffold one with `theme --create <name> [--from <base>]`) to register a custom 16-color palette across `theme --list`,
  `:Theme` completion, `fzf` previews, and tool generation.

| Command | Description |
| :--- | :--- |
| `theme` | Open interactive `fzf` picker with live TrueColor palette and syntax preview |
| `theme <name>` | Switch all terminal emulators, editors, prompts, and CLI tools to `<name>` |
| `theme --holiday` | Switch to the nearest upcoming or active U.S. holiday theme |
| `:Theme [name\|--holiday]` | View or switch the active color theme directly inside Neovim or Vim (with tab completion) |
| `theme --list [--plain]` | List all built-in and user-defined themes (marking the active theme with `*`, or raw slugs with `--plain`) |
| `theme --current` | Print the active theme name |
| `theme --preview [name]` | Render a TrueColor 16-color swatch and semantic syntax preview in the terminal |
| `theme --create <name> [--from <base>]` | Scaffold a custom user theme in `~/.config/themes/<name>.theme` |
| `theme --path` | Print the user custom themes directory path (`~/.config/themes`) |
| `theme --dry-run <name>` | Preview all configuration changes for `<name>` without modifying files |

## Extensibility and customization

Extend the workstation locally without modifying tracked files:

- **Add a dotfile**: Drop any file or directory into `dotfiles/`. Provisioning discovers and symlinks it into `$HOME`
  automatically while backing up existing physical directories to `.bak.<timestamp>`.
- **Add a CLI utility**: Drop any executable script into `bin/` to symlink it automatically into `~/.local/bin/`.
- **Add a custom color theme**: Scaffold a user theme with `theme --create <name>` or place `<name>.theme` in
  `~/.config/themes/` and apply it with `theme <name>`. For built-in repository themes, place `<name>.theme` in
  `colors/themes/` and run `make sync-themes` to materialize derived assets.
- **Local drop-in extensions**: Keep machine-specific or private settings in untracked local hooks:
  - `~/.environment-variables.d/*.sh`: Custom exports and `PATH` entries.
  - `~/.aliases.d/*.sh`: Custom shell aliases.
  - `~/.zsh-functions.d/*.zsh`: Custom Zsh functions.
  - `~/.config/ide/links.sh`: Custom workspace hooks for `ide` (overridable via `$IDE_LINK_RULES`):
    - Define `ide_create_workspace NAME` to create a workspace for `ide new` and `Alt+n` and print its path on `stdout`
      (`120s` default timeout via `$IDE_CREATE_TIMEOUT`; defaults to `${IDE_WORKSPACE_PARENT:-$HOME}/<name>`).
    - Define `ide_workspace_dirs` to print newline-delimited workspace roots for `ide dir`, `Alt+o`, and Zsh tab
      completion (`1.0s` timeout; merges colon-separated `$IDE_WORKSPACE_DIRS`).
    - Define `ide_resolve_workspace TARGET` to resolve custom workspace shorthand (`ide <name>`,
      `ide <name>/<subpath>`) or workspace mount roots (`1.0s` timeout).
    - Define `ide_resolve_link WORD CWD` to print a target URL for a clicked token and return `0`.
    - Define `ide_session_name DIR` to print a custom Tmux session name for a workspace directory.
    - Define `ide_notify STATE SESSION AI_CLI WORKDIR TITLE BODY` to dispatch custom async notifications on `approval`
      and unacknowledged `done` transitions.
    - Define `ide_vcs_summary WORKDIR` to print `branch|dirty|detail|url` for non-Git checkouts (`0.4s` timeout).
  - **AI CLI lifecycle hooks and keybindings**: `setup/modules/75-ai-hooks.sh` (skip with `--skip hooks`) merges
    `ide state` hooks into `~/.gemini/config/hooks.json` (`agy`, under `"ide-state"`), `~/.claude/settings.json`
    (`claude`), and `~/.codex/config.toml` (`codex`) alongside `alt+g` keybinding overrides without overwriting custom
    user rules. Enable local OS banners with `export IDE_NOTIFY=1` in `~/.environment-variables.d/notify.sh`:

    ```json
    {
      "hooks": {
        "SessionStart": [{
          "hooks": [{
            "type": "command",
            "command": "[ -n \"${TMUX:-}\" ] && command -v ide >/dev/null 2>&1 && ide state idle </dev/null || true"
          }]
        }],
        "UserPromptSubmit": [{
          "hooks": [{
            "type": "command",
            "command": "[ -n \"${TMUX:-}\" ] && command -v ide >/dev/null 2>&1 && ide state running </dev/null || true"
          }]
        }],
        "PreToolUse": [{
          "hooks": [{
            "type": "command",
            "command": "[ -n \"${TMUX:-}\" ] && command -v ide >/dev/null 2>&1 && ide state running </dev/null || true"
          }]
        }],
        "Notification": [{
          "hooks": [{
            "type": "command",
            "command": "[ -n \"${TMUX:-}\" ] && command -v ide >/dev/null 2>&1 && ide state approval || true"
          }]
        }],
        "Stop": [{
          "hooks": [{
            "type": "command",
            "command": "[ -n \"${TMUX:-}\" ] && command -v ide >/dev/null 2>&1 && ide state done || true"
          }]
        }]
      }
    }
    ```

    ```toml
    # ~/.codex/config.toml
    notify = ["ide", "state", "done"]
    ```

  - `~/.config/zsh/p10k.local.zsh`: Local Powerlevel10k overrides sourced before prompt reload (such as custom folder
    markers or `POWERLEVEL9K_VCS_DISABLED_WORKDIR_PATTERN` for slow network mounts).
- **Add a provisioning stage**: Drop a numbered script into `setup/modules/` (such as `setup/modules/80-custom.sh`).

## Git and shell shortcuts

Shell aliases in `dotfiles/.aliases` and functions in `dotfiles/.zsh-functions` (backed by `dotfiles/.config/shell/`)
provide shortcuts for history search, directory jumping, `eza` listings, IDE sessions, themes, and Git branch
maintenance:

| Shortcut | Description |
| :--- | :--- |
| `Ctrl+R` | Fuzzy search command history via `fzf` (with zero-dependency inline drawer fallback in Bash when `fzf` is absent) |
| `HOME_SETTINGS_BASH_CTRL_R=native` | Turn off the fallback Bash `Ctrl+R` inline history drawer and use stock Readline incremental search when `fzf` is absent |
| `z <dir>` | Jump to frecency-ranked directory via `zoxide` |
| `zi` | Interactive directory jump with live `eza` preview |
| `sd <find> <replace> <file>` | Regular expression find-and-replace via `sd` |
| `b <file>` or `bat` | Syntax-highlighted file viewer (`cat` remains standard coreutils) |
| `vi`, `vim`, or `v` | Launch Neovim (inside `ide`, `v [+line] <file>` opens in the main Editor pane) |
| `ide [dir\|name]` or `ide3 [dir\|name]` | Launch or attach to a 3-pane IDE workspace by directory path, session name, or custom workspace shorthand |
| `ide2 [dir\|name]` | Launch or attach to a 2-pane IDE workspace by directory path, session name, or custom workspace shorthand (`ide --2pane`) |
| `quit [name...]` or `qide [name...]` | Gracefully quit the active or named IDE workspace sessions (`ide quit`) |
| `idek [name...]` | Force-kill the active or named IDE workspace sessions (`ide quit --force`) |
| `icd [dir\|--reset]` | Synchronize the working directory across IDE Editor and Shell panes |
| `theme [name]` | Switch active color scheme across all tools or open interactive `fzf` theme picker |
| `ds` | Graphical disk space analyzer via `dust` |
| `tldr <cmd>` | Practical command cheatsheet viewer via `tealdeer` |
| `update` | Update system packages, Flatpaks, Snaps, and Mise toolchains (`update-system`) |
| `ls` | Standard directory listing with active theme color (`ls --color=auto`) |
| `ll` | Long directory listing including hidden files (`ls -alF`) |
| `la` | Directory listing including hidden files except `.` and `..` (`ls -A`) |
| `l` | Compact column directory listing (`ls -CF`) |
| `e` | Grid directory listing with Nerd Font icons (`eza`) |
| `el` | Detailed `eza` listing with Git status, headers, and ISO timestamps |
| `elm` | Detailed `eza` listing sorted by modification time (newest last) |
| `et` | 2-level directory tree view with icons (`eza --tree`) |
| `elt` | Detailed 2-level directory tree view with Git status and timestamps |
| `elx` | Extended forensic listing with inodes, hard links, blocks, and extended attributes |
| `fs` | Recursive directory tree search (`fd` and `tree --fromfile`) |
| `gcommit` | Stage all changes and commit (`git add -A && git commit`) |
| `gamend` | Stage all changes and amend the previous commit without editing the message |
| `gpush` | Push current branch to `origin` and set upstream (`git push -u origin HEAD`) |
| `gpushf` | Force-push current branch safely and set upstream (`git push -u --force-with-lease origin HEAD`) |
| `gpull` | Pull with rebase and autostash (`git pull --rebase --autostash`) |
| `gup` | Pull with rebase, autostash, and remote branch pruning (`--prune`) |
| `gprune` | Delete local branches already merged into the default branch |
| `gpurge` | Force-delete (`-D`) all local branches except `main` or `master` |
| `gsync` | Fetch and rebase current branch onto current `main` or `master` |
| `guser-branch` | Rename current branch with `$USER/` prefix (refuses `main` or `master`) |
| `tf` | Shorthand alias for `terraform` |

## Standalone utilities (`bin/`)

`setup/modules/20-bin.sh` symlinks executable scripts in `bin/` into `~/.local/bin/`, while `libexec/ide_lib/` and
`libexec/theme_lib/` stay private to the repository. Every utility runs under `set -euo pipefail` and accepts `-h` or
`--help`:

| Script | Key options and arguments | Description |
| :--- | :--- | :--- |
| `gen-passwd` | `-u`, `-l`, `-n`, `-s`, `-t`, `-h, --help`, `[length]` | Generate random passwords with configurable length (default `16`) and character sets (uppercase, lowercase, digits, and symbols) |
| `gnome-terminal-solarized` | `--theme <name>`, `--dry-run`, `-h, --help` | Provision or preview the active TrueColor theme profile in GNOME Terminal (`dconf`) |
| `ide` | `--2pane`, `--agent <cli>`, `-d, --detach`, `list [--plain \| --json]`, `switch, -s [name]`, `new, -n [name]`, `dir, -o [query]`, `agent [<cli>\|restart] [name]`, `next [name]`, `cd [dir\|--reset]`, `refresh [name]`, `quit [-f \| --force] [name...]`, `open [-p \| --preview] <file>[:line] [name]`, `send (--stdin \| --ref <path> \| --text <str>) [--no-focus \| --switch] [name]`, `state <state> [-m \| --message <str>] [name]`, `ack [name...]`, `pr [name]`, `keys`, `monitor`, `-h, --help`, `[dir\|name]` | Launch and manage multi-session Tmux, Neovim, and AI Agent (`agy`, `claude`, `codex`) IDE workspaces, hook-backed workspace creation, structured JSON fleet inspection, custom external workspace roots, lifecycle states, notifications, deliverable links, session switching, and context dispatch |
| `macos-terminal-solarized` | `--theme <name>`, `--dry-run`, `-h, --help` | Provision or preview the active TrueColor theme profile in macOS `Terminal.app` |
| `repeat-until-success` | `-n <attempts>`, `-s, -d <seconds>`, `-t`, `-h, --help`, `<command> [args...]` | Retry a command up to `N` attempts (default `10`) with a configurable delay in seconds (default `30`) |
| `sum` | `-d <delim>`, `-k <col>`, `-H`, `-a`, `-s`, `-f <fmt>`, `-t`, `-h, --help`, `[numbers... \| files...]` | Sum numbers from stdin, files, or arguments with support for CSV columns, human byte units, averages, and summary statistics |
| `theme` | `-l, --list`, `--plain`, `-c, --current`, `-s, --set <name>`, `--holiday`, `-p, --preview [name]`, `--env [name]`, `--create <name> [--from <base>] [-f, --force]`, `--path`, `--no-live`, `-n, --dry-run [name]`, `-h, --help`, `[name]` | Switch, preview, or scaffold color themes across terminal emulators, Neovim, Vim, Tmux, Bat, Delta, Btop, Tealdeer, Fzf, Eza, `LS_COLORS`, and shell prompts |
| `update-system` | `--all`, `--system-only`, `--skip <target,...>`, `--macos-system`, `--os <distro>`, `-i, --interactive`, `-n, --dry-run`, `-h, --help` | Cross-platform system package and toolchain updater (APT, DNF, Homebrew, Pacman, Snap, Flatpak, and Mise) |

## Development and testing

Every script enforces `set -euo pipefail` for fail-fast safety. Run the full verification pipeline or individual test
suites through `make` or `tests/`:

```bash
# Run full automated test suite (500+ tests across 10 test modules)
make test
./tests/run.sh

# Run individual test suites
make test-system-setup
make test-dotfiles
make test-bin
make test-theme
make test-ide-fleet
make test-env
make test-zsh
make test-completions
make test-vim
make test-fonts

# Synchronize derived theme assets and standalone tables after editing colors/themes/*.theme
make sync-themes

# Run syntax, ShellCheck, Python AST, documentation, and theme sync lint validation
make lint
./tests/lint.sh

# Run both lint and test suites
make check
```
