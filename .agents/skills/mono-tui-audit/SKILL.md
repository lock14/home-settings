---
name: mono-tui-audit
description: >-
  Audits `home-settings` terminal UI code (`bin/ide`, `libexec/ide_lib/`, `dotfiles/.tmux.conf`,
  `libexec/theme_lib/generators.py`, and `lua/solarized/ide.lua`) against the Monospace Design TUI (`mono-tui v0.2.5`)
  specification and `.agents/rules/monospace-tui.md`. Use when reviewing TUI changes, checking `80×24` layout and color
  degradation compliance, or diagnosing visual, scroll, and keyboard bugs.
---

# Monospace TUI audit skill

Use this skill when auditing or reviewing `bin/ide`, `libexec/ide_lib/`, `libexec/theme_lib/generators.py`,
`dotfiles/.tmux.conf`, or `dotfiles/.config/nvim/lua/solarized/ide.lua` against the Monospace Design TUI
(`mono-tui v0.2.5`) specification and `home-settings` project rules.

## Audit reference order

1. [monospace-tui.md](../../rules/monospace-tui.md): Load all `[OVERRIDE]`, `[WAIVE]`, and `[P#]` entries first.
   Never flag an intentional project override or waiver as a violation. Verify that the code follows the stated
   "Project rule" entry instead.
2. [standard.md](../mono-tui-design/references/standard.md): Check keyboard navigation, focus indicators, `80×24`
   minimum dimensions, layout responsiveness, and color independence rules that remain active.
3. [rendering.md](../mono-tui-design/references/rendering.md): Check `§R1` to `§R4` and `§R7` rendering rules (box
   alignment, SGR reset discipline, component measurements, and 4-tier color capability degradation).
4. [patterns.md](../mono-tui-design/references/patterns.md): Compare against `Footer Command Bar`, `Focused Surface`,
   `Master-Detail`, `Expand-to-Focus`, and `Search/Select Set` checklists.
5. [AGENTS.md](../../../AGENTS.md): Verify repository-wide glyph hygiene, zero-polling `tmux` status chrome, public
   path hygiene, and test isolation.

## Step-by-step audit checklist

1. **Glyph, theme, and color capability degradation**:
   - Confirm zero decorative emojis appear in `solarized-dark` or any classic daily driver theme.
   - Confirm `IDE_NERD_FONTS=0` and `TERM=dumb` omit PUA icons cleanly across `ide list`, `ide -s`,
     `ide _internal session-preview`, and `ide keys` (`[P1]`).
   - Confirm `load_active_palette()` (`libexec/ide_lib/theme.py`) and `show_keys_cheatsheet()` (`bin/ide`) honor all
     four capability tiers (`[OVERRIDE] §R3.2`, `§5.6`, and `§R7.1`): TrueColor, 256-color, 16-color, and monochrome SGR
     (`TERM=dumb` or `NO_COLOR`).
   - Confirm every status color pairs with a non-color text or symbol indicator (`§5.3`).
2. **Container framing, focused-surface cues, and lazy-dock clarity**:
   - Confirm main workspace and `ai-sw-*` switcher split borders (`pane-border-style` and `pane-active-border-style`)
     stay unified in calm `BASE01` without two-tone border seams (`[OVERRIDE] §6.1` and `§6.6`).
   - Confirm switcher panes render explicit `[PREVIEW]` versus `▸ ... [LIVE]` left-aligned top-border titles
     (`[OVERRIDE] §6.3` and `patterns.md` `Focused Surface`).
3. **Width math, 80×24 responsiveness, and footer parity**:
   - Confirm `SIDE_BY_SIDE_MIN_COLS = 90` (`libexec/ide_lib/switcher.py`) and `run_fzf_picker`
     (`libexec/theme_lib/preview.py`) stack vertically below `90` columns (`[OVERRIDE] §1.6`).
   - Confirm `format_sessions_footer_label` and `format_dir_picker_footer` (`libexec/ide_lib/keymap.py`) pack complete
     `" · "`-separated hints (`" | "` on monochrome or ASCII terminals) within pane width (`[OVERRIDE] §1.4`, `§R4.11`).
   - Confirm top `tmux` chrome scales cleanly across `120`, `105`, and `95`-column tiers, while Neovim Telescope
     (`flex`) and `mini.files` adapt inside narrow split panes.
   - Confirm `ide keys` fits inside `108×34` (`<= 104×30` inner) on standard canvases and degrades to `<= 76×22` on
     `80×24` viewports (`[P2]`).
   - Confirm width helpers (`visible_width`, `_expanded_cell_widths`, `trunc_visible`, and `trunc_ansi_line` using `…`
     per `[OVERRIDE] §R1.7`) preserve wide-character and tab alignment. Verify `theme --preview` stays rectangular
     (`visible_len == width`), styled lines end with `\033[0m`, and piped CLI output stays untruncated.
4. **Keyboard layers, scroll smoothness, and zero-jank UI performance**:
   - Confirm zero root-table `Ctrl+h/j/k/l` bindings or focus-stealing `WheelUpPane` or `WheelDownPane` `select-pane`
     calls exist in `dotfiles/.tmux.conf`.
   - Confirm `F1` (`ide keys`) and `F5` (`reload`) work alongside `Alt+?` and `Ctrl+r` inside `ide -s`
     (`[OVERRIDE] §2.2 and §2.8`).
   - Confirm `ide -s` browsing triggers zero `swap-pane` or `SIGWINCH`, lazy live docking preserves `copy-mode`
     `scroll_position` and zoomed Editor `winsaveview()`, and top `tmux` status chrome uses zero `#(...)` polling
     (`[P3]`).
5. **Override freshness and lint parity**:
   - Run `make lint` (`tests/lint/lint_docs.py` and `tests/lint/lint_keybinds.py`) to confirm every `### [OVERRIDE]`
     and `### [WAIVE]` entry in `.agents/rules/monospace-tui.md` retains a verbatim `- **Original**:` quote from
     `standard.md`, `rendering.md`, or `patterns.md`.
   - Confirm all documentation links, Tmux bindings, TUI footers, and keybinding tables stay synchronized.

## Audit report format

Group findings by severity:

- **Blocking violations**: Rules broken in `monospace-tui.md`, `standard.md`, or `rendering.md` with path, line range,
  section reference, and concrete fix.
- **Non-blocking polish**: Minor layout, readability, or test coverage improvements prefixed with `Nit:`.
- **Verified compliant areas**: Summary of audited checks that passed.
