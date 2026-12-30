# IDE workspace, multiplexer, and portable shell architecture

This specification defines the runtime mechanics of `bin/ide` (`cmd/ide/` and `internal/`), `dotfiles/.tmux.conf`,
`dotfiles/.config/nvim/lua/solarized/`, and portable Zsh and Bash integration.

## Single-window geometry and pane lifecycle

All visible IDE panes live inside a single `tmux` window named `ide` (`allow-rename off`) without hidden `_swap`
windows:

- **Default and compact layouts**: Launches a 3-pane inverted-T layout by default (50% by 75% AI top-left, 50% by 75%
  Editor top-right, 100% by 25% Shell bottom) or a 2-pane side-by-side layout (`--2pane`).
- **Four-layer keybinding isolation**:
  - Separate shortcuts cleanly across four layers: `Layer 1` app-local `Ctrl` bindings, `Layer 2` workspace `Alt`
    navigation, `Layer 3` Neovim `Space` leader commands, and `Layer 4` clickable links, jumplist, and clipboard.
  - Never bind `bind -n C-h/j/k/l` in `dotfiles/.tmux.conf` or map `<C-h/j/k/l>` in Neovim terminal mode (`"t"`). This
    preserves `Ctrl+L` (clear), `Ctrl+J` (newline), `Ctrl+K` (cut line), and `Ctrl+H` (backspace) in shells and AI CLIs.
  - Keep `Alt+s`, `Alt+m`, and `Alt+Arrow` unbound in Tmux root tables so AI CLI shortcuts (`agy` `swarm.board`,
    `prompt.submit_alternate`) and shell word jumps pass straight through.
  - Keep `<C-h/j/k/l>` internal to Neovim splits (`internal_split_nav`). Use `Alt+h/j/k/l` (`M-h/j/k/l`) for universal
    2D focus across Neovim (`n/i/v/t`), Vim (`n/v/i`), and Tmux.
  - Use `Alt+Shift+H/J/K/L` (`ide _internal swap left|down|up|right`) for directional swapping, `Prefix + b`
    (`set-option status`) for top-bar toggling, and `Alt+Shift+Left/Down/Up/Right` (`Prefix + H/J/K/L`) or
    `MouseDrag1Border` (`resize-pane -M`) for resizing.
- **Bounce-back focus**: Records `@ide_last_pane_id` alongside `@ide_last_non_ai` so `Alt+a`, `Alt+e`, and `Alt+t`
  bounce back cleanly, including to ad-hoc `Prefix + |` and `Prefix + -` splits. Focus switches (`ide _internal toggle`
  and `ide _internal show`) never re-layout or resize visible panes.
- **Non-destructive parking and AI recovery**:
  - Park and restore panes via `_ide_park_<role>` (`Alt+Shift+A`, `Alt+Shift+E`, `Alt+Shift+T`,
    `ide _internal park ai|editor|term`), preserving custom pane dimensions.
  - Track `@ide_*_parked` in `@ide_tab_*` (`#[range=user|tab_*]` bounded in `ide _internal status-click`), handle `fleet`
    and `tab_*` status ranges on `MouseDown1Status`, `DoubleClick1Status`, and `TripleClick1Status`, and keep
    `unbind -n WheelUpStatus` and `unbind -n WheelDownStatus` so wheel overscroll never cycles into `_ide_park_*`.
  - Never stop or respawn the AI pane on `icd` or `ide cd`. Live AI CLI switching and recovery run explicitly through
    `ide agent [<cli>|restart]`.

## Exact session targeting and single-server Neovim RPC

`bin/ide` uses exact session targets and single-server RPC sockets so multi-session fleets never collide:

- **Exact session resolution** (`tmux`): Never allow `tmux` to guess or prefix-match a session. Automated Tmux bindings
  pass unquoted `#{q:...}` arguments inside brace `{ ... }` command blocks, and Editor calls route through `ide_job()`
  in `lua/solarized/ide.lua` (appending `$IDE_SESSION`). Interactive auto-detection resolves `$TMUX_PANE` (or `$TMUX`),
  verifies the server process ID matches `#{pid}`, and accepts only `ide`-managed sessions (`@ide_session`,
  `@ide_socket`, `@ide_main_win`).
- **Exact target prefixes** (`-t`): Pass `-t "=NAME"` to session-scoped commands (`has-session`, `kill-session`,
  `attach-session`, `switch-client`, `list-windows`, `show-environment`, and `set-environment`). Pass `-t "=NAME:"` to
  window or pane commands (`show-options`, `set-option`, `display-message`, and `list-panes`).
- **Editor RPC socket ownership**: Bind `@ide_socket` (`$XDG_RUNTIME_DIR/nvim-ide-<session>.sock`) strictly inside
  `@ide_editor_pane` (`@ide_role=editor`). `v()` `--listen`, `SolarizedIdeSocket` (`VimEnter`), and ephemeral
  `nvim.<pid>.*` recovery in `internal/nvimrpc/` never claim `@ide_socket` from `Shell`, `AI`, `:terminal`, or
  `:!` subshell editors.
- **Workspace shutdown**: Close the Editor via stdlib `AF_UNIX` MsgPack-RPC `nvim_input` (`<C-\><C-n><Cmd>qall!<CR>`,
  with `--remote-send` fallback), and run Lua RPC helpers through structured `nvim_exec_lua` (`ExecLuaWithFallback`).
  Never remap native `:q`, `:wq`, `:qa`, or `:wqa`. Close workspaces via `:Q`, `:Quit`, `Space q`, or `Alt+q` in the
  UI, and `quit`, `qide`, or `idek` in the shell.
- **Stale working directory and filesystem mount recovery**: Never scrape AI transcripts or run polling timers. Use
  `opt.autoread = true` and `SolarizedAutoRead` (`BufReadPre`, `FileType`, `FocusGained`, `BufEnter`, `CursorHold`, and
  `CursorHoldI`) to re-bind stale working directories to `PWD`, `IDE_WORKDIR`, or `IDE_INITIAL_ROOT` before
  `silent! checktime`. Wrap `vim.fs.abspath` to self-heal when `uv.cwd()` is `nil`, and heal remote Editor CWDs over RPC
  in `bin/ide` and `v()` (`NormalizePaneCWD`). Configure `SolarizedMarkdownReadability` (`wrap`, `linebreak`,
  `breakindent`, `scrolloff = 0`, and count-aware `j` and `k`) alongside global `opt.scrolloff = 4`.
- **Test and benchmark server isolation**: Whenever tests or subshells pass `TMUX_TMPDIR` to `tmux` or `bin/ide`, clear
  `TMUX=""`, `TMUX_PANE=""`, and `NVIM_IDE_SOCKET=""` alongside an isolated `XDG_RUNTIME_DIR` (enforced in
  `tests/test-helper.sh` and `tests/run.sh`). Setup modules must never hot-reload live `tmux` or `nvim-ide-*.sock`
  servers.

## Multi-session switcher, AI lifecycle state machine, and zero-polling status bar

Fleet switching, context dispatch, and lifecycle tracking run on event-driven hooks and pure-C Tmux formats without
shell polling:

- **Workspace switcher and launchers** (`Alt+w`, `Space s`, `Prefix + w`, `Prefix + s`, `ide -s`, or `ide switch`):
  - **Empty-fleet and non-TTY behavior**: Opens the existing-directory picker (`Alt+o` or `ide dir` with `Open IDE >`
    across `zoxide`, `ide_workspace_dirs`, `$IDE_WORKSPACE_DIRS`, `$IDE_WORKSPACE_PARENT`, and `$HOME` with
    `ide _internal dir-preview`) when zero sessions exist in a TTY. Prints `No active IDE sessions.` when
    non-interactive or when `fzf` is absent, while `ide list --json` prints structured fleet JSON.
  - **New workspace creation**: `Alt+n` (`ide -n` or `ide new [name]`) provisions directories via `ide_create_workspace`
    in `links.sh`, `jj workspace add` when `IDE_NEW_SOURCE_DIR` lies inside a Jujutsu repository, or `mkdir` under
    `${IDE_WORKSPACE_PARENT:-$HOME}` and flips cleanly with `Alt+o`.
  - **Responsive preview streaming**: At `90` columns or wider (`SideBySideMinCols = 90`, stacking vertically on
    `80×24` per [.agents/rules/monospace-tui.md](../.agents/rules/monospace-tui.md)), the left pane streams `CSI 2 J`
    metadata cards (`ide _internal session-preview`, live only while `WORKING` and refreshed on `F12` events). The right
    pane streams the highlighted AI viewport (`<session> · <agent> · <STATE> [PREVIEW]`) with zero `swap-pane` or
    `SIGWINCH`.
  - **Lazy live docking and batch triage**: Focusing the right pane via `Alt+l`, `Alt+a`, or mouse click lazily docks
    (`[LIVE]`) the live `@ide_ai_pane` via `swap-pane -d` under `flock`. Docking preserves geometry, `copy-mode`
    `scroll_position` (including `Alt+u`), and zoomed Editor `winsaveview()`, undocking cleanly on `Alt+h` or `Alt+w`.
    Switcher bindings in `internal/keymap/keymap.go` govern `Tab`, `Ctrl+y`, `Ctrl+o`, `Alt+r`, `Alt+n`, and `Alt+o`
    alongside `F1`, `F5`, and `Ctrl+x` (which surfaces `@ide_quit_err` inline).
  - **Urgency queue**: `Alt+Shift+W` (`Prefix + W` or `Prefix + S`, `ide next`) jumps to the oldest `ATTN` blocker
    before unacknowledged `DONE` sessions in first-in, first-out order.
- **Context dispatch** (`ide send`): Visual `Space a` or `Space A` (`--no-focus`) and normal `Space il`, `Space if`,
  `Space ia` (`--no-focus`), or `Space id` stage Editor context into the AI prompt. Cross-session `:IdeSend[!] [session]`
  and `a` in Tmux `copy-mode-vi` (`Alt+u` or `Prefix + v`) use the same pipeline. Dispatch writes dedicated
  `_ide_send_<pid>` buffers without `-w` or auto-`Enter`, strips bracketed-paste escapes, and refuses bare idle shells.
- **Deterministic hook-only AI state and keybindings**:
  - Never use `tmux` `#(...)` polling, `/proc` or `ps` sampling, `capture-pane` regular expression scraping, or bell
    heuristics.
  - Lifecycle transitions run exclusively via `ide state <running|approval|quota|done|idle> [-m|--message <text>]`.
    `setup/modules/75-ai-hooks.sh` (backed by `libexec/ai_hooks_lib/`) uses per-target `flock` locks, single pre-mutation `.bak` backups, full TOML lexical
    scanning with `tomllib` validation, and stdin-draining hooks outside `tmux` to merge into
    `~/.gemini/config/hooks.json` (`agy`), `~/.claude/settings.json` (`claude`), and `~/.codex/config.toml` (`codex`)
    alongside `alt+g` keybinding overrides without symlinking mutable user configs.
  - **Payload parsing and filtering**: `ide state` drains non-TTY `stdin` across all five `agy` hook events while
    retaining the tail of oversized payloads, parses optional `{...}` JSON, and records `@ide_ai_msg` and
    `@ide_ai_state_ts`.
    - It ignores `idle_prompt` reminders, child or battle-mode conversations, non-foreground background sessions lacking
      an active `presence/<conversationId>.lock`, and hook payloads emitted from non-AI panes.
    - On `done`, it keeps `running` when `fullyIdle` is `false`, maps quota-exhaustion errors to `quota`, and downgrades
      `agy` `USER_CANCELED` stops to `idle`.
    - Completion triggers fast `AF_UNIX` MsgPack-RPC `_G.hs_on_ai_done()` (`checktime`, optional `gitsigns` and open
      `mini.files` refresh, skipped under `IDE_SKIP_CHECKTIME=1`) and stamps
      `${XDG_CACHE_HOME:-$HOME/.cache}/git-pr-prompt/*.state` timestamps to `0` while clearing `.lock` so PR badges stay
      visible yet revalidate on the next prompt. Transitions into `running` and `done` also run `vcs.SnapshotJJ` to
      snapshot Jujutsu working copies so each agent turn is reversible via `jj undo`.
  - `SessionHasFocusedClient()` and `:focus:title` mark unfocused `done` turns with `@ide_ai_attn=1` while keeping
    foreground turns at `@ide_ai_attn=0`, firing edge-triggered `ide_notify` and `IDE_NOTIFY` banners.
  - Pure-C `if-shell -F` hooks trigger `~/.local/bin/ide _internal ack-hook` on `pane-focus-in`,
    `client-session-changed`, and `client-focus-in`, guarded by `PaneHasChildProcs` so an exited CLI reports `SHELL`
    and clears stale `@ide_ai_*` options.
- **Zero-fork C format status chrome**: Top bar and outer window titles (`[!] #{@ide_attn_summary}`) rely exclusively
  on native `tmux` format variables (`#{scroll_position}/#{history_size}`, `#{pane_synchronized}`, and `#h`). They pair
  with event-driven options (`@ide_tab_*`, `tab_zoom`, `@ide_attn_summary`, `@ide_fleet_*`, and `@ide_workdir`). Layout
  tiers scale across `client_width >= 120` (full key hints), `95` to `119` (compact right shelf), and `< 95` (`80×24`
  compact tabs and `[A]`, `[E]`, `[T]` parked badges). Never spawn `tmux set-option` from Neovim edit autocmds or
  duplicate bottom prompt segments in the top header.

## Links, inline images, clipboard, and portable shell parity

Clipboard routing, hyperlink resolution, image rendering, and fallback shell prompts work cleanly across local and SSH
sessions:

- **SSH-safe clipboard and OSC 52**: Never probe `/tmp/.X11-unix/X0` or `wayland-0` when `SSH_CONNECTION`, `SSH_TTY`,
  or `SSH_CLIENT` exists, and never override `vim.g.clipboard` (rely on `opt.clipboard = "unnamedplus"`).
  `dotfiles/.tmux.conf` uses `copy-pipe-no-clear` on mouse selection and forwards `Alt+v` directly to Neovim
  (`@ide_is_editor`) and local `agy` panes (`@ide_is_local_agy`, preserving media paste) while filtering Wayland
  `wl-paste` to text media types elsewhere.
- **OSC 8 hyperlinks and jumplist marks**: `dotfiles/.tmux.conf` resets `set -g terminal-features ""`, enables
  `terminal-features '*:hyperlinks'` with `FORCE_HYPERLINK=1`, pins `MouseDown1Pane` to
  `select-pane -t = \; send-keys -M`, and routes `Ctrl+Click` and `Alt+Click` (`RecoverSplitOSC8Href` in
  `internal/links/links.go`, invoking `ide _internal open-link` with explicit `--href`, `--word`, `--cwd`, and
  `--session` flags) to Neovim or the browser. Link jumps record one mark (`normal! m'`) before `keepjumps` edits so
  `Mouse4` or `Mouse5` (`<X1Mouse>`, `<X2Mouse>`, `Ctrl+O`, `Ctrl+I`) return in one step.
- **Tree-sitter Markdown navigation, LSP provisioning, and capability-gated images**:
  - `lua/solarized/lsp.lua` pairs `.mise.toml` language servers (Python, TypeScript and JavaScript, Bash, YAML, JSON,
    and Lean 4 `leanls`) with `mason.nvim` and `nvim-lspconfig` servers (C and C++, Rust, Go, Lua, Terraform, and Java
    `nvim-jdtls`). `ftplugin/java.lua` isolates Eclipse JDTLS caches per root hash (`<project>-<sha256>`) and skips
    Bazel-only workspaces (`WORKSPACE`, `WORKSPACE.bazel`, or `MODULE.bazel` without Maven or Gradle builds).
  - `setup/modules/50-nvim.sh` reconciles pinned `nvim-treesitter` `main` revisions from `lazy-lock.json`.
    `lua/solarized/links.lua` traverses the Tree-sitter AST (`inline_link`, `image`, `uri_autolink`, and
    `(atx_heading (inline) @h)`) rather than screen columns.
  - `lua/solarized/images.lua` configures `snacks.image` (using `ImageMagick`) with non-image modules off,
    `doc = { inline = true, float = false }`, `math = { enabled = false }`, and `SNACKS_TMUX=false` outside `tmux`.
    Inside `tmux`, `client-attached` and `client-detached` hooks run `ide _internal refresh-images` (with standalone
    `nvim --headless` fallback) for `=session`-scoped `#{client_termtype}` and SSH `remote` detection. Rendering clamps
    to `win_width - textoff` and falls back silently without Kitty Graphics `U=1` placeholders.
- **Daemon-free prompts and portable shell parity** (`.vimrc`, `.zshenv-addendum`, and `.bashrc-addendum`):
  - Keep `POWERLEVEL9K_DISABLE_GITSTATUS=true` in `.p10k.zsh` and `setopt NO_FLOW_CONTROL` in Zsh so `Ctrl+s` works
    cleanly. Both Zsh (`_p9k_solarized_prompt_vcs`) and Bash (`_solarized_bash_prompt`), alongside `ide vcs`, detect
    `.jj` workspaces first (resolving `.jj/repo` and `store/git_target` for bookmarks, change IDs, workspace names, and
    PR badges, with read-only `--ignore-working-copy` fallback) and fall back to single-fork
    `git --no-optional-locks status --porcelain=v2 --branch` across standard, SHA-256, and `reftable` repos. Jujutsu
    repositories render a change-first prompt with the crow glyph (``, configurable via `POWERLEVEL9K_VCS_JJ_ICON`),
    exact current workspace prefix, uniform state-colored change ID, nearest local or remote ancestor bookmark with
    `⇡N` distance (omitting an empty undescribed `@`), `×` conflict and `⇔` divergent cues, and `!N` plus `?` undescribed cues; recognized forge icons
    (``, ``, ``) precede the crow when a remote matches, local-only repositories render crow-only, and `TERM=linux`
    falls back to ASCII `jj ` and `+N` markers. Git repositories read `.git/config` for forge icons (``, ``, ``,
    ``), and both VCS modes render async OSC 8 `<branch>@<N>` links from
    `${XDG_CACHE_HOME:-$HOME/.cache}/git-pr-prompt/*.state`.
  - For non-interactive Zsh, `dotfiles/.zshenv-addendum` exports XDG `GOPATH`, `GOCACHE`, and `ELAN_HOME` defaults
    without interactive UI variables. Inside `emulate -L zsh`, it splices missing toolchain directories ahead of the
    first standard OS directory (or appends when none appear) to preserve caller `PATH` overrides and `mise activate`
    precedence.
  - `dotfiles/.vimrc` stays a single self-contained file. `dotfiles/.bashrc-addendum` paired with
    `dotfiles/.config/shell/` stays zero-dependency (no Python or Zsh), providing `_hs_bash_history_widget` as an inline
    `Ctrl+r` fallback without `fzf` and degrading cleanly when sourced alone.
