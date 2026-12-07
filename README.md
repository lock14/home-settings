# home-settings

[![CI](https://github.com/lock14/home-settings/actions/workflows/ci.yml/badge.svg)](https://github.com/lock14/home-settings/actions/workflows/ci.yml)
[![License: MIT](https://img.shields.io/badge/License-MIT-blue.svg)](LICENSE)

`home-settings` sets up a ready-to-use terminal, AI coding workspace, code editor, shell prompt, color themes, and
developer runtimes in one command. It works across modern Unix workstations:

- **Debian-based Linux**: Ubuntu 22.04+ and 24.04+ LTS, Debian 12+, Pop!_OS, and Linux Mint.
- **RHEL-based Linux**: Fedora 38+ and 40+, RHEL 9+, CentOS Stream, Rocky Linux, and AlmaLinux.
- **macOS**: Sonoma and Sequoia on Apple Silicon and Intel.

Host machines need `bash` (4+), `git`, `curl`, and `sudo` for optional system packages. [Mise](https://mise.jdx.dev/)
installs language runtimes and CLI tools cleanly inside your home directory.

## Quick start

Install with the remote one-liner on a new machine, or clone the repository first to preview or customize the setup.

### One-command install (new machines)

Run the remote bootstrapper in Bash without cloning first, or clone the repository below to inspect `setup.sh` and
preview changes with `./setup.sh --dry-run` before running it:

```bash
curl -fsSL https://raw.githubusercontent.com/lock14/home-settings/main/setup.sh | bash
```

### Install from a local clone

Clone the repository and pick the install mode that fits your machine:

```bash
git clone https://github.com/lock14/home-settings.git
cd home-settings

# Preview every planned change without modifying files
./setup.sh --dry-run

# User-only install (dotfiles, fonts, themes, and tools; no sudo required)
make install

# Full workstation install with native OS packages (requires sudo)
make system
```

Pass optional flags directly to `./setup.sh` when you want desktop apps (`./setup.sh --gui`), a different starting color
theme (`./setup.sh --theme nord`), or clean removal (`make uninstall`). See
[Installation options](docs/reference.md#installation-options) for every flag.

## Your first 5 minutes

After installation finishes, open a new terminal window and try these three workflows.

### 1. Launch an AI and code workspace

Run `ide` inside any project folder (or pass a folder name such as `ide my-app`) to open a side-by-side AI assistant,
code editor, and terminal in one window. Memorize five shortcuts on day one:

| Shortcut | Action |
| :--- | :--- |
| `Alt+h/j/k/l` | Move focus left, down, up, or right between panes |
| `Alt+a`, `Alt+e`, or `Alt+t` | Jump straight to the AI assistant, editor, or terminal (press again to bounce back) |
| `Alt+w` | Open the project switcher to browse, preview, or switch active workspaces |
| `Alt+?` | Open the built-in keyboard cheatsheet popup anytime |
| `Alt+q` | Quit the workspace safely after checking for unsaved files |

Standard terminal shortcuts (`Ctrl+L` clear screen, `Ctrl+C` cancel, `Ctrl+K` cut line) and editor commands (`:q`,
`:wq`) keep their normal behavior. Read [docs/ide-guide.md](docs/ide-guide.md) when you are ready for multi-project
switching, file exploration, and sending code to your AI assistant.

### 2. Pick a color theme

Run `theme` with no arguments to open an interactive color picker with a live preview of syntax colors, diffs, and your
prompt. Press `Enter` to apply your choice across your terminal, editor, multiplexer, and CLI tools at once.

- Run `theme <name>` (such as `theme solarized-light` or `theme nord`) to switch directly.
- Run `theme --holiday` to switch to the nearest U.S. holiday palette.
- Choose from 22 built-in themes (14 classic developer palettes and 8 holiday palettes) or scaffold your own with
  `theme --create <name>`.

Read [docs/customization.md](docs/customization.md) to browse all themes, configure terminal apps, or add personal
shell hooks.

### 3. Move faster in the terminal

Your single-line shell prompt shows your current folder, Git branch, modified status, and clickable pull or merge
request links without slowing down prompt redraws. Four everyday shortcuts speed up navigation:

| Shortcut | What it does |
| :--- | :--- |
| `z <folder>` or `zi` | Jump directly to frequently visited folders (or pick interactively with a tree preview) |
| `b <file>` | View a file with line numbers and syntax highlighting (`cat` stays untouched) |
| `el` or `et` | List files with Git status and icons (`el`), or display a directory tree (`et`) |
| `Ctrl+R` | Fuzzy search your command history across Zsh and Bash |

## Documentation map

Each guide below focuses on one stage of working with `home-settings`:

| Goal | Document |
| :--- | :--- |
| Master the `ide` workspace, multi-project switcher, Neovim editor, and AI workflows | [IDE and AI workspace guide](docs/ide-guide.md) |
| Switch or create themes, configure terminal emulators, and add personal overrides | [Themes and customization guide](docs/customization.md) |
| Look up any installer flag, keybinding, Git alias, installed tool, or `bin/` command | [Complete CLI and shortcut reference](docs/reference.md) |
| Explore the repository layout, `Makefile` targets, tests, and contributor workflows | [Contributing guide](CONTRIBUTING.md) |

## Troubleshooting

- **Icons display as empty boxes or question marks**: Select `MesloLGS Nerd Font Mono` in your terminal font settings,
  or set `IDE_NERD_FONTS=0` when connecting from an unprovisioned terminal.
- **Forgot a workspace or editor shortcut**: Press `Alt+?` (or run `ide keys`) from anywhere inside an IDE workspace to
  open the on-screen cheatsheet.
- **Want to preview or undo changes safely**: Run `./setup.sh --dry-run` before installing, or run `make uninstall`
  (`./setup.sh --uninstall`) to remove managed symlinks, fonts, and binaries.
- **Colors look washed out or flat over SSH**: Confirm your local terminal advertises TrueColor (`COLORTERM=truecolor`)
  and forwards it over SSH, or switch to a supported terminal such as Ghostty.
- **Terminal shortcuts feel unfamiliar in a workspace**: `Ctrl` shortcuts stay inside the focused app, while `Alt`
  shortcuts control `ide` panes and workspaces so nothing hijacks normal shell typing.

## Contributing and architecture

Maintainers and contributors can find the repository directory map, `Makefile` verification targets, and extension
recipes in [CONTRIBUTING.md](CONTRIBUTING.md). Community standards and private vulnerability reporting live in
[CODE_OF_CONDUCT.md](CODE_OF_CONDUCT.md) and [SECURITY.md](SECURITY.md). Deep design specifications live in
[docs/ide-architecture.md](docs/ide-architecture.md),
[docs/color-architecture.md](docs/color-architecture.md), and
[docs/writing-style.md](docs/writing-style.md).

## License

`home-settings` is licensed under the MIT License ([LICENSE](LICENSE)), except for the three verbatim `mono-tui`
reference documents under `.agents/skills/mono-tui-design/references/` which remain licensed under CC BY-SA 4.0. See
[THIRD_PARTY_NOTICES.md](THIRD_PARTY_NOTICES.md) for third-party license notices and palette attributions.

This is a personal project. The views, code, and opinions expressed here are my own and do not represent those of my
current or past employers.
