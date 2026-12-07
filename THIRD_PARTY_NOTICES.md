# Third-party notices and attributions

`home-settings` is licensed under the MIT License ([LICENSE](LICENSE)), except for specific vendored reference
documents governed by their own upstream license below. This file records third-party works bundled or adapted in this
repository alongside upstream color palette credits.

## Vendored specifications excluded from the MIT License

The three Monospace Design TUI specification documents below are included verbatim without modification for local
design audits and remain governed by their upstream license rather than the repository MIT License:

- **Files**: `.agents/skills/mono-tui-design/references/standard.md`,
  `.agents/skills/mono-tui-design/references/rendering.md`, and `.agents/skills/mono-tui-design/references/patterns.md`.
- **Upstream project**: [Monospace Design TUI](https://github.com/coreyt/monospace-design-tui) (`mono-tui v0.2.5`) by
  Corey Thompson.
- **License**: [Creative Commons Attribution-ShareAlike 4.0 International (CC BY-SA 4.0)](https://creativecommons.org/licenses/by-sa/4.0/).
- **Modifications**: None. Repository-specific overrides live separately in
  [monospace-tui.md](.agents/rules/monospace-tui.md).

## Adapted third-party files under the MIT License

The files listed below incorporate or adapt upstream MIT-licensed works and retain their original copyright and
permission notices.

### Sublime Text default syntax definitions

`syntaxes/C.sublime-syntax`, `syntaxes/C++.sublime-syntax`, and `syntaxes/Go.sublime-syntax` are adapted from
[sublimehq/Packages](https://github.com/sublimehq/Packages) to align token scopes with the repository color contract.

```text
The MIT License (MIT)

Copyright (c) Sublime HQ Pty Ltd and contributors

Permission is hereby granted, free of charge, to any person obtaining a copy
of this software and associated documentation files (the "Software"), to deal
in the Software without restriction, including without limitation the rights
to use, copy, modify, merge, publish, distribute, sublicense, and/or sell
copies of the Software, and to permit persons to whom the Software is
furnished to do so, subject to the following conditions:

The above copyright notice and this permission notice shall be included in all
copies or substantial portions of the Software.

THE SOFTWARE IS PROVIDED "AS IS", WITHOUT WARRANTY OF ANY KIND, EXPRESS OR
IMPLIED, INCLUDING BUT NOT LIMITED TO THE WARRANTIES OF MERCHANTABILITY,
FITNESS FOR A PARTICULAR PURPOSE AND NONINFRINGEMENT. IN NO EVENT SHALL THE
AUTHORS OR COPYRIGHT HOLDERS BE LIABLE FOR ANY CLAIM, DAMAGES OR OTHER
LIABILITY, WHETHER IN AN ACTION OF CONTRACT, TORT OR OTHERWISE, ARISING FROM,
OUT OF OR IN CONNECTION WITH THE SOFTWARE OR THE USE OR OTHER DEALINGS IN THE
SOFTWARE.
```

### Powerlevel10k prompt configuration template

`dotfiles/.p10k.zsh` adapts the generated prompt configuration template from
[romkatv/powerlevel10k](https://github.com/romkatv/powerlevel10k).

```text
MIT License

Copyright (c) 2019 Roman Perepelitsa

Permission is hereby granted, free of charge, to any person obtaining a copy
of this software and associated documentation files (the "Software"), to deal
in the Software without restriction, including without limitation the rights
to use, copy, modify, merge, publish, distribute, sublicense, and/or sell
copies of the Software, and to permit persons to whom the Software is
furnished to do so, subject to the following conditions:

The above copyright notice and this permission notice shall be included in all
copies or substantial portions of the Software.

THE SOFTWARE IS PROVIDED "AS IS", WITHOUT WARRANTY OF ANY KIND, EXPRESS OR
IMPLIED, INCLUDING BUT NOT LIMITED TO THE WARRANTIES OF MERCHANTABILITY,
FITNESS FOR A PARTICULAR PURPOSE AND NONINFRINGEMENT. IN NO EVENT SHALL THE
AUTHORS OR COPYRIGHT HOLDERS BE LIABLE FOR ANY CLAIM, DAMAGES OR OTHER
LIABILITY, WHETHER IN AN ACTION OF CONTRACT, TORT OR OTHERWISE, ARISING FROM,
OUT OF OR IN CONNECTION WITH THE SOFTWARE OR THE USE OR OTHER DEALINGS IN THE
SOFTWARE.
```

## Community color palette credits

The classic palettes in `colors/themes/*.theme` and their generated derivatives implement established open-source color
schemes. Each palette family is credited below:

| Palette family | Upstream project | License |
| :--- | :--- | :--- |
| Solarized (Dark and Light) | [altercation/solarized](https://github.com/altercation/solarized) by Ethan Schoonover | MIT |
| Catppuccin (Latte and Mocha) | [catppuccin/catppuccin](https://github.com/catppuccin/catppuccin) | MIT |
| Dracula | [dracula/dracula-theme](https://github.com/dracula/dracula-theme) | MIT |
| Everforest | [sainnhe/everforest](https://github.com/sainnhe/everforest) | MIT |
| Gruvbox (Dark and Light) | [morhetz/gruvbox](https://github.com/morhetz/gruvbox) | MIT |
| Kanagawa | [rebelot/kanagawa.nvim](https://github.com/rebelot/kanagawa.nvim) | MIT |
| Nord | [nordtheme/nord](https://github.com/nordtheme/nord) | MIT |
| OneDark | [atom/one-dark-syntax](https://github.com/atom/one-dark-syntax) | MIT |
| Rosé Pine (Main and Dawn) | [rose-pine/rose-pine-theme](https://github.com/rose-pine/rose-pine-theme) | MIT |
| Tokyo Night | [folke/tokyonight.nvim](https://github.com/folke/tokyonight.nvim) | Apache-2.0 |

## External tools fetched at install time

The Go CLI (`go.mod`) and internal Python library (`libexec/theme_lib/`) carry zero external library dependencies.
External runtimes, plugins, shells, and fonts referenced in `setup.sh`, `.mise.toml`, and
`dotfiles/.config/nvim/lazy-lock.json` — including Mise, Neovim plugins, Oh My Zsh, Powerlevel10k, and MesloLGS Nerd
Font Mono (SIL Open Font License 1.1) — are downloaded directly from upstream sources during local installation rather
than redistributed inside this repository.
