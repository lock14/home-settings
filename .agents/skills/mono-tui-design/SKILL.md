---
name: mono-tui-design
description: >-
  Designs and builds terminal user interfaces for `home-settings` (`bin/ide`, `cmd/ide/`, `internal/`,
  `dotfiles/.tmux.conf`, and `libexec/theme_lib/`) following `.agents/rules/monospace-tui.md`. Use when adding,
  modifying, or styling IDE views, popups, layouts, status bars, themes, or keybindings.
---

# Monospace TUI design skill

Use this skill when designing or refactoring terminal UI views, `tmux` chrome, `fzf` pickers, popups, and keyboard
interactions across `bin/ide`, `cmd/ide/`, `internal/`, `libexec/theme_lib/{generators,preview}.py`,
`dotfiles/.tmux.conf`, and `dotfiles/.config/nvim/lua/solarized/{ide,plugins}.lua`.

## Reference reading order

1. [monospace-tui.md](../../rules/monospace-tui.md): Native `home-settings` Monospace TUI rules for layout, borders,
   color degradation, glyphs, width math, and keyboard isolation.
2. [AGENTS.md](../../../AGENTS.md): Repository-wide architecture, 14-slot Solarized palette contract, keybinding
   layers, and testing invariants.

## Design and implementation workflow

1. **Identify the screen archetype**:
   - Top-shelf chrome maps to the 1-row cockpit (`dotfiles/.tmux.conf` and `internal/layout/`).
   - Fleet switching maps to the responsive 2-pane `ai-sw-*` switcher (`internal/switcher/`, `internal/sessions/`,
     `internal/preview/`, and `internal/dock/`).
   - Launchers (`Alt+n` `New IDE >` and `Alt+o` `Open IDE >`) and cheatsheets (`ide keys` in `internal/keys/`) map to
     rounded modal overlays.
2. **Apply focus clarity, borders, and glyph hygiene**:
   - Keep workspace and `ai-sw-*` split borders calm in single-line `BASE01`, and use rounded `╭╮╰╯` borders on
     `tmux` popups and `fzf` frames.
   - Distinguish switcher panes with left-aligned `[PREVIEW]` versus `▸ ... [LIVE]` top-border titles.
   - Gate Nerd Font PUA icons through `ansi.UseNerdFonts()` (`internal/ansi/ansi.go`), keep classic themes free of
     color emojis, and route colors through `LoadActivePalette()` and `DetectColorTier()`.
3. **Preserve keyboard layers and dual discovery**:
   - Never bind unmodified printable keys or root `Ctrl+h/j/k/l` in `dotfiles/.tmux.conf`.
   - Keep `F1` (`ide keys`) and `F5` (`reload`) bound alongside `Alt+?` and `Ctrl+r` inside `ide -s`, and pack
     `FormatSessionsFooterLabel` with `" · "` (`" | "` on monochrome or ASCII terminals).
   - Synchronize user-facing keybinding or CLI changes in both `docs/ide-guide.md` and `docs/reference.md`.
4. **Enforce 90-column responsiveness and lazy docking**:
   - Keep `SideBySideMinCols = 90` in `internal/switcher/switcher.go` and `libexec/theme_lib/preview.py` so narrower
     viewports stack vertically.
   - Keep `ide keys` within `<= 104×30` inside `108×34` popups and `<= 76×22` on `80×24` terminals.
   - Stream read-only ANSI previews during browsing without `swap-pane` or `SIGWINCH`, docking lazily on `Alt+l`,
     `Alt+a`, or mouse click.
5. **Verify with lints and isolated PTY tests**:
   - Add or update isolated `tmux` and PTY assertions in `tests/test-ide-fleet.sh`, `tests/test-bin.sh`,
     `tests/test-dotfiles.sh`, and `tests/test-vim.sh` (always clearing `TMUX=""` and `TMUX_PANE=""`).
   - Run `make check` to validate ShellCheck, Go vet, Python 3.9+ AST compliance, doc parity, and all 12 test suites.
