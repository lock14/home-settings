---
name: mono-tui-audit
description: >-
  Audits `home-settings` terminal UI code (`bin/ide`, `cmd/ide/`, `internal/`, `dotfiles/.tmux.conf`,
  `libexec/theme_lib/generators.py`, and `lua/solarized/ide.lua`) against `.agents/rules/monospace-tui.md`. Use when
  reviewing TUI changes, checking `80×24` layout and color degradation compliance, or diagnosing visual, scroll, and
  keyboard bugs.
---

# Monospace TUI audit skill

Use this skill when auditing or reviewing `bin/ide`, `cmd/ide/`, `internal/`, `libexec/theme_lib/generators.py`,
`dotfiles/.tmux.conf`, or `dotfiles/.config/nvim/lua/solarized/ide.lua` against `.agents/rules/monospace-tui.md`.

## Audit reference order

1. [monospace-tui.md](../../rules/monospace-tui.md): Native `home-settings` Monospace TUI specification.
2. [AGENTS.md](../../../AGENTS.md): Repository-wide glyph hygiene, zero-polling `tmux` chrome, public path hygiene, and
   test isolation invariants.

## Step-by-step audit checklist

1. **Glyph, theme, and color capability degradation**:
   - Confirm zero decorative emojis appear in `solarized-dark` or any classic daily driver theme.
   - Confirm `IDE_NERD_FONTS=0` and `TERM=dumb` omit PUA icons cleanly across `ide list`, `ide -s`,
     `ide _internal session-preview`, and `ide keys`.
   - Confirm `LoadActivePalette()` (`internal/theme/theme.go`) and `keys.Run()` (`internal/keys/`) honor TrueColor,
     256-color, 16-color, and monochrome SGR (`TERM=dumb` or `NO_COLOR`).
   - Confirm every status color pairs with a non-color text or symbol indicator.
2. **Container framing, focused-surface cues, and lazy-dock clarity**:
   - Confirm main workspace and `ai-sw-*` switcher split borders stay unified in calm `BASE01` without two-tone seams.
   - Confirm switcher panes render explicit left-aligned `[PREVIEW]` versus `▸ ... [LIVE]` top-border titles.
3. **Width math, 80×24 responsiveness, and footer parity**:
   - Confirm `SideBySideMinCols = 90` (`internal/switcher/switcher.go`) and `run_fzf_picker`
     (`libexec/theme_lib/preview.py`) stack vertically below `90` columns.
   - Confirm `FormatSessionsFooterLabel` and `FormatDirPickerFooter` (`internal/keymap/keymap.go`) pack complete
     `" · "`-separated hints (`" | "` on monochrome or ASCII terminals) within pane width.
   - Confirm top `tmux` chrome scales cleanly across `120`, `105`, and `95`-column tiers, while Neovim Telescope
     (`flex`) and `mini.files` adapt inside narrow split panes.
   - Confirm `ide keys` fits inside `108×34` (`<= 104×30` inner) on standard canvases and degrades to `<= 76×22` on
     `80×24` viewports.
   - Confirm width helpers (`VisibleWidth`, `TruncVisible`, and `PadVisible` in `internal/ansi/ansi.go`, plus
     `visible_len` in `libexec/theme_lib/preview.py`) preserve wide-character and tab alignment using `…` (`U+2026`),
     end styled lines with `\033[0m`, and leave piped CLI output untruncated.
4. **Keyboard layers, scroll smoothness, and zero-jank UI performance**:
   - Confirm zero root-table `Ctrl+h/j/k/l` bindings or focus-stealing `WheelUpPane` or `WheelDownPane` `select-pane`
     calls exist in `dotfiles/.tmux.conf`.
   - Confirm `F1` (`ide keys`) and `F5` (`reload`) work alongside `Alt+?` and `Ctrl+r` inside `ide -s`.
   - Confirm `ide -s` browsing triggers zero `swap-pane` or `SIGWINCH`, lazy live docking preserves `copy-mode`
     `scroll_position` and zoomed Editor `winsaveview()`, and top `tmux` status chrome uses zero `#(...)` polling.
5. **Lint and doc parity**:
   - Run `make lint` (`tests/lint/lint_docs.py` and `tests/lint/lint_keybinds.py`) to confirm documentation links,
     Tmux bindings, TUI footers, and keybinding tables stay synchronized.

## Audit report format

Group findings by severity:

- **Blocking violations**: Broken rules in `monospace-tui.md` or `AGENTS.md` with path, line range, and concrete fix.
- **Non-blocking polish**: Minor layout, readability, or test coverage improvements prefixed with `Nit:`.
- **Verified compliant areas**: Summary of audited checks that passed.
