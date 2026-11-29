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
| Comments and dim borders | `base01` | `#586E75` | Code comments (upright), eza tree connectors (`xx=38;5;10`), bat borders, window separators (`WinSeparator`, `VertSplit`), floating borders (`FloatBorder`), Markdown heading, quote, and table delimiters, unchecked task boxes |
| Subtle text | `base00` | `#657B83` | Secondary text, status indicators |
| Standard foreground and custom types | `base0` | `#839496` | Standard typed text, CLI arguments, paths, struct fields, custom domain types (`OrderRecord`, `Context`, `HashMap`), schema relations (tables, views, CTEs), identifiers, function invocations (`printf()`, `.stream()`), Markdown H5 and H6, blockquote body text |
| Subtle highlight and bold | `base1` | `#93A1A1` | Markdown Bold, Markdown H4, `CursorLineNr` (active line number on `base02`), delimiter match emphasis (`MatchParen`) |
| Control flow and jumps | `yellow` | `#B58900` | Uncontested execution pathways: `if`, `return`, `for`, `while`, `switch`, `case`, `select`, `defer`, `match`, `try`, `throw` (never used in Markdown headings or line numbers) |
| Scaffolding and primitive types | `green` | `#859900` | Structural scaffolding, static primitive types and core built-ins: `int`, `double`, `u64`, `usize`, `bool`, `void`, Python built-in types (`int`, `str`, `float`, `bool`, `list`, `dict`, `set`, `tuple`), `package`, `func`, `fn`, `def`, `class`, `struct`, `interface`, `type`, `var`, `let`, `const`, `CREATE TABLE`, SQL data types (`VARCHAR`, `BIGINT`) |
| Routine declarations | `blue` | `#268BD2` | Function and method declarations (`func New...`, `fn find...`, `def __init__`), diff hunk headers (`@@ ... @@`), Markdown H2 |
| Aspects and modules | `violet` | `#6C71C4` | Decorators (`@dataclass`), annotations (`@Service`), attributes (`#[derive]`, `[[nodiscard]]`), `import`, `package main`, Markdown H3 |
| Strings and paths | `cyan` | `#2AA198` | String literals, file paths, raw backtick struct tags |
| Numbers, constants, and sentinels | `magenta` | `#D33682` | Numeric literals, `nil`, `null`, `None`, `true`, `false`, `iota`, `ALL_CAPS` constants, sentinels, `this`, `self` |
| Directives and preprocessor | `orange` | `#CB4B16` | Preprocessor macros (`#include`, `#define`), interpreter shebang (`#!/bin/bash`), Markdown H1 |
| Errors and diagnostics | `red` | `#DC322F` | Syntax errors, diagnostic warnings, diff deletions |

## Universal semantic color contract

Colors fulfill invariant domain roles across all programming languages, configuration formats, and tools:

| Palette color | Hex code | Universal semantic role | Manifestations across languages and tools |
| :--- | :--- | :--- | :--- |
| Solarized Yellow | `#B58900` | Uncontested control flow and jumps | `if`, `return`, `for`, `while`, `switch`, `case`, `select`, `defer`, `match`, `try`, `throw`, `yield`, `await`, `CASE/WHEN` (exclusive to control flow, never in Markdown headings, declarative data or config documents, CSS style sheets, Java Properties, or Protocol Buffers) |
| Solarized Green | `#859900` | Structural scaffolding, declarations, static primitive types and core built-ins, diff additions | `int`, `double`, `u64`, `usize`, `bool`, `void`, Python built-in types (`int`, `str`, `float`, `bool`, `list`, `dict`, `set`, `tuple`), `package`, `func`, `fn`, `def`, `class`, `struct`, `interface`, `var`, `let`, `const`, `typedef`, `CREATE TABLE`, `DEFAULT`, `ASC`, `DESC`, SQL data types (`VARCHAR`, `BIGINT`), Protobuf schema keywords (`message`, `enum`, `oneof`, `service`, `rpc`, `returns`, `option`, `repeated`, `map`) and built-in scalars (`int32`, `int64`, `uint64`, `double`, `bool`, `string`, `bytes`), JSON and YAML property keys, TOML mapping and dotted keys (`name`, `port`, `pool.min_size`), Java Properties keys (`spring.application.name`, `server.port`), Textproto scalar field keys (`batch_id`, `sequence_num`), XML and HTML attribute names (`xmlns`, `version`, `id`, `replicas`, `lang`, `class`, `charset`, `data-status`), CSS property names (`font-family`, `display`, `color`, `margin`), `+` added lines, task checked `[x]` |
| Base0 Grey | `#839496` | Neutral ground, custom domain types, schemas, invocations, operators | Custom domain types (`OrderRecord`, `Context`, `HashMap`, `Instant`, Protobuf `TelemetryBatch`, `NodeState`), schema relations (tables, views, CTEs), dynamic types and classes (Python `Callable`, `Union`, `EndpointMetrics`, `MetricsCollector`), built-in exceptions (`ValueError`), function and method calls (`printf()`, `.stream()`), CSS custom properties and variables (`--color-base03`, `--bg-primary`), CSS functions (`var()`, `oklch()`, `clamp()`, `calc()`), CSS attribute selectors (`[data-status="healthy"]`), XML and HTML tag delimiters (`<`, `>`, `</`, `/>`), TOML brackets and delimiters (`[`, `]`, `[[`, `]]`, `=`, `.`, `,`), Java Properties delimiters (`=`, `:`) and interpolation references (`${spring.application.name}`), Protobuf package qualifiers (`common.v1.`) and field and option identifiers, Textproto delimiters (`:`, `{`, `}`, `<`, `>`, `[`, `]`, `/`), CDATA payload, operators (`+`, `==`), qualifiers (`context.`, `std::`), fields, parameters, expansion sigils (`$`, `${`, `}`), Markdown H5 and H6, blockquote body |
| Solarized Blue | `#268BD2` | Routine declarations and structural headers | `func New...`, `fn find...`, `def __init__`, Protobuf gRPC method declarations (`rpc IngestBatch`), XML element tags (`<deployment>`, `<mon:monitoring>`, `<script>`), TOML table section headers (`[package]`, `[[rate_limits]]`), Textproto message block field headers (`recorded_at {`, `route_quotas <`, `metrics: [{`), CSS tag selectors (`body`, `a`, `*`), CSS class selectors (`.dashboard-grid`, `.metric-card`), `diffLine`, `@@ ... @@` hunk headers, Markdown H2, GitHub alert `[!NOTE]` |
| Solarized Violet | `#6C71C4` | Aspects, annotations, attributes, modules, and imports | `@Service`, `@dataclass`, `#[derive]`, `[[nodiscard]]`, CSS pseudo-classes (`:root`, `:hover`), CSS pseudo-elements (`::before`, `::after`), XML CDATA boundaries (`<![CDATA[`, `]]>`), `import`, `from`, `use`, `package main`, Protobuf `package telemetry.v1` namespace identifiers, Textproto bracketed extension and `Any` type URL identifiers (`[telemetry.v1.routing_extension]`, `[type.example.com/telemetry.v1.SystemHealthPayload]`), `@module`, Markdown H3, GitHub alert `[!IMPORTANT]` |
| Solarized Magenta | `#D33682` | Constants, literals, hashes, sentinels, receivers | `1024`, `nil`, `null`, `None`, `true`, `false`, TOML temporal date-times (`2025-09-14T08:30:00Z`), Java Properties numbers (`8080`, `4096`), floats (`0.15`, `1.5`), and booleans (`true`, `false`), Protobuf enum constants (`NODE_STATE_ACTIVE`, `SPEED`) and tag numbers (`1`, `-1`), Textproto numbers (`-12`, `0x10`, `0755`), special floats (`inf`, `-inf`, `nan`), booleans, and enum values, CSS hex colors (`#002b36`), XML entity references (`&amp;`, `&lt;`), `LevelDebug`, `MAX_CONNECTIONS`, `4b825dc`, `this`, `self` |
| Solarized Cyan | `#2AA198` | Strings, filesystem paths, struct tags, format placeholders | `"Hello %s\n"`, `a/src/...`, Markdown link URLs, XML attribute strings (`"3.2"`, `"urn:..."`), Java Properties strings (`solarized-gateway`, `/api`, URLs), backtick struct tags, format specifiers (`%s`, `:.4f`, `%d`) |
| Solarized Orange | `#CB4B16` | Directives, preprocessor macros, shebang | `#define`, `#include`, `#!/bin/bash`, Protobuf `syntax` and `edition` directives, CSS at-rules (`@layer`, `@font-face`, `@keyframes`, `@media`, `@container`, `@supports`), XML processing instructions (`<?xml ... ?>`, `<?xml-stylesheet ... ?>`), `DOCTYPE`, Markdown `#` H1, GitHub alert `[!WARNING]` |
| Base01 Dim | `#586E75` | Comments, subtle metadata, structural delimiters | `// upright comments`, Java Properties and Textproto comments (`#`, `!`), bat borders, tree connectors, autosuggestions, Markdown `#` heading markers, quote `>` markers, table `\|` borders, task unchecked `[ ]` |

## Higher-order architectural pillars

Nine design pillars govern syntax highlighting, Tree-sitter queries, pushdown grammars, and filesystem styling across
all tools.

### Pillar I: 3-tier semantic color contract and canvas tranquility

Highlighting minimizes cognitive load and saccadic fatigue during code reading and review. Every color fills a fixed
semantic tier across all programming languages, configuration formats, and markup documents:

- **Tier 1: monotone ground (70 to 80% screen area) in Base0 and Base01**: Keeps high-frequency tokens visually calm
  in `#839496` and `#586E75`:
  - Identifiers, parameters, struct fields, and scope qualifiers (`context.`, `fmt.`, `std::`, `boost::`).
  - Custom domain types (`OrderRecord`, `Context`, `HashMap`, `Instant`, Java and Rust `String`) and generic type
    parameters (`T`).
  - Dynamic typing constructs (`Callable`, `Union`), runtime constructors (`Date`, `Object`, `Promise`, `Error`),
    built-in exceptions (`ValueError`), SQL schema relations, and Terraform schema blocks.
  - Function invocations (`printf()`, `.stream()`), symbolic operators, brackets, delimiters, and upright comments.
- **Tier 2: structural anchors (15 to 20% screen area) in Green, Yellow, Blue, and Violet**: Frames program topology:
  - **Solarized Green** (`#859900`): Structural declarations (`package`, `func`, `fn`, `def`, `class`, `struct`,
    `interface`, `var`, `let`, `const`, `typedef`, `CREATE TABLE`), word operators (`sizeof`, `alignof`,
    `static_assert`), and primitive scalars (`int`, `double`, `u64`, `bool`, `void`, SQL `VARCHAR`, Python built-ins).
  - **Solarized Yellow** (`#B58900`): Uncontested control flow and jumps (`if`, `else`, `return`, `for`, `while`,
    `switch`, `case`, `defer`, `match`, `try`, `throw`, `yield`, `await`, `CASE/WHEN`). Reserving Yellow exclusively
    for execution branches keeps jump points immediately visible without competition from types or headings.
  - **Solarized Blue** (`#268BD2`): Routine declarations (`func New...`, `fn find...`, `def __init__`, `cleanup() {`),
    diff hunk headers (`@@ ... @@`), and Markdown H2 headings.
  - **Solarized Violet** (`#6C71C4`): Annotations, decorators, attributes, imports, and modules (`@Service`,
    `@dataclass`, `#[derive]`, `[[nodiscard]]`, `import`, `use`, `package main`, `@module`, Markdown H3).
- **Tier 3: values and directives (5 to 10% screen area) in Cyan, Magenta, and Orange**: Distinguishes literal values
  and compiler meta-instructions:
  - **Solarized Cyan** (`#2AA198`): String literals, paths, escape sequences, format specifiers (`%s`, `\n`), raw
    backtick struct tags, and Markdown link targets.
  - **Solarized Magenta** (`#D33682`): Numeric literals, booleans, named `ALL_CAPS` or `iota` constants, host globals
    (`console`, `process`, `globalThis`, `window`, `document`), regular expression bodies (`/^\/health[z]?$/`), and
    sentinels (`nil`, `null`, `None`, `std::nullopt`, `_`, `this`, `self`).
  - **Solarized Orange** (`#CB4B16`): Preprocessor directives (`#define`, `#include`), interpreter shebangs
    (`#!/bin/bash`), and Markdown H1 titles.

Language-specific extensions preserve the same three tiers across declarative formats and UI chrome:

- **TOML topology and timestamps**: Section headers (`[table]`, `[[array]]`) take Blue (`#268BD2`) while mapping keys
  (`port =`, `pool.min_size =`) take Green (`#859900`). Enclosing brackets, dots, and equals signs stay in Base0 Grey.
  Unquoted RFC 3339 timestamps (`2025-09-14T08:30:00Z`, `17:45:00`) take Magenta (`#D33682`), separate from Cyan
  strings.
- **XML and HTML markup**: Element tag names take Blue (`#268BD2`), attribute names (`xmlns`, `id`, `class`,
  `data-status`) take Green (`#859900`), attribute strings take Cyan (`#2AA198`), and tag delimiters (`<`, `>`, `</`,
  `/>`) stay in Base0 Grey.
- **CSS style sheets**: At-rules (`@layer`, `@media`, `@container`, `@supports`) take Orange (`#CB4B16`), selectors
  (`body`, `*`, `.card-grid`, `#dashboard-grid`) take Blue (`#268BD2`), pseudo-classes and pseudo-elements (`:root`,
  `:hover`, `::before`) take Violet (`#6C71C4`), and property names take Green (`#859900`). Dimensions and hex colors
  (`#002b36`) take Magenta (`#D33682`), attribute strings take Cyan (`#2AA198`), and custom properties
  (`--color-base03`), CSS functions (`var()`, `oklch()`, `clamp()`), units (`px`), and attribute names
  (`["@tag.attribute.css"]`) stay in Base0 Grey. Leaf selector overrides require priority `>= 130`.
- **Java Properties**: Property keys (`spring.application.name`, `server.port`) take Green (`#859900`), numbers and
  booleans take Magenta (`#D33682`), strings and escapes take Cyan (`#2AA198`), and comments (`#`, `!`) take Base01.
  Delimiters (`=`, `:`) and `${...}` interpolation references stay in Base0 Grey.
- **Protocol Buffers** (`.proto` and `.textproto`):
  - In `.proto`, `syntax` and `edition` directives take Orange (`#CB4B16`), while `import` and `package` namespace
    identifiers (`telemetry.v1`) take Violet (`#6C71C4`). Schema keywords (`message`, `enum`, `service`, `rpc`,
    `option`, `repeated`, `map`) and built-in scalars take Green (`#859900`), and `rpc` method names take Blue.
    User-defined types, qualifiers, and field names stay in Base0 Grey, while enum constants, tag numbers, negative
    numbers (`-1`), and booleans take Magenta (`#D33682`).
  - In `.textproto`, message block headers (`recorded_at {`, `route_quotas <`) take Blue (`#268BD2`), scalar field keys
    (`["@property.textproto"]`) take Green (`#859900`), and bracketed extension or `Any` type URLs take Violet.
    Numbers, `inf`, `-inf`, `nan`, booleans, and enum values take Magenta (`#D33682`).
- **Markdown hierarchy**: Tree-sitter (`@markup.heading.1..6.markdown`) and `render-markdown.nvim` (`bold = false` on
  `base02`) assign H1 Orange, H2 Blue, H3 Violet, H4 Base1, and H5 or H6 Base0. Heading `#`, quote `>`, and table `|`
  markers stay in Base01. GitHub callouts map `[!NOTE]` Blue, `[!TIP]` Green, `[!IMPORTANT]` Violet, `[!WARNING]`
  Orange, and `[!CAUTION]` Red (never Yellow), checkboxes map `[x]` Green and `[ ]` Base01, and `pipe_table` uses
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
- Compound attributes (`#[derive(...)]`, `#![no_std]`, `[[nodiscard]]`, `@dataclass`, `@Override`, `@file:JvmName`,
  `@available`) stay unified in Violet (`#6C71C4`).
- Rust lifetimes (`'a`, `'static`) stay unified in Green (`#859900`), and diff `+` or `-` lines stay unified in Green
  or Red.

### Pillar IV: navigational neutrality

Scope qualifiers (`std::`, `boost::`, `context.`, `fmt.`), shell expansion sigils (`$`, `${`, `}`, `$(...)`,
`$((...))`), and interpolation delimiters (`${`, `}`, `~`, `%{`) stay in Base0 Grey (`#839496`). HCL root scope keywords
(`var.`, `local.`, `terraform.`, `data.`, `module.`) take Green (`#859900`).

### Pillar V: pushdown automata state machine engineering (`syntaxes/*.sublime-syntax`)

Every Sublime syntax grammar in `syntaxes/` must obey strict standalone and state-machine invariants:

- Keep grammars 100% standalone with zero external TextMate `Packages/...` includes.
- Consume opening delimiters on context push rather than trapping lookaheads, and anchor indentation-sensitive headers
  with `^\s*` and `(?!\s*[=:])`.
- Deconstruct composite operators (`2>&1`), isolate `case` arms, push autonomous expression contexts on computed
  `[...]`, and partition dotted TOML keys via lookaheads.
- Guard contextual keywords (`of`, `in`, `catch`, `finally`, `value`, `data`) with `(?<!\.)` and lookaheads.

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
  GNU `ls`, BSD `ls`, and `eza`. Directories map Blue, executables Green, symlinks Cyan, archives Orange (`91`), media
  Violet (`95`), crypto keys Magenta (`35`), and regular files Base0.

## Tooling implementations

- **Syntect CLI viewer** (`bat` or `b`): Compiles `colors/*.tmTheme` and the 37 standalone grammars in
  `syntaxes/*.sublime-syntax` via `bat cache --build`. `cat` remains pure coreutils.
- **Neovim** (`dotfiles/.config/nvim/`): Uses `maxmx03/solarized.nvim` (`variant = "spring"`) across
  `lua/solarized/*.lua`, Native 0.11+ LSP (`vim.lsp.config`), pinned `nvim-treesitter` `main` (`treesitter.lua` and
  `setup/modules/50-nvim.sh`), `render-markdown.nvim` (`Space m`), `snacks.image` (`images.lua`), and `mini.files`
  (`Space e` and `Space E`).
- **Shells and terminal profiles**: Configures Powerlevel10k (`dotfiles/.p10k.zsh` and `p10k-*.zsh`), Zsh syntax
  highlighting (`zsh-highlighting.zsh`), portable Bash (`dotfiles/.bashrc-addendum` and `bash-*.sh`), Ghostty
  (`dotfiles/.config/ghostty/config`), GNOME Terminal (`dconf` via `bin/gnome-terminal-solarized`), and macOS
  `Terminal.app` (`colors/Solarized-Dark.terminal` via `bin/macos-terminal-solarized`), plus live terminal palette
  updates via OSC 10, 11, 12, and 4 escape sequences.
