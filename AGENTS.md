# Agent guidelines and repository architecture for home-settings

This repository provides automated workstation provisioning, dotfiles, shell environments, and developer toolchains for
modern Unix systems. Supported platforms include Debian-based Linux (Ubuntu, Debian, and Pop!_OS), RHEL-based Linux
(Fedora, RHEL, CentOS Stream, and Rocky Linux), and macOS.

Every AI agent modifying this repository must follow the invariants below and consult the domain specifications in
`docs/` and `.agents/` for subsystem work:

- [Visual precision and semantic color architecture](docs/color-architecture.md): Solarized Dark 14-slot palette,
  multi-theme rules, universal semantic color contract, Pillars I to IX, and Tree-sitter or Sublime syntax rules.
- [IDE workspace, multiplexer, and portable shell architecture](docs/ide-architecture.md): Single-window Tmux geometry,
  exact session targeting, single-server Neovim RPC, lazy switcher docking, hook-only AI state, and portable shells.
- [Monospace TUI design standard and project rules](.agents/rules/monospace-tui.md): Native responsive
  `90`-column versus `80×24` breakpoints, width-fitted `fzf` bars, calm `BASE01` borders, 4-tier color degradation, and
  Nerd Font fallback (paired with [mono-tui-design](.agents/skills/mono-tui-design/SKILL.md) and
  [mono-tui-audit](.agents/skills/mono-tui-audit/SKILL.md)).
- [Documentation architecture and technical writing style](docs/writing-style.md): Diátaxis hierarchy, Inverted
  Pyramid prose, dual representation, non-accretion, typography restraint, and commit or PR rules.

## 1. Non-negotiable core invariants and guardrails

| Rule | Invariant | Description |
| :--- | :--- | :--- |
| Never | No hardcoded personal paths | Never commit paths containing personal usernames (`/home/<user>/`, `/Users/<user>/`, or Windows profiles). Always use `$HOME`, `${XDG_DATA_HOME:-$HOME/.local/share}`, `${XDG_CONFIG_HOME:-$HOME/.config}`, or `${XDG_CACHE_HOME:-$HOME/.cache}`. |
| Never | No employer-internal names in tracked files | This repository is public. Never commit internal hostnames, short links, monorepo paths, or internal product names in tracked files. Keep machine-specific hooks in untracked `${XDG_CONFIG_HOME:-$HOME/.config}/ide/links.sh` (`$IDE_LINK_RULES`) and `${XDG_CONFIG_HOME:-$HOME/.config}/zsh/p10k.local.zsh`. |
| Never | No blind error suppression | Never redirect `stderr` to `/dev/null` or set blanket quiet flags (`MISE_QUIET=1`) in shell startup files (`.zshenv-addendum`, `.zshrc-addendum`, `.bashrc-addendum`) or orchestrators. Resolve root causes directly. |
| Never | No default heavy daemons or GUI apps | Database daemons (PostgreSQL, MariaDB) and GUI apps (Chrome, Ghostty, VS Code) stay opt-in (`--db`, `--gui`). Install only client CLIs by default. |
| Never | No hardcoded dotfile arrays in setup | Never hardcode dotfile path lists in `setup.sh`. `setup/modules/10-dotfiles.sh` auto-discovers and mirrors everything in `dotfiles/`. |
| Never | No redundant standard Git aliases | Standard Git aliases (`ga`, `gst`, `gco`, `gd`, `gb`, `gl`, `gp`) come from Oh-My-Zsh's `git` plugin. Keep `.aliases` pruned to default `jj` workflows (`jst`, `jl`, `jla`, `jd`, `jn`, `jdesc`, `jsq`, `jrb`, `jundo`, `jup`, `jtug`, `jpush`, `jws`) and custom Git fallback workflows (`gcommit`, `gamend`, `gpush`, `gpushf`, `gpull`, `gup`, `gsync`, `guser-branch`, `gprune`, and `gpurge`). |
| Never | No Starship or frozen `gitstatusd` prompt | Use single-line Powerlevel10k Solarized Dark (`POWERLEVEL9K_DISABLE_GITSTATUS=true` in `.p10k.zsh`) with single-fork `git --no-optional-locks status --porcelain=v2 --branch` and async OSC 8 `<branch>@<N>` links (see [docs/ide-architecture.md](docs/ide-architecture.md#links-inline-images-clipboard-and-portable-shell-parity)). |
| Never | No end-of-life Java releases | Provision only active Java LTS releases (17, 21, 25 LTS) via `.mise.toml` (`java = "lts"`). Never use Java 8 or 11. |
| Never | No nested directory symlinks or in-place font unlinking | Back up physical directories (`.bak.<timestamp>`) before `ln -sfn` via `setup/lib/symlink.sh`. Install `MesloLGS Nerd Font Mono` v3.3.0+ via atomic `mv -f` from `$cached.tmp.$$.$BASHPID`, never raw `rm -f` under active terminal servers. |
| Never | No piped multi-kilobyte variables to commands that exit early | Under `set -euo pipefail`, `echo "$OUT" \| grep -q` triggers `SIGPIPE` (exit 141). Always use Bash here-strings (`grep -Fq "$pat" <<< "$OUT"`) or temp files. |
| Never | No Bashisms at POSIX sh boundaries | Never use Bash syntax (`>(...)`, `[[ ... ]]`, `<<<`, arrays, or `set -o pipefail`) inside `#!/bin/sh` dotfiles (`.environment-variables` and `env-defaults.sh`), `tmux` shell commands, AI hooks (`75-ai-hooks.sh`), or `Makefile` recipes. Pin `SHELL=/bin/sh` for `fzf` subprocesses and prefix `tmux display-popup` env assignments with `env`. Enforce `/bin/sh -n` and `shellcheck -s sh` in `tests/lint.sh`. |
| Never | No semantic color or syntax contract violations | Keep scope qualifiers and factory calls in neutral Base0, keep compound tokens unbroken, and omit Yellow or bold (`bold = false`) from Markdown headings and declarative configs. Preserve TOML `[table]` Blue versus `key =` Green, Magenta timestamps, and unremapped physical hues in classic daily driver themes (see [docs/color-architecture.md](docs/color-architecture.md)). |
| Never | No Tree-sitter, LSP, or headless Neovim traps | Guard contextual keywords, avoid `@none` resets, deduplicate `queries/` and `after/queries/` per language, and shield compound selectors at priority `>= 130`. Set `fg = "NONE"` on `DiagnosticUnderline*`, turn off remote `jsonls` or `yamlls` schemas, pin `nvim-treesitter` `main` via `50-nvim.sh`, and use `run_nvim_headless` instead of multi-line `-c` strings (see [docs/color-architecture.md](docs/color-architecture.md)). |
| Never | No root `Ctrl+hjkl` traps, guessed tmux targets, polling chrome, or SSH display spoofing | Keep `Ctrl+hjkl` inside Neovim splits (`Alt+hjkl` universal), keep IDE panes in one `ide` window with `_ide_park_<role>` parking and `@ide_socket` RPC, and target `tmux` via exact `=NAME` or `=NAME:`. Isolate `TMUX_TMPDIR` tests, transition AI state via hooks only with zero `#(...)` polling, never remap `:q`/`:wq`/`:qa`/`:wqa`, never hot-reload live servers from setup modules, and never probe local `:0` displays over SSH (see [docs/ide-architecture.md](docs/ide-architecture.md)). |
| Never | No feature accretion or typographic violations in docs | Integrate doc updates holistically into the 4-tier architecture and lookup tables without appending flat lists, bolding code or table keys, or using prose slashes, arrows, or Latin abbreviations (see [docs/writing-style.md](docs/writing-style.md)). |
| Always | Portable `.vimrc` and zero-dependency `.bashrc-addendum` parity | Keep `dotfiles/.vimrc` single-file and keep `dotfiles/.bashrc-addendum` with `dotfiles/.config/shell/` free of Python and Zsh dependencies (supporting built-in themes, shelf version control prompt, inline `Ctrl+r` history drawer, and lone-file degradation). |
| Always | Clean entrypoint, `cmd/`, `internal/`, `setup/`, `libexec/`, and XDG modular boundaries | Keep `setup.sh`, `Makefile`, `bin/ide`, `bin/theme`, `init.lua`, and top-level dotfiles thin with `set -euo pipefail` idempotency. Place zero-dependency Go `ide` packages in `cmd/ide/` and `internal/`, installer stages in `setup/modules/<NN>-<name>.sh`, Bash helpers in `setup/lib/*.sh`, and Neovim modules in `lua/solarized/*.lua`. Keep Python 3.9+ packages in `libexec/theme_lib/*.py` (`from __future__ import annotations`, XDG `PYTHONPYCACHEPREFIX`, zero `__pycache__`), Mise tools in `.mise.toml`, `mise.lock`, and `.mise/locks/` (guarded in `bin/update-system` via `HOME_SETTINGS_UPDATE_LOCK=1`), Oh-My-Zsh auto-updates disabled in `60-shell.sh`, and Go paths in XDG `GOPATH` and `GOCACHE`. |
| Always | Close every CI gap in local verification | Whenever CI, CodeQL, or a security scan catches an issue missed locally, add a deterministic test or linter rule covering that failure class before merging. |

## 2. Component matrix and associated test suites

| Component | Repository source | Target system location | Associated test file |
| :--- | :--- | :--- | :--- |
| Provisioning CLI and task facade | `setup.sh` and `Makefile` | Orchestrator (`./setup.sh`, `curl \| bash`, `make`) | `tests/test-system-setup.sh` |
| Installer libraries and stages | `setup/lib/*.sh` and `setup/modules/*.sh` (`00` through `99`) | Internal runtime for `setup.sh` and `bin/update-system` | `tests/test-system-setup.sh`, `tests/test-dotfiles.sh`, `tests/test-bin.sh` |
| Standalone CLI utilities | `bin/*` (`gen-passwd`, `gnome-terminal-solarized`, `ide`, `macos-terminal-solarized`, `repeat-until-success`, `sum`, `theme`, `update-system`) | `$HOME/.local/bin/` | `tests/test-bin.sh`, `tests/test-theme.sh`, `tests/test-ide-fleet.sh`, `tests/test-system-setup.sh` |
| Compiled Go IDE packages | `go.mod`, `cmd/ide/`, and `internal/*/` | Zero-dependency compiled `.build/ide` binary backing `bin/ide` and `ide vcs` | `make test-go`, `tests/test-ide-fleet.sh`, `tests/test-bin.sh` |
| Internal Python CLI packages | `libexec/{theme_lib,ai_hooks_lib}/*.py` | Private repository packages imported by `bin/theme`, terminal scripts, and `75-ai-hooks.sh` | `make test-py`, `tests/test-theme.sh`, `tests/test-bin.sh` |
| Declarative dotfiles and shell runtime | `dotfiles/` and `dotfiles/.config/shell/*.{sh,zsh}` | `$HOME/` and `${XDG_CONFIG_HOME:-$HOME/.config}/` | `tests/test-dotfiles.sh`, `tests/test-env.sh`, `tests/test-zsh.zsh`, `tests/test-completions.sh` |
| Neovim, Tree-sitter, and Vim | `dotfiles/.config/nvim/` (`init.lua`, `lua/solarized/*.lua`, `queries/`, `after/queries/`) and `dotfiles/.vimrc` | `${XDG_CONFIG_HOME:-$HOME/.config}/nvim/` and `$HOME/.vimrc` | `tests/test-vim.sh`, `tests/test-dotfiles.sh` |
| Themes, terminal profiles, and `bat` grammars | `colors/themes/*.theme`, `colors/*.tmTheme`, `colors/gnome-terminal-solarized.dconf`, `colors/Solarized-Dark.terminal`, `syntaxes/*.sublime-syntax` | `${XDG_CONFIG_HOME:-$HOME/.config}/bat/`, `dconf`, `Terminal.app` | `tests/test-theme.sh`, `tests/test-dotfiles.sh`, `tests/test-env.sh` |
| Polyglot toolchains and fonts | `.mise.toml` and `setup/modules/{30-fonts,40-mise}.sh` | `${XDG_CONFIG_HOME:-$HOME/.config}/mise/config.toml` and XDG or macOS fonts | `tests/test-system-setup.sh`, `tests/test-fonts.sh` |
| Monospace TUI rules and skills | `.agents/rules/monospace-tui.md`, `.agents/skills/mono-tui-design/`, `.agents/skills/mono-tui-audit/` | Scoped agent rules governing `bin/ide`, `internal/{ansi,keymap,keys,launcher,layout,preview,switcher,tty}/`, `libexec/theme_lib/{generators,preview}.py`, `dotfiles/.tmux.conf`, and `lua/solarized/{ide,plugins}.lua` | `tests/test-ide-fleet.sh`, `tests/test-bin.sh`, `tests/test-theme.sh`, `tests/test-vim.sh`, `tests/lint/{lint_docs,lint_keybinds}.py` |
| Test runners, static linters, and fixtures | `tests/run.sh`, `tests/lint.sh`, `tests/test-helper.sh`, `tests/lint/*.py`, `tests/py/`, `tests/fixtures/sample-code/*` | Verification and CI harness (`STRICT_LINT=1`, opt-in `IDE_TEST_RACE=1`, `SKIPPED` counter) | `tests/test-*.{sh,zsh}`, `tests/py/ide_fleet/` |

## 3. Step-by-step task recipes for agents

Follow these workflows when extending toolchains, CLI options, dotfiles, utilities, or documentation:

- **Adding or updating a toolchain**: Declare `"lts"` (when supported, such as `java` and `node`) or `"latest"` in
  `.mise.toml`, add distro client packages to `setup/modules/00-packages.sh` if needed, update assertions in
  `tests/test-system-setup.sh` and `docs/reference.md`, and run `make check`.
- **Adding a setup CLI option**: Parse the flag in `setup.sh`, implement `--dry-run` and live behavior in
  `setup/modules/<NN>-*.sh`, assert `--help` and `--dry-run` in `tests/test-system-setup.sh`, document the flag in
  `docs/reference.md`, and run `make check`.
- **Adding shell aliases, functions, or environment variables**: Edit `dotfiles/.config/shell/aliases-core.sh`,
  `functions.sh`, or `env-defaults.sh` (plus lone-file fallbacks for core `PATH` or XDG exports). Add coverage in
  `tests/test-zsh.zsh` or `tests/test-env.sh` and run `make check`.
- **Adding a managed dotfile**: Place the file or directory in `dotfiles/` (auto-mirrored by
  `setup/modules/10-dotfiles.sh` and unlinked by `setup/modules/99-uninstall.sh`, which preserves unmanaged
  `~/.vim/bundle` and `~/.vim/autoload`, verifies `10-meslo-nerd-font.conf` ownership, restores `ZSH_THEME="robbyrussell"`,
  and removes `.build/ide`, font cache, and `.mise/locks`), add assertions in `tests/test-dotfiles.sh`, and run
  `make check`.
- **Adding a standalone CLI utility**: Place an executable script (`#!/bin/bash` and `set -euo pipefail`, supporting
  `-h` and `--help`) in `bin/` (keep internal Python modules in `libexec/`), document it in `docs/reference.md`, add
  tests in `tests/test-bin.sh`, and run `make check`.
- **Adding a provisioning stage**: Create `setup/modules/<NN>-<feature>.sh` sourcing helpers from `$SETUP_DIR/lib/`,
  honor `DRY_RUN`, `OS`, and `ARCH`, wire it into `setup.sh`, and add tests in `tests/test-system-setup.sh`.
- **Adding or updating a built-in color theme**: Create or edit `colors/themes/<slug>.theme` (`THEME_CATEGORY`,
  `THEME_ORDER`, 16 hex slots, and optional `HOLIDAY_*` fields). Run `make sync-themes` (`./bin/theme --sync-assets`)
  to sync derived assets and catalog docs, then run `make check`.
- **Updating documentation**: Follow [docs/writing-style.md](docs/writing-style.md). Update user prose (`README.md`,
  `docs/ide-guide.md`, and `docs/customization.md`), lookup tables (`docs/reference.md`), and maintainer docs
  (`CONTRIBUTING.md`, `AGENTS.md`, and `docs/*-architecture.md`), then run `./tests/lint.sh`.

## 4. Anti-patterns and common traps

| Anti-pattern | Why it breaks | Correct implementation |
| :--- | :--- | :--- |
| Masking startup warnings (`2>/dev/null`) | Hides real syntax and configuration errors. | Fix root causes (`mise trust`, `mise install`). |
| Putting library directories inside `bin/` or shell loops in `Makefile` | Pollutes `$PATH` directories and hides shell logic from `shellcheck`. | Keep `bin/` strictly for user executables, Python packages in `libexec/`, installer scripts in `setup/`, and test or lint logic in `tests/`. |
| Inlining subsystem logic into entrypoints | Re-creates monolithic scripts and slows startup or lint isolation. | Keep `setup.sh`, `Makefile`, `bin/ide`, `bin/theme`, and `init.lua` thin. Place domain modules in `setup/`, `libexec/`, `lua/solarized/`, and `dotfiles/.config/shell/`. |
| Blind `ln -sfn` over existing directories | Creates nested symlinks (`~/.config/nvim/nvim`). | Use `link_dir` and `link_file` from `setup/lib/symlink.sh`. |
| Hardcoding distro Neovim or `$HOME/go` | Distro Neovim lags modern LSP APIs and default Go paths clutter `$HOME`. | Provision `neovim = "latest"` via `mise` and export XDG `GOPATH` and `GOCACHE`. |
| Polling `#(...)` scripts or screen-column link scraping | Causes `tmux` status stutters and breaks concealed Markdown link clicks. | Use pure-C `tmux` formats with event-driven `@ide_*` options and Tree-sitter AST link traversal. |
| Bashisms in `/bin/sh` hooks or `tmux` commands | `dash` on Debian and Ubuntu aborts parsing before running any branch and silently breaks clipboard copy and AI hooks. | Write pure POSIX `sh` at `/bin/sh` boundaries, pin `SHELL=/bin/sh` for `fzf`, and prefix `display-popup` env with `env`. Validate via `/bin/sh -n` and `shellcheck -s sh` in `tests/lint.sh`. |

## 5. Verification checklist and definition of done

Before concluding any task:

1. **Run static analysis and documentation lint**:

   ```bash
   make lint
   ```

   Executes `./tests/lint.sh` across `zsh -n`, `bash -n`, `/bin/sh -n` (including `.tmux.conf` and `75-ai-hooks.sh`),
   parallel `shellcheck`, `gofmt -s`, `go vet`, `revive`, `pyright`, and
   `tests/lint/{lint_python,lint_docs,lint_keybinds,lint_workflows}.py`.

2. **Run the automated test suite**:

   ```bash
   make test
   ```

   Executes `./tests/run.sh` across all 12 domain suites (`go`, `py`, `system-setup`, `dotfiles`, `bin`, `theme`,
   `ide-fleet`, `env`, `zsh`, `completions`, `vim`, and `fonts`). Pass a suite name such as `./tests/run.sh vim` during
   targeted iteration.

3. **Verify path hygiene and agent rule budget**: Inspect `git diff` to confirm zero personal paths or untracked
   artifacts exist. Keep `AGENTS.md` under 150 lines and 24 KB by placing deep subsystem prose in `docs/*.md` and
   `.agents/`.
