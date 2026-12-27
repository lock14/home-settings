---
trigger: glob
description: Enforce native home-settings Monospace TUI layout, focus, border, color, and keyboard rules for IDE and theme surfaces.
globs: "bin/ide, cmd/ide/**/*.go, internal/**/*.go, libexec/theme_lib/{generators,preview}.py, dotfiles/.tmux.conf, dotfiles/.config/nvim/lua/solarized/{ide,plugins}.lua"
---

# Monospace TUI design standard and project rules

Apply this self-contained specification whenever designing, refactoring, or reviewing terminal UI surfaces across
`bin/ide`, `cmd/ide/`, `internal/`, `libexec/theme_lib/{generators,preview}.py`, `dotfiles/.tmux.conf`, and
`dotfiles/.config/nvim/lua/solarized/{ide,plugins}.lua`.

## Screen and workflow archetypes

- **Workspace multiplexer shell** (`dotfiles/.tmux.conf` and `internal/layout/`): 1-row top operational cockpit
  (`status-position top`) with `▸` role pills for `AI`, `Editor`, and `Shell`, inline `PREFIX` and `COPY` hints, and
  clickable fleet counters. Non-overlapping panes frame the workspace in 3-pane inverted-T (default) or 2-pane
  side-by-side (`--2pane`) geometry.
- **Multi-session workspace switcher** (`ide -s` or `ide switch` across `internal/switcher/`, `internal/sessions/`,
  `internal/preview/`, and `internal/dock/`): Fuzzy finder paired with a responsive master-detail split:
  - At `90` columns or wider (`SideBySideMinCols = 90`), the left pane renders the urgency-ordered `fzf` list and
    metadata card while the right pane streams a read-only ANSI viewport (`[PREVIEW]`) with zero `swap-pane` or
    `SIGWINCH`.
  - Focusing the right pane (`Alt+l`, `Alt+a`, or mouse click) lazily docks the live `@ide_ai_pane` (`[LIVE]`);
    `Alt+h` undocks back to the list.
  - `Alt+n` (`ide new`) opens the `New IDE >` creation card (`Tab` agent cycle and `Alt+2` layout toggle), `Alt+o`
    (`ide dir`) opens `Open IDE >` with responsive directory and version control previews, and `Alt+r` (`ide agent`)
    switches or restarts the AI CLI.
- **Keybinding cheatsheet and fleet status table** (`ide keys` in `internal/keys/` and `ide list` in
  `internal/fleet/`): Contextual two-column modal (`Alt+?`, `Space ?`, `Prefix + ?`, or `F1`) at `108×34`
  (`<= 104×30` inner) with an `80×24` (`<= 76×22`) compact fallback. `ide list` renders an aligned table pairing
  status colors with non-color markers (`▸` active, `󰂚` or `!` attention, and `[unsaved]` dirty guard).

## Borders, titles, and elevation

- **Calm single-line workspace borders**: Main `ide` splits and two-pane `ai-sw-*` switcher splits unify
  `pane-border-style`, `pane-active-border-style`, and Neovim `WinSeparator` in calm single-line `BASE01` to prevent
  two-tone border seams (`AGENTS.md` Pillar I).
- **Rounded overlay frames**: Interactive `tmux` `display-popup` modals (`popup-border-lines rounded`) and `fzf`
  pickers (`--border=rounded` in `BASE01`) use rounded `╭╮╰╯` corners to separate transient overlays from rectilinear
  workspace splits.
- **Left-aligned switcher titles**: `pane-border-format` in `internal/switcher/session.go` left-aligns titles in the
  top border (`▸ Sessions` on the left; `[PREVIEW]` versus `▸ ... [LIVE]` on the right).
- **No drop shadows or scrims**: Omit character-cell drop shadows and never mutate background pane buffers to simulate
  `SGR 2` dimming behind `tmux` popups.

## Responsive breakpoints and width-fitted footers

- **90-column side-by-side breakpoint**: `SideBySideMinCols = 90` in `internal/switcher/switcher.go` and
  `run_fzf_picker` in `libexec/theme_lib/preview.py` stack previews vertically below `90` columns (`down:50%:wrap:noinfo`
  for `ide switch` and `down:58%:nowrap:noinfo` for `bin/theme`).
- **Neovim split adaptation**: Telescope flips vertically below `110` columns (`layout_strategy = "flex"`), and
  `mini.files` scales `width_focus` below `80` columns so split panes keep a preview window down to `42` columns.
- **Top bar tiers**: The 1-row top `tmux` status shelf scales across `client_width >= 120` (full key hints), `105`
  (secondary SSH and subdir badges), and `95` (`80×24` compact tabs and `[A]`, `[E]`, `[T]` parked badges).
- **Width-fitted picker footers**: Bottom border labels in `internal/keymap/keymap.go`, `libexec/theme_lib/preview.py`,
  `bash-theme-cli.sh`, and `bash-history-drawer.sh` join hints with `" · "` (`" | "` on monochrome or ASCII terminals)
  fitted to pane width so narrow splits never clip words.
- **Viewport clamping**: `ide keys` clamps to `108×34` (`<= 104×30` inner) and degrades to `<= 76×22` on `80×24`.
  Interactive TTY tables and previews (`ide list`, `theme --list`, and rectangular `theme --preview`) fit to viewport
  width while piped output stays untruncated.

## Keyboard layers and focus ergonomics

- **Four-layer isolation**: Unmodified printable keys and `Ctrl+h/j/k/l` belong strictly to foreground apps. `Alt`
  chords (`Alt+h/j/k/l`, `Alt+a/e/t`, `Alt+w`, `Alt+q`, `Alt+?`) govern workspace navigation across normal panes and
  `copy-mode-vi`; `Shift`-distinct chords (`Alt+Shift+H/J/K/L`, `Alt+Shift+A/E/T`, `Alt+Shift+W`, `Alt+Shift+M`,
  `Alt+Shift+Arrow`, `Alt+Shift+Q`) swap, park, jump to attention, monitor, resize, or force-quit.
- **Switcher dual-key discovery**: Inside `ide -s`, printable keys filter `fzf`, `Tab` toggles multi-select for batch
  `Ctrl+y` ack and `Ctrl+x` quit, `Alt+l` and `Alt+h` dock or undock the live AI pane, `F5` and `Ctrl+r` reload, and
  `F1` or `Alt+?` opens `ide keys` (closing on `q`, `Q`, `Esc`, `?`, `Alt+?`, `F1`, `Space`, or `Enter`).
- **Zero-bold focus markers**: UI labels and status pills keep `nobold` (`bold = false`) on TrueColor and 256-color
  terminals, marking focus with `▸` (`U+25B8`) and `BASE1` on `BASE02`. Full reverse-video (`SGR 7`) applies only
  under `TERM=dumb` monochrome degradation.

## Color tiers, glyphs, width math, and runtime fallbacks

- **Active theme and 4-tier degradation**: All `ide` and `tmux` colors load from the active theme
  (`LoadActivePalette` in `internal/theme/theme.go` and `generate_tmux_theme_text` in
  `libexec/theme_lib/generators.py`). `DetectColorTier()` degrades cleanly across TrueColor, 256-color, 16-color ANSI,
  and monochrome or `NO_COLOR` (`TERM=dumb` SGR attributes or empty escapes).
- **Nerd Font hygiene and ASCII fallback**: Classic daily driver themes never emit color emojis. `UseNerdFonts()` in
  `internal/ansi/ansi.go` omits Nerd Font PUA icons under `IDE_NERD_FONTS=0`, `IDE_ASCII=1`, or `TERM=dumb`, falling
  back to standard ASCII markers (`▸`, `*`, `!`, `…`).
- **Width and truncation helpers**: Column alignment, truncation, and footer packing use `VisibleWidth`, `TruncVisible`,
  `PadVisible` (`internal/ansi/ansi.go`), and `visible_len` (`libexec/theme_lib/preview.py`), accounting for ANSI
  escapes, tabs, combining marks, and 2-cell East Asian glyphs. Truncation uses the single-column ellipsis `…`
  (`U+2026`), and styled lines end with `\033[0m`.
- **Zero-polling status and cached previews**: Top `tmux` status chrome evaluates natively in C without `#(...)`
  polling. Inside `ide -s`, browsing streams deduplicated ANSI frames (`WriteSlotTTYViewport` and `PreviewCache` with
  `vcsInterval` in `internal/preview/follow.go`) onto the right placeholder PTY with zero `swap-pane` or `SIGWINCH`.
- **Graceful non-TTY and missing-tool fallbacks**: Without `fzf`, `ide switch` falls back to `PrintList` (`ide list`)
  or prints `No active IDE sessions.` when empty. Non-interactive `ide keys` prints directly to `stdout` without raw
  termios reads. Without `btop`, `ide monitor` falls back to `htop` and `top`.
