---
trigger: glob
description: Enforce Monospace Design TUI (mono-tui v0.2.5) layout, focus, border, color, and keyboard rules for IDE and theme TUI surfaces.
globs: "bin/ide, libexec/ide_lib/**/*.py, libexec/theme_lib/{generators,preview}.py, dotfiles/.tmux.conf, dotfiles/.config/nvim/lua/solarized/{ide,plugins}.lua"
---

# Monospace TUI design standard and project rules

Apply the embedded Monospace Design TUI (`mono-tui v0.2.5`) specification and these project overrides whenever
designing, refactoring, or reviewing terminal UI surfaces. This rule covers `bin/ide`, `libexec/ide_lib/`,
`libexec/theme_lib/{generators,preview}.py`, `dotfiles/.tmux.conf`, and
`dotfiles/.config/nvim/lua/solarized/{ide,plugins}.lua`.

## Reference hierarchy

Consult these documents in precedence order (higher overrides lower when rules conflict):

1. **Project overrides and conventions**: The `[OVERRIDE]`, `[WAIVE]`, and `[P#]` entries in this file.
2. **Design and interaction standard**: [standard.md](../skills/mono-tui-design/references/standard.md) for screen
   archetypes, keyboard ergonomics, focus navigation, elevation, layout responsiveness, and content formatting.
3. **Rendering and implementation reference**: [rendering.md](../skills/mono-tui-design/references/rendering.md) for
   Unicode box-drawing tables, layout geometry, ANSI color tiers, component measurements, and color capability
   degradation.
4. **Canonical pattern library**: [patterns.md](../skills/mono-tui-design/references/patterns.md) for reusable
   interaction patterns (`Footer Command Bar`, `Focused Surface`, `Master-Detail`, `Expand-to-Focus`, and
   `Live Drill-Down`) and audit checklists.
5. **Skill workflows**: [mono-tui-design](../skills/mono-tui-design/SKILL.md) for designing and implementing TUI
   features, and [mono-tui-audit](../skills/mono-tui-audit/SKILL.md) for auditing existing TUI views.

## Screen and workflow archetype mapping

The `bin/ide` terminal workspace, multi-session fleet switcher, and status chrome map to three `mono-tui` archetypes:

- **Workspace multiplexer shell** (`dotfiles/.tmux.conf` and `libexec/ide_lib/layout.py`): Maps to the `§11.1`
  operational cockpit header (`status-position top`) with `Focused Surface` `▸` role pills for `AI`, `Editor`, and
  `Shell`. The header surfaces inline `PREFIX` and `COPY` hints alongside clickable attention and fleet counters. Below
  it, non-overlapping Level 1 panes frame the AI Agent CLI, `§11.4` Neovim `Editor`, and interactive `Shell` in
  Inverted-T (3-pane default) or side-by-side (`--2pane`) geometry.
- **Multi-session workspace switcher** (`ide -s` or `ide switch` across `libexec/ide_lib/`): Pairs a `§11.5` fuzzy
  finder with a responsive `Master-Detail` split view (`§12.4` search-act and `§12.3` monitor-respond workflows):
  - At `90` columns or wider, the left pane renders the urgency-ordered `fzf` session list above a live workspace
    metadata card. The right pane streams a read-only ANSI viewport preview (`[PREVIEW]`) with zero `swap-pane` or
    `SIGWINCH`.
  - Focusing the right pane via `Alt+l`, `Alt+a`, or mouse click lazily docks the live `@ide_ai_pane` (`[LIVE]`), and
    `Alt+h` undocks back to the list.
  - Pressing `Alt+n` (`ide new`) opens an `Expand-to-Focus` `New IDE >` creation card (`Tab` agent cycling and `Alt+2`
    layout toggle).
  - Pressing `Alt+o` (`ide dir`) opens the `Open IDE >` directory picker with `90`-column responsive directory and
    version control previews (`ide _internal dir-preview`), while `Alt+r` (`ide agent`) switches or restarts the AI CLI.
- **Keybinding cheatsheet and fleet status table** (`ide keys` in `bin/ide` and `ide list` in
  `libexec/ide_lib/sessions.py`): Renders a contextual two-column modal (`Alt+?`, `Space ?`, `Prefix + ?`, or `F1`) at
  `108×34` (`<= 104×30` inner) on standard canvases with an `80×24` (`<= 76×22`) compact fallback. `ide list` renders a
  `§R4.6` aligned fleet table pairing status colors with non-color markers (`▸` active, `󰂚` or `!` attention, and
  `[unsaved]` dirty guard).

## Project overrides and conventions

The sections below document every intentional `[OVERRIDE]` and `[WAIVE]` against the upstream `mono-tui v0.2.5`
specification alongside `home-settings` project conventions (`[P1]` through `[P4]`).

### [OVERRIDE] §6.1 single-line calm workspace borders and rounded popup borders

<!-- markdownlint-disable-next-line MD013 -->
- **Original**: Applications MUST NOT use double-line borders for Level 0–2 elements. Applications MUST NOT use single-line borders for Level 3–4 elements.
- **Project rule**:
  - **Workspace and switcher splits**: Main `ide` splits (`AI`, `Editor`, `Shell`) and two-pane `ai-sw-*` switcher
    splits unify `pane-border-style`, `pane-active-border-style`, and Neovim `WinSeparator` in calm single-line `BASE01`
    so box-drawing lines never form two-tone border seams (`AGENTS.md` Pillar I). Active focus uses top-bar `▸` role
    pills in workspaces and left-aligned `▸` plus `[LIVE]` versus `[PREVIEW]` border badges inside `ai-sw-*`.
  - **Overlay modals and pickers**: Level 3 and Level 4 `tmux` popups (`popup-border-lines rounded`) and `fzf` frames
    (`--border=rounded` in `BASE01`) use rounded corners (`╭╮╰╯`) rather than double-line `═║╔╗╚╝` characters. Active
    `WORKING` previews show a `CYAN` `fzf` spinner that masks to `BASE03` under `NO_MOTION=1` or `REDUCE_MOTION=1`
    (`§10.3`).
- **Reason**: Eliminates high-chroma border distraction and `tmux` shared-border color splits while maintaining
  unmistakable `Focused Surface` label differentiation (`§5.5` and `§9.6`).

### [OVERRIDE] §6.3 left-aligned pane border titles with explicit preview versus live mode

- **Original**: Window and panel titles MUST be centered in the top border row:
- **Project rule**: `pane-border-format` in `libexec/ide_lib/switcher.py` left-aligns pane titles in the top border of
  each switcher pane. The left pane displays `▸ Sessions`, and the right pane displays `[PREVIEW]` during read-only ANSI
  streaming versus `▸ ... [LIVE]` when the target workspace's `@ide_ai_pane` docks interactively.
- **Reason**: Anchors scan lines to the left margin above left-aligned session rows and makes lazy-docked state
  immediately legible before typing (`patterns.md` `Focused Surface`).

### [OVERRIDE] §6.6 rounded corners for interactive popup and fuzzy-finder containers

<!-- markdownlint-disable-next-line MD013 -->
- **Original**: Rounded corner characters (`╭╮╰╯`) MAY be used for cosmetic, non-interactive containers (e.g., decorative cards, informational callouts). Rounded corners MUST NOT be used for interactive windows, dialogs, or panels that participate in the elevation system.
- **Project rule**: Interactive `tmux` `display-popup` modals (`popup-border-lines rounded` in `dotfiles/.tmux.conf`)
  and `fzf` pickers (`--border=rounded` in `libexec/ide_lib/switcher.py`, `sessions.py`, and `theme.py`) use rounded
  `╭╮╰╯` corners as the workstation's unified overlay frame geometry.
- **Reason**: Visually separates transient overlay modals (`Alt+w`, `Alt+n`, `Alt+Shift+M`, `Alt+?`) from the
  rectilinear `─│` pane splits of the underlying `ide` workspace.

### [OVERRIDE] §1.6 90-column side-by-side split breakpoint for the workspace switcher

<!-- markdownlint-disable-next-line MD013 -->
- **Original**: | Compact | 40–79 | Region A collapses; Region C hidden or stacked below B; footer reduces to single row |
- **Project rule**: `SIDE_BY_SIDE_MIN_COLS = 90` in `libexec/ide_lib/switcher.py` and `run_fzf_picker` in
  `libexec/theme_lib/preview.py` require at least `90` columns for two-pane side-by-side layouts. Below `90` columns
  (including `80×24` minimum viable terminals per `§1.5` and `50%` splits), `ide switch` (`down:50%:wrap:noinfo`) and
  `bin/theme` (`down:58%:nowrap:noinfo`) stack the preview pane below the `fzf` list. Inside Neovim
  (`dotfiles/.config/nvim/lua/solarized/plugins.lua`), Telescope flips vertically below `110` columns
  (`layout_strategy = "flex"`), and `mini.files` scales `width_focus` below `80` columns so split panes keep a preview
  window down to `42` columns.
- **Reason**: Side-by-side splits below `90` to `110` columns crush multi-column tables, paths, and code previews into
  fewer than `38` columns. Vertical stacking and proportional scaling preserve full legibility.

### [OVERRIDE] §1.4 and §R4.11 top-bar mode hints and middle-dot-separated width-fitted fzf footers

<!-- markdownlint-disable-next-line MD013 -->
- **Original**: Format: `F1 Help  F5 Refresh  / Filter  q Quit` — key name followed by action label, separated by 2+ spaces. (CUA §1 function key area, Norton Commander F-key bar)
- **Project rule**:
  - **Bottom app statuslines**: Persistent bottom rows in `ide` workspaces belong exclusively to inner apps
    (Powerlevel10k shell prompt and Neovim statusline).
  - **Top workspace status shelf**: Workspace-level `PREFIX`, `COPY`, fleet, and `Help (Alt+?)` hints live in the 1-row
    top `tmux` status shelf (`dotfiles/.tmux.conf` and `libexec/theme_lib/generators.py`). The shelf scales across
    `client_width >= 120` (full key hints), `105` (secondary SSH and subdir badges), and `95` (`80×24` compact role tabs
    and `[A]`, `[E]`, `[T]` parked badges).
  - **Width-fitted picker footers**: Inside `fzf` pickers and inline shell drawers (`libexec/ide_lib/keymap.py`,
    `libexec/theme_lib/preview.py`, `bash-theme-cli.sh`, and `bash-history-drawer.sh`), bottom border labels join action
    hints with `" · "` (`U+00B7`, degrading to `" | "` on monochrome or ASCII terminals) fitted to pane width so narrow
    splits never clip words.
- **Reason**: Preserves zero-clutter bottom statuslines for shells and Neovim while keeping top-bar chrome and `fzf`
  command bars self-teaching and truncation-safe across all terminal widths.

### [OVERRIDE] §2.2 and §2.8 4-layer spatial Alt navigation, fzf Tab multi-select, and fuzzy input

<!-- markdownlint-disable-next-line MD013 -->
- **Original**: All single-letter key bindings MUST be case-insensitive — `r` and `R` trigger the same action, `d` and `D` trigger the same action, etc. Applications MUST bind both cases but MUST display only the lowercase form in the footer key strip.
- **Project rule**:
  - **Foreground app keys** (`Layer 1`): Inside `ide` workspaces, unmodified printable keys and `Ctrl+h/j/k/l` belong
    strictly to the active foreground app.
  - **Spatial workspace chords** (`Layer 2`): `Alt`-modified chords (`Alt+h/j/k/l`, `Alt+a/e/t`, `Alt+w`, `Alt+q`, and
    `Alt+?`) govern workspace navigation across normal panes and `tmux` `copy-mode-vi` while preserving
    `scroll_position`. `Shift`-distinct chords (`Alt+Shift+H/J/K/L`, `Alt+Shift+A/E/T`, `Alt+Shift+W`, `Alt+Shift+M`,
    `Alt+Shift+Arrow`, and `Alt+Shift+Q`) swap, park, jump to attention, monitor, resize, or force-quit.
  - **Workspace switcher bindings** (`§11.5`): Inside `ide -s`, printable keys filter `fzf` and `Tab` toggles
    multi-select (`--multi`) for batch `Ctrl+y` ack and `Ctrl+x` quit. `Alt+l` and `Alt+h` switch focus between the list
    and docked AI pane, `F5` and `Ctrl+r` reload the fleet, and `F1` or `Alt+?` opens `ide keys` (closing on `q`, `Q`,
    `Esc`, `?`, `Alt+?`, `F1`, `Space`, or `Enter`).
- **Reason**: Prevents root-table `tmux` bindings from hijacking shell Readline, Neovim, or AI CLI keys while
  supporting multi-session batch triage in `fzf`.

### [OVERRIDE] §7.1 and §7.2 zero-bold monospace typography and pointer focus markers

- **Original**: - Focused text MUST use reverse video (SGR 7).
- **Project rule**: Across `dotfiles/.tmux.conf`, `libexec/theme_lib/generators.py`, and `libexec/ide_lib/`, UI labels
  and status pills keep `nobold` (`bold = false` in `solarized-dark` and daily driver themes) on TrueColor and 256-color
  terminals. Active panes, tabs, and rows mark focus with the `▸` (`U+25B8`) pointer glyph paired with `BASE1` on
  `BASE02` contrast (`--color=bg+:BASE02,fg+:BASE1,pointer:GREEN` in `fzf`). Full reverse-video bars (`SGR 7`) and
  `SGR 1` apply only under `TERM=dumb` monochrome degradation (`§R3.4`).
- **Reason**: Preserves zero-jitter monospace glyph widths and calm `60-30-10` Solarized luminance balance while
  retaining non-color glyph indicators (`▸`, `[LIVE]`, `[PREVIEW]`, `!`, `[unsaved]`) for accessibility (`§5.3`).

### [OVERRIDE] §R3.2 multi-theme 14-slot semantic palette with 4-tier color degradation

- **Original**: | Primary | 75 (light blue) | 17 (dark blue) | fg #5fafff, bg #00005f |
- **Project rule**: All `bin/ide` and `tmux` colors derive from the active `home-settings` theme (`load_active_palette`
  in `libexec/ide_lib/theme.py` and `generate_tmux_theme_text` in `libexec/theme_lib/generators.py`). Themes load from
  `colors/themes/*.theme` and user directories (`${XDG_CONFIG_HOME:-$HOME/.config}/themes/*.theme` or
  `home-settings/themes/*.theme`). `detect_color_tier` (`§5.6` and `§R7.1`) degrades output cleanly across four tiers:
  - **24-bit TrueColor**: `COLORTERM=truecolor|24bit` and TrueColor `TERM` values (`xterm-256color`, `tmux-256color`).
  - **256-color**: `COLORTERM=256color` or `TERM` values such as `screen-256color` and `rxvt-unicode-256color`.
  - **16-color ANSI**: Legacy terminals without 256-color or TrueColor support.
  - **Monochrome and no-color** (`NO_COLOR`): `TERM=dumb` SGR attributes or empty escape strings under `NO_COLOR`.
- **Reason**: Keeps `ide` unified with Neovim, `bat`, `delta`, `btop`, and Powerlevel10k across TrueColor workstations.
  It also stays clean and operable on restricted SSH, serial, and `NO_COLOR` terminals.

### [OVERRIDE] §R1.7 single-character horizontal ellipsis for truncation

- **Original**: | `⋯` | MIDLINE HORIZONTAL ELLIPSIS | U+22EF | Truncation indicator |
- **Project rule**: `trunc_visible` and `sanitize_agent_msg` in `libexec/ide_lib/constants.py` use the single-column
  horizontal ellipsis `…` (`U+2026`) when truncating session names, branch labels, and hook summary messages.
- **Reason**: `U+2026` has deterministic 1-cell width across standard monospace terminal fonts on Linux and macOS.

### [WAIVE] §6.4 drop shadows on tmux popups and switcher panes

<!-- markdownlint-disable-next-line MD013 -->
- **Original**: Shadows at Levels 2–4 MUST be rendered as a 2-column × 1-row offset below and to the right of the bordered element.
- **Project rule**: Omit `░` (`U+2591`) and custom character-cell drop shadows around `tmux` `display-popup` modals,
  `display-menu` menus, and `ai-sw-*` switcher panes.
- **Reason**: Native `tmux` popup and menu primitives manage rectangular viewport compositing directly in C without
  exposing exterior shadow cells to child processes.

### [WAIVE] §6.5 background scrims behind tmux popups and Expand-to-Focus views

<!-- markdownlint-disable-next-line MD013 -->
- **Original**: Level 4 (modal overlay) MUST dim all background content behind the modal. The scrim MUST apply the dim attribute (SGR 2) to all non-modal cells while preserving their character content.
- **Project rule**: Never rewrite background pane buffers to simulate an `SGR 2` scrim when opening `tmux`
  `display-popup` overlays (`Alt+w`, `Alt+n`, `Alt+o`, `Alt+Shift+M`, `Alt+?`) or `Expand-to-Focus` views.
- **Reason**: Mutating live terminal pane buffers behind a `tmux` popup would corrupt running TUI apps. Rounded
  `BASE01` popup borders bound the modal surface clearly.

### [P1] Nerd Font workstation icons with zero classic-theme emojis and ASCII opt-out

- **Project rule**: On provisioned `home-settings` workstations (`MesloLGS Nerd Font Mono`), `tmux` and `bin/ide` use
  monotone Nerd Font PUA icons (``, `󰚩`, ``, ``, `󰂚`). Classic daily driver themes never emit fixed-bitmap color
  emojis. Under `IDE_NERD_FONTS=0`, `IDE_ASCII=1`, or `TERM=dumb`, `use_nerd_fonts()` (`libexec/ide_lib/constants.py`
  and `bin/ide`) omits PUA codepoints across `ide list`, `ide -s`, `ide _internal session-preview`, and `ide keys`. Each
  surface falls back to ASCII and standard Unicode markers (`▸`, `*`, `!`, `…`).
- **Reason**: Preserves crisp monotone iconography on configured workstations while guaranteeing zero tofu (`□`) when
  inspecting sessions from unprovisioned remote or fallback terminals.

### [P2] ANSI-safe East Asian and tab-aware cell width math and responsive popup clamping

- **Project rule**:
  - **Cell-width helpers**: Column alignment, truncation, preview fitting, and footer packing in `libexec/ide_lib/` and
    `libexec/theme_lib/preview.py` use width-safe helpers (`visible_width`, `_expanded_cell_widths`, and `visible_len`).
    Every helper accounts for ANSI escapes, tabs, combining marks, and 2-cell CJK glyphs, ending styled lines with
    `\033[0m`.
  - **Viewport fitting**: Interactive TTY tables and previews (`ide list`, `theme --list`, and rectangular
    `theme --preview` cards) fit to the active viewport while piped output stays untruncated.
  - **Popup clamping**: `ide keys` clamps to `108×34` (`<= 104×30` inner body) and degrades to `<= 76×22` on `80×24`
    viewports (`§1.5`). `ide -s` and `bin/theme` stack vertically below `90` columns so compact terminals never wrap
    borders or clip controls.
- **Reason**: Prevents right-edge wrap corruption, CJK and tab bottom-line clipping in `fzf` previews, and modal or
  table overflow on compact terminals and `50%` split panes.

### [P3] zero-polling tmux status chrome, lazy live AI docking, and cached previews

- **Project rule**: Top `tmux` status chrome must evaluate 100% natively in C without `#(...)` shell polling. Inside
  `ide -s`, browsing streams deduplicated ANSI frames (`write_slot_tty_viewport` and `_PreviewCache` with
  `vcs_interval = 1.6s`) onto the right placeholder PTY with zero `swap-pane` or `SIGWINCH`. Explicit right-pane focus
  (`Alt+l`, `Alt+a`, or mouse click) lazily docks the live `@ide_ai_pane` via `swap-pane -d`, preserving `copy-mode`
  `scroll_position` and zoomed Editor `winsaveview()`.
- **Reason**: Eliminates pane resize storms, scrollback resets, cursor jumps, and subprocess stutter during rapid
  fuzzy navigation.

### [P4] non-TTY, missing-fzf, and basic terminal graceful fallback

- **Project rule**: When `fzf` is unavailable, `ide switch` falls back to `list_ide_fleet` (`ide list`) or prints
  `No active IDE sessions.` when empty. In non-interactive runs, `ide keys` prints the cheatsheet directly to `stdout`
  without `stty` raw key reads. When `btop` is absent, `ide monitor` falls back to `htop` and `top`.
- **Reason**: Keeps every `ide` subcommand deterministic and scriptable across minimal containers, CI runners, and
  non-interactive shells.
