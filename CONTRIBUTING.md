# Contributing to home-settings

Thank you for contributing to `home-settings`. This guide covers the repository layout, local verification targets,
common extension workflows, and pull request standards. For end-user documentation, see [README.md](README.md) and
[docs/reference.md](docs/reference.md).

## Prerequisites and verification targets

Contributors need `bash` (4+), `zsh`, `git`, `python3` (3.9+), `shellcheck`, and `tmux` to run the full lint and test
suites locally. Every script enforces `set -euo pipefail` for fail-fast safety.

| Target | Command | Purpose |
| :--- | :--- | :--- |
| Build Go CLIs | `make build` | Compile native zero-dependency Go binaries (`.build/ide`) from `cmd/` and `internal/` |
| User install | `make install` | Install dotfiles, `bin/` utilities, fonts, plugins, and Mise tools without `sudo` (`./setup.sh --user`) |
| Full system install | `make system` | Provision native OS packages and the user environment (`./setup.sh`, requires `sudo`) |
| Uninstall | `make uninstall` | Remove managed symlinks, fonts, and binaries (`./setup.sh --uninstall`) |
| Theme asset sync | `make sync-themes` | Regenerate `.tmTheme`, `btop`, Ghostty, standalone Vim and Bash tables, and doc catalogs from `colors/themes/*.theme` |
| Go formatting | `make format` | Format all Go source files under `cmd/` and `internal/` with `gofmt -s` |
| Format check | `make format-check` | Verify Go source files under `cmd/` and `internal/` match `gofmt -s` |
| Module hygiene | `make tidy-check` | Verify `go.mod` is valid, tidy, and free of external dependencies |
| Static lint | `make lint` | Run `./tests/lint.sh` across shell syntax, ShellCheck, Python 3.9+ AST, `pyright`, `gofmt`, `go vet`, `revive`, doc and keybind parity, and theme sync (`STRICT_LINT=1` enforces `shellcheck --severity=info`, `gofmt`, `pyright`, and `revive`) |
| Full test suite | `make test` | Run `./tests/run.sh` in parallel across all 12 domain suites (`18` Go `-race -shuffle=on` packages, `21` Python unit tests in `tests/py/`, and `822+` shell, Zsh, and IDE fleet assertions with `-race` `.build/ide` test builds and an explicit `SKIPPED` counter) |
| Go benchmarks | `make bench` | Run Go micro-benchmarks with allocation tracking (`-benchmem`) |
| Targeted suite | `make test-<suite>` | Run a single suite (`make test-go`, `make test-py`, `make test-system-setup`, `make test-dotfiles`, `make test-bin`, `make test-theme`, `make test-ide-fleet`, `make test-env`, `make test-zsh`, `make test-completions`, `make test-vim`, or `make test-fonts`) |
| Full verification | `make check` | Run `format-check`, `tidy-check`, `lint`, `test`, and personal path hygiene checks |
| Clean artifacts | `make clean` | Remove local `.build/` compiled binaries |
| Help | `make help` | Print available `Makefile` targets (default when running bare `make`) |

## Repository architecture and layout

The repository separates user entrypoints and utilities from internal libraries, installer modules, dotfiles, themes,
and automated tests:

```text
home-settings/
├── LICENSE                          # MIT License governing repository code and dotfiles
├── THIRD_PARTY_NOTICES.md           # Third-party license notices (CC BY-SA 4.0 mono-tui, MIT syntaxes, palettes)
├── SECURITY.md                      # Private vulnerability reporting and provisioner security boundaries
├── CODE_OF_CONDUCT.md               # Contributor Covenant v2.1 community standards
├── .github/                         # CI, CodeQL security workflows, Dependabot, and issue or PR templates
├── setup.sh                         # Zero-prerequisite provisioning CLI and remote bootstrapper
├── Makefile                         # Declarative task runner (install, system, uninstall, lint, test, check)
├── .mise.toml                       # Mise toolchains (Java, Node, Go, Python, Rust, Lean 4, Terraform, CLIs)
├── mise.lock                        # Lockfile pinning Mise tool versions across Linux and macOS targets
├── go.mod                           # Zero-dependency Go module for native compiled CLI binaries
├── revive.toml                      # Strict Go static analysis rules (20 rules, 120-column limit)
├── AGENTS.md                        # Core architecture invariants and agent workflow guide
├── CONTRIBUTING.md                  # Maintainer layout, Makefile targets, recipes, and PR standards
│
├── cmd/ide/                         # Compiled Go entrypoint for bin/ide (built into .build/ide)
├── internal/                        # Zero-dependency Go packages backing bin/ide (layout, fleet, tmux, vcs, RPC, links)
│
├── bin/                             # Pure standalone Unix utilities (symlinked 1:1 to ~/.local/bin/)
│   ├── gen-passwd                   # Password generator with custom character sets
│   ├── gnome-terminal-solarized     # GNOME Terminal TrueColor profile provisioner
│   ├── ide                          # Thin launcher executing compiled Go .build/ide workspace orchestrator
│   ├── macos-terminal-solarized     # macOS Terminal.app TrueColor profile provisioner
│   ├── repeat-until-success         # Command retry loop with configurable delay
│   ├── sum                          # High-performance AWK number summation and stats
│   ├── theme                        # Multi-theme color scheme manager with interactive fzf preview
│   └── update-system                # Cross-platform system package, Snap, Flatpak, and toolchain updater
│
├── libexec/                         # Private Python 3.9+ packages backing bin/ utilities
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
    ├── py/                          # Python unit tests (21 tests) and modular tests/py/ide_fleet/ unittest suite
    ├── fixtures/sample-code/        # Polyglot sample files for bat, Vim, and Neovim syntax tests
    └── test-*.{sh,zsh}              # 12 domain test suites (822+ shell, Zsh, and fleet assertions)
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

## Code of conduct, security, and licensing

Participation in this repository is governed by [CODE_OF_CONDUCT.md](CODE_OF_CONDUCT.md). Report suspected security
vulnerabilities privately by following [SECURITY.md](SECURITY.md) rather than opening a public issue. Contributions to
repository source code and documentation are accepted under the MIT License ([LICENSE](LICENSE)); third-party
attributions and the CC BY-SA 4.0 scope for vendored `mono-tui` reference files are documented in
[THIRD_PARTY_NOTICES.md](THIRD_PARTY_NOTICES.md).
