# IDE and AI workspace guide

`ide` opens a self-contained project workspace with an AI coding assistant, a Neovim code editor, and an interactive
shell inside a single terminal window. Every shortcut mentioned below is also indexed in
[IDE workspace keybindings and navigation](reference.md#ide-workspace-keybindings-and-navigation).

## Launch and arrange a workspace

Run `ide` inside any folder, or pass a path, active session name, or custom project shorthand (`ide [dir|name]`):

- **Choose a layout**: `ide` (or `ide3`) opens the default 3-pane layout with the AI assistant top-left, editor
  top-right, and shell along the bottom. Run `ide2` (or `ide --2pane`) for a 2-pane AI and editor split.
- **Choose an AI CLI**: Select `agy`, `claude`, or `codex` per launch via `ide --agent <cli>`, switch in place via
  `ide agent <cli>` (or `ide agent restart`), or set a default in `$IDE_AI_CLI`.
- **Start in the background or create folders**: Pass `-d` or `--detach` to start a workspace without attaching. Run
  `ide -n [name]` (`ide new`) to create a new project folder (or a sibling `jj` workspace when launched inside a
  Jujutsu repository), or `ide -o [query]` (`ide dir`) to pick an existing one.
- **Use the top status bar**: Click the left session badge to switch workspaces, left-click `AI`, `Editor`, or `Shell`
  to focus or unzoom a pane, or right-click for the workspace menu. When unfocused, the `AI` badge tints Orange while
  waiting for approval, Green on completion, Yellow on quota limits, and Cyan while running. Outer window titles prepend
  `[!] <summary>` whenever a workspace needs attention.

Adjust panes at any time without losing running processes or custom dimensions:

- **Hide and restore panes**: Park the AI assistant (`Alt+Shift+A`), editor (`Alt+Shift+E`), or shell (`Alt+Shift+T`)
  out of the way and press the same chord again to restore it.
- **Swap, split, zoom, and resize**: Swap panes directionally with `Alt+Shift+H/J/K/L`, split a pane horizontally or
  vertically with `Prefix + |` or `Prefix + -`, and toggle full-window zoom with `Alt+z`. Drag pane borders with your
  mouse or press `Alt+Shift+Left/Down/Up/Right` (`Prefix + H/J/K/L`) to resize.
- **Monitor, refresh, and hide chrome**: Open the floating system monitor (`btop`, `htop`, or `top`) with
  `Alt+Shift+M` or `Prefix + m`. Reload workspace themes and settings with `Prefix + r` (`ide refresh`), or toggle the
  top status bar with `Prefix + b`.
- **Quit safely**: Standard editor commands (`:q`, `:wq`, `:qa`, `:wqa`) close only editor windows and buffers. Quit an
  entire workspace safely after checking for unsaved files with `Alt+q`, `Space q`, `:Q`, `:Quit`, `quit`, `qide`, or
  `ide quit`. Force-close immediately with `Alt+Shift+Q`, `:Q!`, `idek`, or `ide quit --force`.

## Switch across multiple projects

When you run several `ide` workspaces at once, the workspace switcher lets you monitor and answer every AI agent from
one popup:

- **Open the project switcher**: Press `Alt+w`, `Space s`, `Prefix + w`, or `Prefix + s` (or run `ide -s` or
  `ide switch`). Sessions sort automatically by urgency: `ATTN` approval blockers first, then unacknowledged `DONE`
  completions, `WORKING` and `QUOTA`, `IDLE`, and bare `SHELL`.
- **Preview and interact live**: On terminals 90 columns or wider, the left pane lists sessions and metadata, while the
  right pane streams a live preview of the highlighted AI terminal (stacking vertically on smaller `80×24` screens).
  Press `Alt+l`, `Alt+a`, or click the right pane to type directly into that AI session, then press `Alt+h` or `Alt+a`
  to return to the list.
- **Jump straight to a pane or action**: Press `Enter` to switch sessions, or press `Ctrl+a`, `Ctrl+e`, or `Ctrl+t` to
  jump into the target AI, editor, or shell pane (`Alt+e` and `Alt+t` also jump out when docked). Select multiple
  sessions with `Tab` to acknowledge them together (`Ctrl+y` / `ide ack`) or quit them safely (`Ctrl+x`). Press
  `Ctrl+o` (`ide pr`) to open the branch pull request, `Alt+r` to switch or restart the AI CLI, `Ctrl+r` or `F5` to
  reload, `F1` or `Alt+?` for help, and `Alt+w` to close.
- **Create, browse, and triage queues**: Press `Alt+n` (`Space n`) to create a new project (`Tab` cycles agents and
  `Alt+2` toggles layout), or press `Alt+o` (`Space o`) to browse existing project directories (`Escape` returns to the
  session list). From any workspace, press `Alt+Shift+W`, `Prefix + W`, or `Prefix + S` (`ide next`) to jump straight
  to the oldest waiting AI agent.
- **Notifications and terminal compatibility**: Set `IDE_NOTIFY=1` for desktop banners whenever an unfocused agent
  needs approval or finishes (`IDE_NOTIFY=always` notifies on every attention transition). Set `IDE_NERD_FONTS=0` to
  hide Nerd Font icons on plain terminals, or run `ide list` (`--plain` or `--json`) to inspect active workspaces.

## Edit, explore, and send code to AI

Neovim is pre-configured with a side-by-side file explorer, fuzzy search, language intelligence, Markdown preview, and
direct AI context shortcuts:

- **Browse files and search**:
  - Open the column file explorer at the current file's folder with `Space e` or at the project root with `Space E`.
    Move with `h/j/k/l` or arrow keys, press `Enter` or double-click to open, `=` to save file renames or deletions,
    `g?` for help, and `q` to close.
  - Fuzzy-find project files with `Space ff`, search file contents with `Space fg`, switch open buffers with `Space fb`,
    and review modified Jujutsu or Git files with `Space gs`.
- **Navigate code and refactor**:
  - Jump to a symbol definition (`gd`), list references (`gr`), inspect hover docs (`K`), rename symbols (`Space rn`),
    run quick-fix code actions (`Space ca`), and read line diagnostics (`Space d`).
  - In Java projects, organize imports (`Space jo`) and extract variables (`Space jv`), constants (`Space jc`), or
    methods (`Space jm`).
- **Everyday editor helpers**: Save with `Space w`, clear search highlights with `Space h`, toggle formatted Markdown
  with `Space m`, cycle open buffers with `H` and `L`, and jump between the first non-blank character and column 1 with
  `Home`. Sync your editor and shell folder with `Space cd` (`:IdeCd` or shell `icd`), and open files from the shell
  into the editor pane with `v [+line] <file>` (`v -R` or `v -O` open locally).
- **Send code, diagnostics, and terminal output to AI**:
  - In visual mode, `Space a` sends a `@file#L1-L2` reference to the AI pane and focuses it, while `Space A` stages the
    selection without leaving the editor.
  - In normal mode, send the current line (`Space il`), whole file (`Space if`), background whole file (`Space ia`), or
    buffer diagnostics (`Space id`). Use `:IdeSend [session]` (or `:IdeSend!` to switch focus) to send context to
    another workspace.
  - Enter terminal scrollback with `Alt+u` or `Prefix + v`, highlight output, and press `a` to send it to the AI
    prompt without overwriting your clipboard.
- **Click links and share the clipboard**:
  - `Ctrl+Click` or `Alt+Click` URLs or prompt pull request badges in the shell or AI pane to open them in your browser
    (or copy over SSH). Click file paths, compiler errors (`file:line:col`), or Markdown links to open the file and line
    in the editor.
  - Inside the editor, `Ctrl+Click`, `Alt+Click`, `gx`, and Markdown `gd` or `Enter` follow links, images, and heading
    anchors. Jump back or forward in one step with `Mouse4`, `Mouse5`, `Ctrl+O`, or `Ctrl+I`.
  - Highlighting text with the mouse copies automatically locally and over SSH. Press `Alt+c` to copy and clear
    (`Escape` clears), and press `Alt+v` to paste.

## Keyboard ergonomics at a glance

Shortcuts follow three predictable modifier groups so apps and workspace controls stay out of each other's way:

- **App-local shortcuts** (`Ctrl`): Standard shell shortcuts (clear screen, cut line, backspace) and AI CLI shortcuts
  pass through untouched. Inside Neovim, `Ctrl+h/j/k/l` navigate editor splits and `Ctrl+j/k` move through search
  results.
- **Workspace navigation** (`Alt`): `Alt+h/j/k/l` move across splits and panes from any mode, while `Alt+a` (or normal
  `Space a`), `Alt+e`, and `Alt+t` (or normal `Space t`) jump to panes and bounce back. Press `Alt+?`, `Space ?`, or
  `Prefix + ?` to open the interactive cheatsheet. `Alt+s`, `Alt+m`, and `Alt+Arrow` stay free for AI CLIs and shells,
  while `Alt+g` (`alt+g`) jumps to waiting subagents in `agy` or toggles extended thinking in `claude`.
- **Editor commands** (`Space`): All file explorer, search, refactoring, Markdown, and AI context shortcuts live under
  the `Space` leader key inside Neovim.

For full keybinding tables and CLI syntax, see [docs/reference.md](reference.md). For internal Tmux, Neovim RPC, and
AI hook architecture, see [docs/ide-architecture.md](ide-architecture.md).
