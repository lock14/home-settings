# Security policy

This policy explains which versions of `home-settings` receive security updates, how to report vulnerabilities
privately, and what security boundaries govern workstation provisioning.

## Supported versions

Security fixes apply to the `main` branch and the latest `v*` tagged release when published:

| Version | Supported |
| :--- | :--- |
| `main` branch | Yes |
| Latest `v*` release | Yes |
| Older releases | No |

## Reporting a vulnerability

Report suspected security vulnerabilities privately rather than opening a public GitHub issue.

1. Open a private security advisory at
   [GitHub Security Advisories](https://github.com/lock14/home-settings/security/advisories/new).
2. Include the affected script, Go package, or dotfile path, target OS and shell version, minimal reproduction steps,
   and estimated impact.
3. Expect an initial acknowledgment within 7 days and coordinated disclosure once a fix is verified.

## Provisioner security boundaries

`home-settings` executes shell and Go tooling on developer workstations and enforces three defensive boundaries:

- **Inspect before execution**: Review `setup.sh` before running the remote one-liner, or clone the repository locally
  and run `./setup.sh --dry-run` to preview every planned change before modifying files.
- **Minimal privilege scope**: `make install` (`./setup.sh --user`) runs entirely in user space without `sudo`.
  Elevated privileges are used only for native OS package installation under `make system` (`./setup.sh`).
- **Untracked local secrets and hooks**: Keep private hostnames, credentials, and machine-local rules outside tracked
  files using `${XDG_CONFIG_HOME:-$HOME/.config}/ide/links.sh`, `${XDG_CONFIG_HOME:-$HOME/.config}/zsh/p10k.local.zsh`,
  `~/.aliases.d/*.sh`, and `~/.environment-variables.d/*.sh`.
