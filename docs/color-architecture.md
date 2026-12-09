# Visual precision and semantic color architecture

Every terminal emulator, shell prompt, file viewer, and editor uses Ethan Schoonover's Solarized Dark specification by
default in 24-bit TrueColor (`COLORTERM=truecolor`). A unified 14-slot semantic role contract (`base03` through `red`)
powers all built-in and custom user themes through `bin/theme` and `libexec/theme_lib/`.

<!-- BEGIN GENERATED THEME CATALOG -->
The repository ships 22 managed themes across two categories:

- **Classic daily driver themes (14)**: `solarized-dark`, `solarized-light`, `catppuccin-mocha`, `catppuccin-latte`,
  `gruvbox-dark`, `gruvbox-light`, `rose-pine`, `rose-pine-dawn`, `everforest-dark`, `tokyonight-night`,
  `kanagawa-wave`, `dracula`, `nord`, and `onedark`. These palettes preserve strict physical hue-to-slot alignment and
  monotonic `base03` through `base3` neutral ramps.
- **Major U.S. holiday themes (8)**: `new-years`, `valentines`, `st-patricks`, `easter`, `independence-day`,
  `halloween`, `thanksgiving`, and `christmas`. Each keeps AST token partitioning and pairwise separation so `GREEN`
  commands, `YELLOW` control flow, and `RED` errors never collide. Diff tints (`MIX_GREEN` and `MIX_RED`) keep green
  versus red polarity while foreground accents and prompt or Tmux emblems adopt each holiday's signature colors.
<!-- END GENERATED THEME CATALOG -->

## Solarized Dark 14-slot palette roles

The table below defines the 14 canonical color roles in `colors/themes/solarized-dark.theme`:

| Role | Color name | Hex code | Purpose and usage |
| :--- | :--- | :--- | :--- |
| Base background | `base03` | `#002B36` | Terminal background, Neovim background, bat background |
| Current line and alternate background | `base02` | `#073642` | CursorLine, selection background, line highlight |
| Comments and dim borders | `base01` | `#586E75` | Upright code comments, `eza` tree connectors (`xx=38;5;10`), and `bat` borders. Also styles window separators (`WinSeparator` and `VertSplit`), `FloatBorder`, Markdown delimiters, and unchecked `[ ]` task boxes |
| Subtle text | `base00` | `#657B83` | Secondary text, status indicators |
| Standard foreground and custom types | `base0` | `#839496` | Standard typed text, CLI arguments, struct fields, identifiers, and function calls (`printf()`, `.stream()`). Also styles custom domain types (`OrderRecord`, `Context`, `HashMap`), SQL relations, Markdown H5 and H6, and blockquote text |
| Subtle highlight and bold | `base1` | `#93A1A1` | Markdown Bold, Markdown H4, `CursorLineNr` (active line number on `base02`), delimiter match emphasis (`MatchParen`) |
| Control flow and jumps | `yellow` | `#B58900` | Uncontested execution pathways (`if`, `return`, `for`, `while`, `switch`, `case`, `select`, `defer`, `match`, `try`, and `throw`). Never used in Markdown headings or line numbers |
| Scaffolding and primitive types | `green` | `#859900` | Declarations (`package`, `func`, `fn`, `def`, `class`, `struct`, `interface`, `type`, `var`, `let`, and `const`). Also styles primitive scalars (`int`, `double`, `u64`, `usize`, `bool`, `void`), Python built-in types, `CREATE TABLE`, and SQL types (`VARCHAR`, `BIGINT`) |
| Routine declarations | `blue` | `#268BD2` | Function and method declarations (`func New...`, `fn find...`, `def __init__`), diff hunk headers (`@@ ... @@`), Markdown H2 |
| Aspects and modules | `violet` | `#6C71C4` | Decorators (`@dataclass`), annotations (`@Service`), attributes (`#[derive]`, `[[nodiscard]]`), `import`, `package main`, Markdown H3 |
| Strings and paths | `cyan` | `#2AA198` | String literals, file paths, raw backtick struct tags |
| Numbers, constants, and sentinels | `magenta` | `#D33682` | Numeric literals, booleans (`true`, `false`), `ALL_CAPS` and `iota` constants, sentinels (`nil`, `null`, `None`), and receivers (`this`, `self`) |
| Directives and preprocessor | `orange` | `#CB4B16` | Preprocessor macros (`#include`, `#define`), interpreter shebang (`#!/bin/bash`), Markdown H1 |
| Errors and diagnostics | `red` | `#DC322F` | Syntax errors, diagnostic warnings, diff deletions |

## Universal semantic color contract

Colors fulfill invariant domain roles across all programming languages, configuration formats, and tools:

| Palette color | Hex code | Universal semantic role | Manifestations across languages and tools |
| :--- | :--- | :--- | :--- |
| Solarized Yellow | `#B58900` | Uncontested control flow and jumps | Execution branches (`if`, `return`, `for`, `while`, `switch`, `case`, `select`, `defer`, `match`, `try`, `throw`, `yield`, `await`, and `CASE/WHEN`). Never used in Markdown headings, declarative configs, CSS, Java Properties, or Protocol Buffers |
| Solarized Green | `#859900` | Structural scaffolding, declarations, static primitive types, and diff additions | Declarations (`package`, `func`, `fn`, `def`, `class`, `struct`, `interface`, `var`, `let`, `const`, `typedef`, and `CREATE TABLE`) and primitive scalars (`int`, `double`, `u64`, `bool`, `void`, Python built-ins, and SQL `VARCHAR` or `BIGINT`). Also styles Protobuf schema keywords and scalars, JSON or YAML or TOML or Java Properties or Textproto keys, XML or HTML attribute names, CSS property names, `+` diff additions, and `[x]` tasks |
| Base0 Grey | `#839496` | Neutral ground, custom domain types, schemas, invocations, and operators | Custom domain types (`OrderRecord`, `Context`, `HashMap`, Protobuf `TelemetryBatch`), SQL relations, dynamic classes (`Callable`, `Union`, `ValueError`), and invocations (`printf()`, `.stream()`). Also styles CSS custom properties (`--color-base03`), CSS functions (`var()`, `oklch()`, `clamp()`), and attribute selectors (`[data-status="healthy"]`). Covers XML or HTML or TOML or Java Properties or Textproto delimiters, `${...}` interpolation references, Protobuf qualifiers (`common.v1.`), CDATA payloads, operators, scope qualifiers (`context.`, `std::`), shell sigils (`$`, `${`, `}`), Markdown H5 and H6, and blockquotes |
| Solarized Blue | `#268BD2` | Routine declarations and structural headers | Routine declarations (`func New...`, `fn find...`, `def __init__`, and Protobuf `rpc IngestBatch`). Also styles XML tags (`<deployment>`), TOML section headers (`[package]`, `[[rate_limits]]`), Textproto message headers (`recorded_at {`), CSS tag and class selectors (`body`, `.metric-card`), `@@ ... @@` hunk headers, Markdown H2, and `[!NOTE]` alerts |
| Solarized Violet | `#6C71C4` | Aspects, annotations, attributes, modules, and imports | Annotations and attributes (`@Service`, `@dataclass`, `#[derive]`, `[[nodiscard]]`), CSS pseudo-classes and pseudo-elements (`:root`, `::before`), and XML CDATA markers (`<![CDATA[`, `]]>`). Also styles `import`, `from`, `use`, `package main`, Protobuf `package` namespaces, Textproto extension and `Any` type URLs, `@module`, Markdown H3, and `[!IMPORTANT]` alerts |
| Solarized Magenta | `#D33682` | Constants, literals, hashes, sentinels, and receivers | Numbers (`1024`, `-12`, `0x10`, `0.15`), special floats (`inf`, `-inf`, `nan`), booleans (`true`, `false`), and sentinels (`nil`, `null`, `None`). Also styles TOML RFC 3339 timestamps (`2025-09-14T08:30:00Z`), Protobuf enum constants and tag numbers, CSS hex colors (`#002b36`), XML entities (`&amp;`), `ALL_CAPS` constants, hashes (`4b825dc`), and receivers (`this`, `self`) |
| Solarized Cyan | `#2AA198` | Strings, filesystem paths, struct tags, and format placeholders | String literals (`"Hello %s\n"`), diff and URL paths (`a/src/...`), Markdown link targets, and XML or Java Properties string values. Also styles raw backtick struct tags and format specifiers (`%s`, `:.4f`, `%d`) |
| Solarized Orange | `#CB4B16` | Directives, preprocessor macros, and shebangs | Preprocessor macros (`#define`, `#include`), interpreter shebangs (`#!/bin/bash`), and Protobuf `syntax` or `edition` directives. Also styles CSS at-rules (`@layer`, `@media`, `@container`, `@supports`), XML processing instructions (`<?xml ... ?>`) and `DOCTYPE`, Markdown H1, and `[!WARNING]` alerts |
| Base01 Dim | `#586E75` | Comments, subtle metadata, and structural delimiters | Upright code comments (`//`, `#`, `!`), `bat` borders, tree connectors, and shell autosuggestions. Also styles Markdown `#` heading markers, `>` quote markers, `\|` table borders, and unchecked `[ ]` tasks |

## Higher-order architectural pillars

Nine design pillars govern syntax highlighting, Tree-sitter queries, pushdown grammars, and filesystem styling across
all tools.

### Pillar I: 3-tier semantic color contract and canvas tranquility

Highlighting minimizes cognitive load and saccadic fatigue during code reading and review. Every color fills a fixed
semantic tier across all programming languages, configuration formats, and markup documents:

- **Tier 1: monotone ground (70 to 80% screen area) in Base0 and Base01**: Keeps high-frequency tokens visually calm
  in `#839496` and `#586E75`:
  - Identifiers, parameters, struct fields, and scope qualifiers (`context.`, `fmt.`, `std::`, and `boost::`).
  - Custom domain types (`OrderRecord`, `Context`, `HashMap`, `Instant`, and Java or Rust `String`) and generic type
    parameters (`T`).
  - Dynamic typing constructs (`Callable`, `Union`), runtime constructors (`Date`, `Object`, `Promise`, and `Error`),
    built-in exceptions (`ValueError`), SQL relations, and Terraform schema blocks.
  - Function invocations (`printf()`, `.stream()`), symbolic operators, brackets, delimiters, and upright comments.
- **Tier 2: structural anchors (15 to 20% screen area) in Green, Yellow, Blue, and Violet**: Frames program topology:
  - **Solarized Green** (`#859900`): Structural declarations (`package`, `func`, `fn`, `def`, `class`, `struct`,
    `interface`, `var`, `let`, `const`, `typedef`, and `CREATE TABLE`). Also covers word operators (`sizeof`, `alignof`,
    `static_assert`) and primitive scalars (`int`, `double`, `u64`, `bool`, `void`, SQL `VARCHAR`, and Python built-ins).
  - **Solarized Yellow** (`#B58900`): Uncontested control flow and jumps (`if`, `else`, `return`, `for`, and `while`,
    plus `switch`, `case`, `defer`, `match`, `try`, `throw`, `yield`, `await`, and `CASE/WHEN`). Reserving Yellow
    exclusively for execution branches keeps jump points immediately visible without competition from types or headings.
  - **Solarized Blue** (`#268BD2`): Routine declarations (`func New...`, `fn find...`, `def __init__`, `cleanup() {`),
    diff hunk headers (`@@ ... @@`), and Markdown H2 headings.
  - **Solarized Violet** (`#6C71C4`): Annotations, decorators, and attributes (`@Service`, `@dataclass`, `#[derive]`,
    `[[nodiscard]]`). Also covers module and import statements (`import`, `use`, `package main`, `@module`) and Markdown
    H3 headings.
- **Tier 3: values and directives (5 to 10% screen area) in Cyan, Magenta, and Orange**: Distinguishes literal values
  and compiler meta-instructions:
  - **Solarized Cyan** (`#2AA198`): String literals, paths, and escape sequences. Also covers format specifiers (`%s`,
    `\n`), raw backtick struct tags, and Markdown link targets.
  - **Solarized Magenta** (`#D33682`): Numeric literals, booleans, named `ALL_CAPS` or `iota` constants, and regular
    expression bodies (`/^\/health[z]?$/`). Also covers host globals (`console`, `process`, `globalThis`, `window`,
    `document`) and sentinels (`nil`, `null`, `None`, `std::nullopt`, `_`, `this`, `self`).
  - **Solarized Orange** (`#CB4B16`): Preprocessor directives (`#define`, `#include`), interpreter shebangs
    (`#!/bin/bash`), and Markdown H1 titles.

Language-specific extensions preserve the same three tiers across declarative formats and UI chrome:

- **TOML topology and timestamps**: Section headers (`[table]`, `[[array]]`) take Blue (`#268BD2`) while mapping keys
  (`port =`, `pool.min_size =`) take Green (`#859900`). Enclosing brackets, dots, and equals signs stay in Base0 Grey.
  Unquoted RFC 3339 timestamps (`2025-09-14T08:30:00Z`, `17:45:00`) take Magenta (`#D33682`), separate from Cyan
  strings.
- **XML and HTML markup**: Element tag names take Blue (`#268BD2`), while attribute names (`xmlns`, `id`, `class`, and
  `data-status`) take Green (`#859900`). Attribute strings take Cyan (`#2AA198`), and tag delimiters (`<`, `>`, `</`,
  `/>`) stay in Base0 Grey.
- **CSS style sheets**: At-rules (`@layer`, `@media`, `@container`, `@supports`) take Orange (`#CB4B16`) and selectors
  (`body`, `*`, `.card-grid`, `#dashboard-grid`) take Blue (`#268BD2`). Pseudo-classes and pseudo-elements (`:root`,
  `:hover`, `::before`) take Violet (`#6C71C4`), while property names take Green (`#859900`). Dimensions and hex colors
  (`#002b36`) take Magenta (`#D33682`) and attribute strings take Cyan (`#2AA198`). Custom properties
  (`--color-base03`), CSS functions (`var()`, `oklch()`, `clamp()`), units (`px`), and attribute names
  (`["@tag.attribute.css"]`) stay in Base0 Grey, with leaf selector overrides at priority `>= 130`.
- **Java Properties**: Property keys (`spring.application.name`, `server.port`) take Green (`#859900`), numbers and
  booleans take Magenta (`#D33682`), strings and escapes take Cyan (`#2AA198`), and comments (`#`, `!`) take Base01.
  Delimiters (`=`, `:`) and `${...}` interpolation references stay in Base0 Grey.
- **Protocol Buffers** (`.proto` and `.textproto`):
  - In `.proto`, `syntax` and `edition` directives take Orange (`#CB4B16`), while `import` and `package` namespace
    identifiers (`telemetry.v1`) take Violet (`#6C71C4`). Schema keywords (`message`, `enum`, `service`, `rpc`, and
    `option`, plus `repeated` and `map`) and built-in scalars take Green (`#859900`), while `rpc` method names take
    Blue. User-defined types, qualifiers, and field names stay in Base0 Grey. Enum constants, tag numbers, negative
    numbers (`-1`), and booleans take Magenta (`#D33682`).
  - In `.textproto`, message block headers (`recorded_at {`, `route_quotas <`) take Blue (`#268BD2`), scalar field keys
    (`["@property.textproto"]`) take Green (`#859900`), and bracketed extension or `Any` type URLs take Violet.
    Numbers, `inf`, `-inf`, `nan`, booleans, and enum values take Magenta (`#D33682`).
- **Markdown hierarchy**: Tree-sitter (`@markup.heading.1..6.markdown`) and `render-markdown.nvim` (`bold = false` on
  `base02`) assign H1 Orange, H2 Blue, H3 Violet, H4 Base1, and H5 or H6 Base0. Heading `#`, quote `>`, and table `|`
  markers stay in Base01. GitHub callouts map `[!NOTE]` Blue, `[!TIP]` Green, `[!IMPORTANT]` Violet, `[!WARNING]`
  Orange, and `[!CAUTION]` Red (never Yellow). Checkboxes map `[x]` Green and `[ ]` Base01, while `pipe_table` uses
  `style = "normal"`, `cell = "raw"`, and `wrap = false`.
- **Monospace typography and monochromatic chrome**: Code tokens omit bold and italic (`bold = false`,
  `italic = false`). Inactive `LineNr`, `WinSeparator`, and `FloatBorder` stay in Base01 (`#586E75`), while
  `CursorLineNr` uses Base1 Bold on `base02` and `MatchParen` uses Base1 on `base02`. `Search` uses `mix_yellow`,
  `Visual` uses `mix_base1`, and diagnostics map Error Red, Warn Yellow, Info Blue, and Hint Cyan with `fg = "NONE"` on
  `DiagnosticUnderline*`.

### Pillar II: operational role invariance

Tokens carry color according to their operational role rather than syntactic coincidence:

- **Definition versus invocation**: Function declarations (`func Process()`) take Blue (`#268BD2`). Invocations
  (`node.Process()`, factory calls such as `NewClusterNode`, and built-ins such as `panic()`, `make()`, `len()`, or
  `printf()`) stay in Base0 Grey (`#839496`).
- **Contextual disambiguation**:
  - Receivers (`this.timeoutMs`, `self.val`, `super.init()`) take Magenta (`#D33682`), whereas constructor delegation
    calls (`this(...)`, `super(...)`) stay in Base0 Grey.
  - Computed member keys (`[Symbol.iterator]()`) take their expression tier rather than Blue.
  - Host globals (`console`, `process`, `globalThis`, `window`, `document`) take Magenta while their methods (`.log()`)
    stay in Base0 Grey.
  - Sentinels (`NULL`, `None`, `nil`, `_`, `std::nullopt`) take Magenta.
  - Terraform block headers (`provider "aws" {`) take Green while assignment keys (`provider = aws.west`) stay in Base0
    Grey.

### Pillar III: gestalt semantic continuity and atomic compound enclosure

Compound tokens render as a single visual unit instead of fracturing across colors:

- Strings, escapes (`\n`), format placeholders (`%s`, `:.4f`), and Go backtick struct tags stay unified in Cyan
  (`#2AA198`).
- Regular expression bodies stay unified in Magenta with Base0 slashes and Cyan flags.
- Compound attributes (`#[derive(...)]`, `#![no_std]`, `[[nodiscard]]`, and `@dataclass`, plus `@Override`,
  `@file:JvmName`, and `@available`) stay unified in Violet (`#6C71C4`).
- Rust lifetimes (`'a`, `'static`) stay unified in Green (`#859900`), and diff `+` or `-` lines stay unified in Green
  or Red.

### Pillar IV: navigational neutrality

Scope qualifiers (`std::`, `boost::`, `context.`, and `fmt.`) stay in Base0 Grey (`#839496`), alongside shell expansion
sigils (`$`, `${`, `}`, `$(...)`, `$((...))`) and interpolation delimiters (`~`, `%{`). HCL root scope keywords (`var.`,
`local.`, `terraform.`, `data.`, `module.`) take Green (`#859900`).

### Pillar V: pushdown automata state machine engineering (`syntaxes/*.sublime-syntax`)

Every Sublime syntax grammar in `syntaxes/` must obey strict standalone and state-machine invariants:

- Keep grammars 100% standalone with zero external TextMate `Packages/...` includes.
- Consume opening delimiters on context push rather than trapping lookaheads, and anchor indentation-sensitive headers
  with `^\s*` and `(?!\s*[=:])`.
- Deconstruct composite operators (`2>&1`), isolate `case` arms, push autonomous expression contexts on computed
  `[...]`, and partition dotted TOML keys via lookaheads.
- Guard contextual keywords (`of`, `in`, `catch`, `finally`, `value`, `data`) with `(?<!\.)` and lookaheads.
- Delegate HTML `<style>` blocks to `scope:source.css`, map all 37 Markdown fenced languages, and scope C++20 `import`
  and `module` to Violet (`keyword.control.import.*`).

### Pillar VI: Tree-sitter AST query hierarchy (`dotfiles/.config/nvim/queries/` and `after/queries/`)

Neovim Tree-sitter queries mirror the same semantic contract and avoid upstream capture traps:

- Align root capture groups with the semantic contract and shield compound leaf delimiters with `#set! priority 130`.
- Reset background canvases with concrete Base0 captures (`@markup.raw.block`, `@variable`, `["@markup.raw.xml"]`)
  rather than transparent `@none`.
- Guard language injections on explicit attributes such as `type="text/javascript"`.
- Supersede rogue `(#set! @capture url ...)` directives in base `queries/<lang>/highlights.scm` without `;; extends`,
  and never maintain both `queries/<lang>/` and `after/queries/<lang>/` for the same query file.
- Place generic catch-all rules (`(value) @string`) ahead of specialized `#lua-match?` rules in document order.

### Pillars VII to IX: LTS currency, 4-layer terminal depth, and filesystem parity

- **LTS currency**: `mise` provisions current LTS and stable toolchains rather than end-of-life runtimes.
- **4-layer terminal depth**: Terminal surfaces preserve four depth planes (Base03 ground, Base02 shelves with Base01
  or Base00 framing and `\uE0B1`/`\uE0B3` chevrons, Base0 monotone text and OS icon, and eight semantic accents).
- **Filesystem parity**: `dircolors`, `LSCOLORS="exgxfxdxcxfxfxegedabagacad"`, and `EZA_COLORS` stay synchronized across
  GNU `ls`, BSD `ls`, and `eza`. Directories map Blue, executables Green, symlinks Cyan, and regular files Base0.
  Archives map Orange (`91`), media Violet (`95`), and crypto keys Magenta (`35`).

## Tooling implementations

- **Syntect CLI viewer** (`bat` or `b`): Compiles `colors/*.tmTheme` and the 37 standalone grammars in
  `syntaxes/*.sublime-syntax` via `bat cache --build`. `cat` remains pure coreutils.
- **Neovim and Vim** (`dotfiles/.config/nvim/` and `dotfiles/.vimrc`): Neovim uses `maxmx03/solarized.nvim`
  (`variant = "spring"`) across `lua/solarized/*.lua`, async `:Theme` via `vim.system()`, Native 0.11+ LSP
  (`vim.lsp.config`), and pinned `nvim-treesitter` `main` (`treesitter.lua` and `setup/modules/50-nvim.sh`), integrating
  `render-markdown.nvim` (`Space m`), `snacks.image` (`images.lua`), and `mini.files` (`Space e` and `Space E`).
  Standalone `dotfiles/.vimrc` preserves `theme-env.sh` and embeds built-in themes.
- **Theme engine, shells, and terminal profiles**: `libexec/theme_lib/` validates slugs against `SLUG_RE`, shell-escapes
  metadata, performs atomic `sync_symlink` and file writes, and applies `solarized-dark` user overrides across Ghostty,
  `btop`, `tealdeer`, and Git. It configures Powerlevel10k (`dotfiles/.p10k.zsh` and `p10k-*.zsh`), Zsh syntax
  highlighting (`zsh-highlighting.zsh`), and portable Bash (`dotfiles/.bashrc-addendum` and `bash-*.sh`), alongside
  Ghostty (`dotfiles/.config/ghostty/config`), GNOME Terminal (`dconf` via `bin/gnome-terminal-solarized`), and macOS
  `Terminal.app` (`colors/Solarized-Dark.terminal` via `bin/macos-terminal-solarized`) with live OSC 10, 11, 12, and 4
  palette updates.
