# Contributing to home-settings

Thank you for contributing to `home-settings`. This guide covers the repository layout, local verification targets,
common extension workflows, and pull request standards. For end-user documentation, see [README.md](README.md) and
[docs/reference.md](docs/reference.md).

## Prerequisites and verification targets

Contributors need `bash` (4+), `zsh`, `git`, `python3` (3.9+), `shellcheck`, and `tmux` to run the full lint and test
suites locally. Every script enforces `set -euo pipefail` for fail-fast safety.

| Target | Command | Purpose |
| :--- | :--- | :--- |
| User install | `make install` | Install dotfiles, `bin/` utilities, fonts, plugins, and Mise tools without `sudo` (`./setup.sh --user`) |
| Full system install | `make system` | Provision native OS packages and the user environment (`./setup.sh`, requires `sudo`) |
| Uninstall | `make uninstall` | Remove managed symlinks, fonts, and binaries (`./setup.sh --uninstall`) |
| Theme asset sync | `make sync-themes` | Regenerate `.tmTheme`, `btop`, Ghostty, standalone Vim and Bash tables, and doc catalogs from `colors/themes/*.theme` |
| Static lint | `make lint` | Run `./tests/lint.sh` (Zsh, Bash, and POSIX `sh` syntax, ShellCheck, Python 3.9+ AST, doc and keybind parity, theme sync) |
| Full test suite | `make test` | Run `./tests/run.sh` in parallel across all 10 domain suites (500+ assertions) |
| Targeted suite | `make test-<suite>` | Run one suite (`make test-system-setup`, `make test-dotfiles`, `make test-bin`, `make test-theme`, `make test-ide-fleet`, `make test-env`, `make test-zsh`, `make test-completions`, `make test-vim`, `make test-fonts`) |
| Full verification | `make check` | Run both `make lint` and `make test` |
| Help | `make help` | Print available `Makefile` targets (default when running bare `make`) |

## Repository architecture and layout

The repository separates thin entrypoints, standalone utilities, private Python packages, provisioning stages, mirrored
dotfiles, theme assets, documentation, and automated tests:

```text
home-settings/
├── setup.sh                         # Zero-prerequisite provisioning CLI and remote bootstrapper
├── Makefile                         # Declarative task runner (install, system, uninstall, lint, test, check)
├── .mise.toml                       # Mise toolchains (Java, Node, Go, Python, Rust, Lean 4, Terraform, CLIs)
├── AGENTS.md                        # Core architecture invariants and agent workflow guide
├── CONTRIBUTING.md                  # Maintainer layout, Makefile targets, recipes, and PR standards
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
├── docs/                            # User guides, reference tables, and deep architectural specs
│   ├── ide-guide.md                 # End-user IDE and AI workspace How-to guide
│   ├── customization.md             # End-user themes, terminals, and local hooks guide
│   ├── reference.md                 # Unified CLI, keybinding, shortcut, and toolchain lookup reference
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

## Common contributor workflows

Follow these steps when extending the repository:

- **Add a managed dotfile**: Place the file or directory in `dotfiles/`. `setup/modules/10-dotfiles.sh` auto-discovers
  and symlinks it into `$HOME` (backing up existing physical directories to `.bak.<timestamp>`), and
  `setup/modules/99-uninstall.sh` unlinks it cleanly. Add coverage in `tests/test-dotfiles.sh`.
- **Add a standalone CLI utility**: Place an executable script (`#!/bin/bash`, `set -euo pipefail`, supporting `-h` and
  `--help`) in `bin/`, keeping private Python modules inside `libexec/`. Document its flags in
  [docs/reference.md](docs/reference.md#standalone-utilities) and add tests in `tests/test-bin.sh`.
- **Add a provisioning stage**: Create `setup/modules/<NN>-<feature>.sh` (such as `setup/modules/80-custom.sh`)
  sourcing helpers from `$SETUP_DIR/lib/`, honor `DRY_RUN`, `OS`, and `ARCH`, wire it into `setup.sh`, and assert it in
  `tests/test-system-setup.sh`.
- **Add or update a Mise toolchain**: Declare `"lts"` or `"latest"` in `.mise.toml`, update
  [docs/reference.md](docs/reference.md#developer-toolchains-and-modern-cli-suite) and `tests/test-system-setup.sh`,
  and run `make check`.
- **Add or update a built-in color theme**: Edit or add `colors/themes/<slug>.theme`, run `make sync-themes`
  (`./bin/theme --sync-assets`) to synchronize derived theme files and documentation catalogs, and run `make check`.

## Architecture specifications and code standards

Consult the domain specifications before modifying core subsystems:

- [docs/ide-architecture.md](docs/ide-architecture.md): Single-window Tmux geometry, exact session targeting, Neovim
  MsgPack-RPC ownership, lazy switcher docking, hook-only AI state, and portable shell parity.
- [docs/color-architecture.md](docs/color-architecture.md): Solarized Dark 14-slot palette, Pillars I to IX,
  Tree-sitter queries, and standalone Sublime syntax rules.
- [docs/writing-style.md](docs/writing-style.md): Diátaxis hierarchy, Dual Representation, Non-Accretion, and
  typography rules.
- [AGENTS.md](AGENTS.md) and [.agents/rules/monospace-tui.md](.agents/rules/monospace-tui.md): Core invariants, POSIX
  `sh` boundary rules, and Monospace Design TUI (`mono-tui v0.2.5`) overrides.

## Pull request checklist

Before opening a pull request:

1. Run `make check` and confirm every static linter and test suite passes.
2. Confirm zero personal usernames or employer-internal hostnames appear in `git diff`.
3. Update both conceptual prose (`docs/ide-guide.md` or `docs/customization.md`) and lookup tables (`docs/reference.md`)
   whenever adding or changing flags, shortcuts, or environment variables.
4. Write imperative commit subjects targeting 50 characters (hard cap 72) with 72-column wrapped bodies, and keep pull
   request descriptions lean with `## Summary` and `## Verification` sections.
