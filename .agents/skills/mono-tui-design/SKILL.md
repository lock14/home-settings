---
name: mono-tui-design
description: >-
  Designs and builds terminal user interfaces for `home-settings` (`bin/ide`, `cmd/ide/`, `internal/`, `dotfiles/.tmux.conf`,
  and `libexec/theme_lib/`) following the Monospace Design TUI (`mono-tui v0.2.5`) specification and project rules. Use
  when adding, modifying, or styling IDE views, popups, layouts, status bars, themes, or keybindings.
---

# Monospace TUI design skill

Use this skill when designing or refactoring terminal UI views, `tmux` chrome, `fzf` pickers, popups, and keyboard
interactions. It covers `bin/ide`, `cmd/ide/`, `internal/`, `libexec/theme_lib/generators.py`, `dotfiles/.tmux.conf`, and
`dotfiles/.config/nvim/lua/solarized/ide.lua`.

## Reference reading order

Always resolve rules in this order (higher overrides lower):

1. [monospace-tui.md](../../rules/monospace-tui.md): Project-specific `[OVERRIDE]`, `[WAIVE]`, and `[P#]` rules for
   `home-settings`.
2. [standard.md](references/standard.md): The Monospace Design TUI (`mono-tui v0.2.5`) interaction, layout, keyboard,
   and archetype specification.
3. [rendering.md](references/rendering.md): Character encodings, layout geometry, ANSI color palettes, component
   measurements, and color capability degradation (`§R1` to `§R4` and `§R7`).
4. [patterns.md](references/patterns.md): Canonical interaction patterns and audit checklists (`Footer Command Bar`,
   `Focused Surface`, `Master-Detail`, `Expand-to-Focus`, and `Search/Select Set`).
5. [AGENTS.md](../../../AGENTS.md): Repository-wide architecture, 14-slot Solarized palette contract, keybinding
   layers, and testing invariants.

## Design and implementation workflow

1. **Identify the screen and workflow archetype**:
   - Map top-shelf changes to the `§11.1` operational cockpit (`dotfiles/.tmux.conf`).
   - Map workspace switcher changes to the `§11.5` fuzzy finder and `Master-Detail` layout (`ide -s` in
     `internal/switcher/`, `internal/sessions/`, `internal/preview/`, and `internal/dock/`).
   - Map workspace launchers (`Alt+n` `New IDE >` and `Alt+o` `Open IDE >`) to `Expand-to-Focus`, and map cheatsheets
     (`ide keys` in `internal/keys/`) to responsive `108×34` and `80×24` modal overlays.
2. **Apply project overrides, focus clarity, and glyph hygiene**:
   - Keep main workspace and `ai-sw-*` switcher `pane-border-style`, `pane-active-border-style`, and `WinSeparator`
     calm in `BASE01` (`[OVERRIDE] §6.1`). Distinguish active switcher panes with left-aligned `[PREVIEW]` versus
     `▸ ... [LIVE]` top-border labels (`[OVERRIDE] §6.3`).
   - Keep classic daily driver themes free of vendor-bitmap emojis, and gate Nerd Font PUA glyphs through
     `UseNerdFonts()` (`IDE_NERD_FONTS=0` or `TERM=dumb` ASCII fallback, `[P1]`).
   - Derive all colors through `LoadActivePalette()` (`DetectColorTier()` in `internal/theme/theme.go`) and
     `generate_tmux_theme_text()` (`[OVERRIDE] §R3.2`), supporting TrueColor, 256-color, 16-color, `TERM=dumb` SGR
     attributes, and `NO_COLOR`.
3. **Preserve keyboard layers and Common User Access (CUA) dual-key discoverability**:
   - Never bind unmodified printable keys or root `Ctrl+h/j/k/l` in `dotfiles/.tmux.conf` (`[OVERRIDE] §2.2 and §2.8`).
   - Keep `F1` (`ide keys`) and `F5` (`reload`) bound alongside `Alt+?` and `Ctrl+r` inside `ide -s`, and pack
     `FormatSessionsFooterLabel` within the active pane width (`[OVERRIDE] §1.4 and §R4.11`).
   - Synchronize any user-facing keybinding or CLI flag across both conceptual prose (`docs/ide-guide.md` or
     `docs/customization.md`) and reference tables (`docs/reference.md`).
4. **Enforce defensive rendering, lazy docking, and 80×24 geometry**:
   - Gate two-pane side-by-side `ai-sw-*` (`internal/switcher/switcher.go`) and `bin/theme`
     (`libexec/theme_lib/preview.py`) layouts on `90` columns (`[OVERRIDE] §1.6`), stacking vertically on narrower
     viewports.
   - Flip Neovim Telescope (`layout_strategy = "flex"`) below `110` columns and scale `mini.files` below `80` columns
     so split panes retain preview windows.
   - Keep `ide keys` within `<= 104×30` inside `108×34` popups on standard canvases and `<= 76×22` on `80×24`
     terminals (`[P2]`). Scale the top `tmux` status bar across `120`, `105`, and `95`-column tiers, and fit interactive
     `ide list`, `ide new`, and `theme` outputs to TTY width while leaving piped output untruncated.
   - Stream read-only ANSI previews during `fzf` browsing without `swap-pane` or `SIGWINCH`. Lazily dock on `Alt+l`,
     `Alt+a`, or click, and restore `copy-mode` `scroll_position` and zoomed Editor `winsaveview()` on undock (`[P3]`).
5. **Verify with lints and isolated PTY tests**:
   - Add or update isolated `tmux` and PTY assertions in `tests/test-ide-fleet.sh`, `tests/test-bin.sh`,
     `tests/test-dotfiles.sh`, and `tests/test-vim.sh` (always clearing `TMUX=""` and `TMUX_PANE=""`).
   - Run `make check` to validate ShellCheck, Go vet, Python 3.9+ AST compliance, verbatim `[OVERRIDE]` or `[WAIVE]` freshness,
     documentation links, and all 12 parallel test suites.
