# CLI, keybinding, and shortcut reference

This reference indexes every installer option, keyboard shortcut, shell alias, Mise toolchain, theme command, and
standalone utility in `home-settings`. For task walkthroughs, see [docs/ide-guide.md](ide-guide.md) and
[docs/customization.md](customization.md).

## Table of contents

- [Installation options](#installation-options)
- [IDE workspace keybindings and navigation](#ide-workspace-keybindings-and-navigation)
- [Terminal and monitor keybindings](#terminal-and-monitor-keybindings)
- [Theme commands](#theme-commands)
- [Git and shell shortcuts](#git-and-shell-shortcuts)
- [Developer toolchains and modern CLI suite](#developer-toolchains-and-modern-cli-suite)
- [Standalone utilities](#standalone-utilities)

## Installation options

Pass any combination of these flags to `./setup.sh`:

| Option | Default | Description |
| :--- | :--- | :--- |
| `(default)` | on | Full machine setup: native OS packages via `apt`, `dnf`, or `brew` plus user environment (requires `sudo`) |
| `--user` | off | Configure user dotfiles, utilities, MesloLGS Nerd Font Mono, and tools only (no `sudo` required) |
| `--system-only` | off | Provision native OS packages and system runtimes only |
| `--uninstall[=<target>]` | off | Remove managed artifacts (`all` default, or `dotfiles,fonts,bin`), preserving unmanaged `~/.vim/bundle` and `~/.vim/autoload` and restoring `ZSH_THEME="robbyrussell"` |
| `--os <distro>` | auto | Target OS family override: `ubuntu` (Debian and `apt`), `fedora` (RHEL and `dnf`), or `macos` (Homebrew) |
| `--db <engine,...>` | `none` | Database server daemons to install: `postgres`, `mariadb`, `all`, or `none` (client CLIs install unless `db` is in `--skip`) |
| `--gui[=<app,...>]` | `none` | Optional desktop apps: bare `--gui` (or `all`) installs `ghostty,chrome,code`, or pass comma-separated `ghostty,chrome,code,intellij,intellij-ultimate,none` |
| `--theme <name>` | `solarized-dark` | Initial color theme to apply across terminal, editor, multiplexer, and CLI tools |
| `--skip <stage,...>` | none | Skip comma-separated provisioning stages: `packages,db,dotfiles,bin,fonts,tools,nvim,vim,zsh,bash,completions,terminal,hooks` |
| `-n, --dry-run` | off | Preview actions without modifying the system |
| `-h, --help` | off | Display CLI help and usage information |

## IDE workspace keybindings and navigation

All keyboard shortcuts, mouse actions, editor commands, `ide` subcommands, and environment variables across `ide`
workspaces:

| Keybinding or action | Context | Description |
| :--- | :--- | :--- |
| `Alt+h/j/k/l` | Universal | Move focus across Neovim splits and Tmux panes |
| `Ctrl+h/j/k/l` | Neovim normal | Move focus across internal Neovim splits (`Ctrl+j/k` move through Telescope results) |
| `Alt+a` or `Space a` | Universal and Neovim normal | Focus or restore AI Agent pane, or press again to bounce back |
| `Alt+e` | Universal | Focus or restore Editor pane, or press again to bounce back |
| `Alt+t` or `Space t` | Universal and Neovim normal | Focus or restore Shell pane, or press again to bounce back |
| `Alt+w`, `Space s`, `Prefix + w`, or `Prefix + s` | Universal | Open two-pane workspace switcher (`ide switch` or `ide -s`) with session list and live AI preview (`Ctrl+a/e/t` select pane, `Ctrl+x` quits, `Ctrl+r` or `F5` reloads, `F1` help) |
| `Alt+n` or `Space n` | Universal and Neovim normal | Open New Workspace prompt card (`ide new`, with `Tab` agent cycle, `Alt+2` layout toggle, and `Alt+o` flip to existing directories) |
| `Alt+o` or `Space o` | Universal and Neovim normal | Open existing-directory picker (`ide dir`, with active-session badges, previews, and `Alt+n` flip to New Workspace) |
| `Alt+l`, `Alt+h`, or `Alt+a` | `ide switch` (`Alt+w`) | Dock and focus the live AI Agent pane (`Alt+l` or click), undock back to the session list (`Alt+h`), or toggle between them (`Alt+a`). `Alt+e` and `Alt+t` jump to Editor or Shell |
| `Ctrl+y`, `Ctrl+o`, or `Alt+r` | `ide switch` (`Alt+w`) | Acknowledge highlighted or `Tab`-selected sessions (`Ctrl+y`), open cached pull or merge request URL (`Ctrl+o`), or switch and restart the session AI Agent CLI (`Alt+r`) |
| `Alt+Shift+W`, `Prefix + W`, or `Prefix + S` | Universal | Jump to the oldest `ATTN` blocker first, then the oldest unacknowledged `DONE` session (`ide next`) |
| `Alt+g` (`alt+g`) | AI Agent (`agy` and `claude`) | Jump to the next waiting subagent in `agy` or toggle extended thinking in `claude`, freeing `Alt+t` for the IDE Shell pane |
| `Space a` or `Space A` | Neovim visual | Send visual line-range reference (`@file#L1-L2`, or selected text in unnamed buffers) to the AI Agent (`Space A` stages with `--no-focus`) |
| `Space il`, `Space if`, `Space ia`, or `Space id` | Neovim normal | Send current line (`Space il`), send whole file (`Space if`), stage whole file without leaving Editor (`Space ia`), or send buffer diagnostics (`Space id`) to the AI Agent |
| `:IdeSend [name]` or `:IdeSend! [name]` | Neovim normal or visual | Stage current line or visual range into `<name>` AI prompt (`!` switches focus to `<name>`) |
| `Alt+u` or `Prefix + v` | Universal | Enter Tmux scrollback `copy-mode` (`Alt+u` inside `copy-mode-vi` pages up half a screen) |
| `a` | Tmux `copy-mode-vi` | Send highlighted terminal selection directly to the session's AI Agent (`ide send --stdin`) |
| `Alt+Shift+A` | Universal | Hide or restore the AI Agent pane without stopping the running agent |
| `Alt+Shift+E` | Universal | Hide or restore the Editor pane without closing open files |
| `Alt+Shift+T` | Universal | Hide or restore the Shell pane without stopping running commands |
| `Alt+Shift+M` or `Prefix + m` | Universal | Open floating system monitor popup (`ide monitor` with `btop`, `htop`, and `top` fallback) |
| `Alt+Shift+H/J/K/L` | Tmux | Swap active pane left, down, up, or right |
| `Alt+z` | Tmux | Toggle full-window pane zoom |
| `Alt+Shift+Left/Down/Up/Right` or `Prefix + H/J/K/L` | Tmux | Resize active pane by 5 cells (or drag borders with the mouse) |
| `Prefix + \|` or `Prefix + -` | Tmux | Split active pane horizontally (`\|`) or vertically (`-`) in the current directory |
| `Prefix + b` | Tmux | Toggle top Tmux status bar visibility |
| `Prefix + r` | Tmux | Refresh active IDE sessions (`ide refresh`) or reload `~/.tmux.conf` |
| `Alt+?`, `Space ?`, or `Prefix + ?` | Universal | Open interactive keybinding cheatsheet popup (`ide keys`, or `F1` inside `ide -s` and the cheatsheet) |
| `Click status bar` | Tmux mouse | Left-click, double-click, or triple-click session or `fleet` badge for workspace switcher, `attn` for next waiting AI, or `tab_*` badges to focus (right-click for workspace menu) |
| `Alt+c` or `Alt+v` | Universal | Copy selection to clipboard and clear highlight (`Escape` clears) or paste from clipboard |
| `Ctrl+Click` or `Alt+Click` | Shell, AI, and Editor | Open terminal paths, compiler errors, or URLs. In Neovim, follow Markdown links, images, `#anchors`, or code definitions |
| `gx` | Neovim normal | Open link or image target under cursor (`#anchor`, path, or URL), falling back to go-to-definition |
| `gd`, `gr`, or `K` | Neovim code | Go to definition (`gd`), find references (`gr`), or show hover documentation (`K`) |
| `gd` or `Enter` | Neovim Markdown | Follow Markdown link or image under cursor, falling back to definition (`gd`) or newline (`Enter`) |
| `Space rn`, `Space ca`, or `Space d` | Neovim code | Rename symbol (`Space rn`), run code action (`Space ca`), or show line diagnostics float (`Space d`) |
| `Space jo`, `Space jv`, `Space jc`, or `Space jm` | Neovim Java | Organize imports (`Space jo`), extract variable (`Space jv`), extract constant (`Space jc`), or extract method (`Space jm`) |
| `Mouse4` or `Mouse5` | Universal and Editor | Jump backward (`Ctrl+O`) or forward (`Ctrl+I`) in the Editor jumplist |
| `Alt+q` or `Space q` | Universal | Quit the IDE workspace after checking for unsaved changes (`Alt+Shift+Q` forces quit) |
| `Space w` or `Space h` | Neovim and Vim normal | Save current buffer (`Space w`) or clear search highlight (`Space h`) |
| `Space e` or `Space E` | Neovim normal | Open file explorer at buffer directory or working directory (`h/j/k/l` navigate, `Enter` open, `=` save edits, `g?` help, `q` close) |
| `Space ff`, `Space fg`, or `Space fb` | Neovim normal | Find files (`Space ff`), live grep (`Space fg`), or switch buffers (`Space fb`) |
| `Space gs` | Neovim normal | Open Jujutsu or Git status picker to review modified files |
| `Space m` | Neovim normal | Toggle formatted Markdown preview inside the buffer |
| `Space cd` or `:IdeCd [dir]` | Neovim normal | Synchronize Editor and Shell working directory |
| `H` or `L` | Neovim normal | Cycle previous or next buffer |
| `Home` | Neovim and Vim (`n/v/i`) | Smart-home: jump to first non-blank character on the line, or toggle to column 1 if already there |
| `:q`, `:wq`, `:qa`, or `:wqa` | Neovim command | Close Neovim window, buffer, or editor normally |
| `:Q [name...]` or `:Q! [name...]` | Neovim command | Quit current or named IDE workspace sessions (`:Quit`, or `!` to force quit) |
| `quit [name...]`, `qide [name...]`, or `ide quit [-f] [name...]` | Shell | Safely quit current or named IDE workspace sessions (`-f` or `--force` discards unsaved buffers) |
| `idek [name...]` | Shell | Force-close current or named IDE workspace sessions without checking unsaved buffers (`ide quit --force`) |
| `ide -n` or `ide new [name]` | Shell | Create a new workspace via `ide_create_workspace`, `jj workspace add` inside a Jujutsu repository, or `mkdir` under `${IDE_WORKSPACE_PARENT:-$HOME}` and launch IDE (opens prompt card without `<name>`) |
| `ide -o` or `ide dir [query]` | Shell | Open interactive existing-directory picker across `zoxide` history, custom roots, and `$HOME` subdirectories |
| `ide agent [<cli> \| restart] [name]` | Shell | Switch or restart an IDE session's AI Agent CLI (`agy`, `claude`, `codex`) |
| `ide -s` or `ide switch [name]` | Shell | Open two-pane workspace switcher with live AI preview (or open the directory picker when none are running) |
| `ide next [name]` | Shell | Jump to the oldest `ATTN` blocker first, then the oldest unacknowledged `DONE` session |
| `ide list [--plain \| --json]` | Shell | List active IDE sessions as an aligned table, raw session names (`--plain`), or JSON array (`--json`) |
| `ide open [-p \| --preview] <file>[:line] [name]` | Shell | Open or preview a file at an optional line number in the session's Main Editor pane |
| `ide send (--stdin \| --ref <path> \| --text <str>) [--no-focus \| --switch] [name]` | Shell | Stage stdin, `@file#L1-L2` reference, or text into the AI Agent prompt (`--switch` focuses target AI pane) |
| `ide state <state> [-m <str>] [name]` | Shell | Record AI lifecycle state (`running`, `approval`, `quota`, `done`, or `idle`) for an IDE session |
| `ide ack [name...]` | Shell | Acknowledge AI attention across one or more IDE sessions (`DONE` transitions to `IDLE` and `approval` mutes alerts) |
| `ide pr [name]` | Shell | Open cached pull or merge request URL for an IDE session |
| `ide --agent <cli>` | Shell | Select AI CLI agent (`agy`, `claude`, or `codex`, overriding `$IDE_AI_CLI`) |
| `ide monitor` | Shell | Launch system monitor with `btop`, `htop`, and `top` fallback |
| `icd [dir\|--reset]` | Shell | Synchronize working directory across Editor and Shell panes |
| `v [+line] <file>` | Shell | Open file in the IDE Editor pane at optional line number (`-R`, `-O`, `-p`, and other `-*` flags run locally) |
| `IDE_AI_CLI`, `IDE_NOTIFY`, `IDE_NERD_FONTS`, `IDE_BROWSER` | Environment | Configure default AI CLI (`agy`, `claude`, `codex`), desktop banner policy (`0`, `1` or `unfocused`, `always`), Nerd Font output (`0` omits icons), and browser executable |
| `IDE_WORKSPACE_PARENT`, `IDE_WORKSPACE_DIRS`, `IDE_CREATE_TIMEOUT`, `IDE_LINK_RULES` | Environment | Configure parent directory for `ide new`, colon-separated workspace roots, `ide_create_workspace` timeout (`120s`), and custom workspace or link hooks script |

## Terminal and monitor keybindings

Shortcuts configured for Ghostty and Btop++:

| Keybinding | App | Description |
| :--- | :--- | :--- |
| `Ctrl+Shift+D` | Ghostty | Open a new split automatically (`new_split:auto`) |
| `Ctrl+Shift+W` | Ghostty | Close the active terminal surface (`close_surface`) |
| `Ctrl+Shift+Enter` | Ghostty | Toggle zoom on the active split (`toggle_split_zoom`) |
| `Ctrl+Shift+H/J/K/L` | Ghostty | Move focus across left, bottom, top, or right Ghostty splits |
| `Ctrl+Shift+T` | Ghostty | Open a new terminal tab (`new_tab`) |
| `Alt+Left/Right/Up/Down` | Ghostty | Forward arrow sequences for prompt and shell word navigation (`macos-option-as-alt = true`) |
| `Alt+Shift+Left/Right/Up/Down` | Ghostty | Forward shifted arrow sequences to Tmux for 1-chord pane resizing |
| `h/j/k/l`, `g/G` | Btop++ | Navigate process lists and jump to top or bottom using Vim keys |

## Theme commands

Manage built-in and custom palettes from the shell or inside Vim and Neovim:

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

## Git and shell shortcuts

Aliases and shell functions available across Zsh and Bash:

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
| `idek [name...]` | Force-close the active or named IDE workspace sessions (`ide quit --force`) |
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
| `jst` | Show Jujutsu working-copy status (`jj status`) |
| `jl` | Show Jujutsu revision graph (`jj log`) |
| `jla` | Show all Jujutsu revisions (`jj log -r "all()"`) |
| `jd` | Show Jujutsu diff (`jj diff`, paged with `delta`) |
| `jn` | Create a new Jujutsu working-copy change (`jj new`) |
| `jdesc` | Edit the current Jujutsu change description (`jj describe`) |
| `jsq` | Squash changes into parent revision (`jj squash`) |
| `jrb` | Rebase Jujutsu revisions (`jj rebase`) |
| `jundo` | Undo the last Jujutsu operation (`jj undo`) |
| `jup` | Fetch from Git remotes in Jujutsu (`jj git fetch`) |
| `jtug` | Advance closest ancestor bookmark to `@-` |
| `jpush` | Push tracked Jujutsu bookmarks to Git remote (`jj git push`) |
| `jws` | Manage Jujutsu workspaces (`jj workspace`) |
| `jsync` | Fetch remotes and rebase current Jujutsu stack onto `trunk()` |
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

## Developer toolchains and modern CLI suite

Runtimes, language servers, and CLI tools installed in user-space via [Mise](https://mise.jdx.dev/) (`.mise.toml`):

| Tool | Command or shortcut | Role and theme integration |
| :--- | :--- | :--- |
| `java` | `java`, `javac` | LTS Java runtime and compiler (`java = "lts"`, targeting Java 21 and 25 LTS) |
| `maven` | `mvn <goal>` | Apache Maven build automation and dependency manager for Java projects |
| `node` | `node`, `npm`, `npx` | LTS Node.js JavaScript and TypeScript runtime (`node = "lts"`) |
| `npm:typescript` | `tsc`, `tsserver` | TypeScript 6 compiler and `tsserver.js` runtime engine backing `ts_ls` in Neovim |
| `npm:typescript-language-server` | `typescript-language-server` | TypeScript and JavaScript language server (`ts_ls`) with automatic workspace resolution |
| `npm:pyright` | `pyright`, `pyright-langserver` | Static type checker and language server (`pyright`) for Python |
| `npm:bash-language-server` | `bash-language-server` | Language server (`bashls`) for Bash and POSIX shell scripts with `shellcheck` diagnostics |
| `npm:yaml-language-server` | `yaml-language-server` | Language server (`yamlls`) for YAML configuration and workflow files |
| `npm:vscode-langservers-extracted` | `vscode-json-language-server` | Language server suite (`jsonls`) for JSON and JSONC configuration documents |
| `go` | `go <cmd>` | Stable Go toolchain with XDG-compliant `GOPATH` and `GOCACHE` |
| `python` | `python3`, `pip` | Stable Python runtime and package tooling |
| `rust` | `cargo`, `rustc`, `rustup` | Stable Rust compiler and Cargo build toolchain |
| `elan` | `elan`, `lean`, `lake`, `leanc` | Lean 4 theorem prover and functional programming toolchain manager (`ELAN_HOME`) |
| `terraform` | `terraform`, `tf` | Infrastructure-as-code CLI with Zsh and Bash tab completion |
| `neovim` | `nvim`, `vi`, `vim`, `v` | Modern Lua editor (`neovim = "latest"`) with language intelligence and Solarized Dark theme |
| `tree-sitter` | `tree-sitter <cmd>` | Parser generator CLI required for Neovim syntax grammar compilation |
| `bat` | `bat <file>`, `b <file>` | TrueColor syntax-highlighting pager with 37 custom syntaxes (`cat` remains pure coreutils) |
| `delta` | `jj diff`, `git diff`, `git show` | TrueColor diff pager with word-level highlights, line numbers, and subtle Solarized tints |
| `jj` | `jj`, `jst`, `jl`, `jd`, `jsync` | Default Git-compatible version control CLI with colocated repos, themed `config.toml`, and `delta` diffs |
| `dust` | `ds` | Graphical proportional disk space visualizer (Rust `du -sh` alternative) |
| `tealdeer` | `tldr <cmd>` | Fast offline cheatsheet viewer with Solarized Dark TrueColor styling |
| `glow` | `glow <file>` | Terminal Markdown reader and renderer |
| `zoxide` | `z <dir>`, `zi` | Frecency directory jumper with destination path echo and interactive `eza` previews |
| `fzf` | `Ctrl+R`, `Ctrl+T` | Fuzzy finder powering command history, file navigation, and workspace pickers |
| `ripgrep` | `rg <pattern>` | Recursive regular expression search powering `fzf` file discovery and editor live grep |
| `fd` | `fd <query>`, `fs` | Fast file and directory tree search |
| `eza` | `e`, `el`, `et` | Modern `ls` replacement with Nerd Font icons, Git status, and directory tree views |
| `sd` | `sd 'find' 'replace' <file>` | Intuitive regular expression find-and-replace CLI (escaping-free `sed` alternative) |
| `jq` | `jq <filter>` | CLI JSON processor with calibrated Solarized Dark syntax colors |
| `yq` | `yq <filter>` | Portable processor for YAML, JSON, XML, CSV, and Java Properties files |
| `btop` | `btop` | System resource monitor with custom TrueColor Solarized Dark gradients and Vim keys |
| `gh` | `gh <cmd>` | Official GitHub CLI for pull requests, issues, and workflow inspection |
| `mise` | `mise <cmd>` | Polyglot runtime manager for all language toolchains and CLI utilities declared in `.mise.toml` |
| `shellcheck` | `shellcheck <script>` | Static analysis linter for POSIX and Bash shell scripts |

## Standalone utilities

Executable utilities symlinked into `~/.local/bin/` (all accept `-h` or `--help`):

| Script | Key options and arguments | Description |
| :--- | :--- | :--- |
| `gen-passwd` | `-u`, `-l`, `-n`, `-s`, `-h, --help`, `[length]` | Generate random passwords with configurable length (default `16`) and character sets (uppercase, lowercase, digits, and symbols) |
| `gnome-terminal-solarized` | `--theme <name>`, `--dry-run`, `-h, --help` | Provision or preview the active TrueColor theme profile in GNOME Terminal |
| `ide` | `--2pane`, `--agent <cli>`, `-d, --detach`, `list [--plain \| --json]`, `switch, -s [name]`, `new, -n [name]`, `dir, -o [query]`, `agent [<cli>\|restart] [name]`, `next [name]`, `cd [dir\|--reset]`, `refresh [name]`, `quit [-f \| --force] [name...]`, `open [-p \| --preview] <file>[:line] [name]`, `send (--stdin \| --ref <path> \| --text <str>) [--no-focus \| --switch] [name]`, `state <state> [-m \| --message <str>] [name]`, `ack [name...]`, `pr [name]`, `keys`, `monitor`, `vcs <summary\|pr-url\|pr-badge\|stale> [dir]`, `-h, --help`, `[dir\|name]` | Launch and manage multi-session Tmux, Neovim, and AI Agent (`agy`, `claude`, `codex`) workspaces, session switching, Git forge metadata, notifications, and context dispatch |
| `macos-terminal-solarized` | `--theme <name>`, `--dry-run`, `-h, --help` | Provision or preview the active TrueColor theme profile in macOS `Terminal.app` |
| `repeat-until-success` | `-n <attempts>`, `-s, -d <seconds>`, `-t`, `-h, --help`, `<command> [args...]` | Retry a command up to `N` attempts (default `10`) with a configurable delay in seconds (default `30`) |
| `sum` | `-d <delim>`, `-k <col>`, `-H`, `-a`, `-s`, `-f <fmt>`, `-t`, `-h, --help`, `[numbers... \| files...]` | Sum numbers from stdin, files, or arguments with support for CSV columns, human byte units, averages, and summary statistics |
| `theme` | `-l, --list`, `--plain`, `-c, --current`, `-s, --set <name>`, `--holiday`, `-p, --preview [name]`, `--env [name]`, `--create <name> [--from <base>] [-f, --force]`, `--path`, `--no-live`, `-n, --dry-run [name]`, `-h, --help`, `[name]` | Switch, preview, or scaffold color themes across terminal emulators, editors, Tmux, prompts, and CLI viewers |
| `update-system` | `--all`, `--system-only`, `--skip <target,...>`, `--macos-system`, `--os <distro>`, `-i, --interactive`, `-n, --dry-run`, `-h, --help` | Cross-platform system package and toolchain updater (APT, DNF, Homebrew, Pacman, Snap, Flatpak, and Mise; set `HOME_SETTINGS_UPDATE_LOCK=1` to upgrade when `mise.lock` symlinks to the repo) |
