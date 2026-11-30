# Documentation architecture and technical writing style

Technical documentation in `home-settings` prioritizes cognitive efficiency, scannability, and long-term accuracy. It
communicates system mental models and mechanical precision without marketing prose, conversational filler, or
typographic clutter.

These guidelines synthesize the Google Developer Documentation Style Guide, Matthew Butterick's *Practical Typography*,
Diátaxis, Barbara Minto's *Pyramid Principle*, and Chris Beams' Git commit conventions. Apply these six principles
across Markdown documentation, agent rules, pull requests, issues, code comments, and commit messages.

## Principle I: intent-driven architecture (Diátaxis and macro-to-micro flow)

Separate documentation by reader intent rather than mixing tutorials, lookup tables, and design history in one stream:

- **Quick start (Tutorial)**: Provide the shortest command sequence to reach a working state. Omit alternative flags,
  edge cases, and architectural history.
- **Task guides (How-to)**: Write goal-oriented recipes in the imperative mood for readers who know the basics.
- **Lookup tables (Reference)**: Present austere, factual tables and schemas that mirror the codebase without narrative
  prose.
- **Architecture (Explanation)**: Explain system topology, design rationale, and trade-offs ("why"), ordered from macro
  mental model down to runtime mechanics and concrete toolchains:
  - **Tier 1 (mental model and spatial architecture)**: System topology, geometry, layout, purpose, and visual
    metaphors, such as Inverted-T 3-pane versus 2-pane geometry and session isolation.
  - **Tier 2 (first-principles structural layers)**: Conceptual decoupling and behavioral tiers, such as the four
    keybinding layers (App-Local, Spatial Navigation, Editor and Explorer, Clickable Links and Clipboard).
  - **Tier 3 (runtime engines and automation)**: Execution mechanics, event loops, data flow, telemetry, and edge-case
    mitigation, such as native `autoread` synchronization and non-destructive pane parking.
  - **Tier 4 (toolchains, plugins, and integrations)**: Concrete tool configurations, LSP servers, syntax parsers, and
    terminal profile integrations.

Apply progressive disclosure across the multi-document layout:

- **Onboarding** (`README.md`): Stay under 300 lines and 25 rows per table, omitting directory trees and maintainer
  sections.
- **Task guides** (`docs/ide-guide.md` and `docs/customization.md`): Explain daily workflows in plain English.
- **Unified lookup** (`docs/reference.md`): Consolidate all searchable multi-column tables without duplicating them in
  `README.md`.
- **Internals** (`CONTRIBUTING.md` and `docs/*-architecture.md`): Host repository layout, verification targets, and deep
  subsystem mechanics.

## Principle II: dual representation rule (prose and lookup tables)

Interactive keybindings, CLI flags, environment variables, and shell shortcuts must never appear exclusively inside
paragraph prose. Represent each surface in two places:

- **Conceptually**: Within its structural section, explaining how it fits the workflow, why the mapping exists, and how
  it avoids domain conflicts.
- **Tabularly**: Within a dedicated reference table such as
  [IDE workspace keybindings and navigation](reference.md#ide-workspace-keybindings-and-navigation) or
  [Git and shell shortcuts](reference.md#git-and-shell-shortcuts), using sentence-case column headers for fast lookup.

Use tables only for genuine two-dimensional data (items sharing three or more attributes, or structured key-value
lookups). Never create single-column tables.

## Principle III: the non-accretion rule (holistic maintenance)

When adding or changing features, never append an isolated bullet point or trailing note to the end of an existing
section. Review the surrounding section holistically instead:

- Integrate the change into its proper architectural tier or lookup table.
- Prune superseded or redundant statements so the document reads as a single cohesive draft.

## Principle IV: high information density and zero fluff

Every paragraph should deliver verified technical signal with minimal reading friction:

- **No marketing or conversational filler**: Omit hype terms (`effortlessly`, `blazing fast`, `seamlessly`) and
  preambles (`Note that...`, `In this section we...`, `It is worth mentioning...`).
- **Concrete semantic payload**: State exact technical nouns, flags, paths, key combinations, and deterministic
  present-tense runtime behaviors rather than vague future-tense promises (`will`).
- **Inverted Pyramid (BLUF)**: Lead every section, summary, or change description with one or two short sentences
  stating the high-level takeaway, then reveal supporting specifics below.
- **One idea per sentence**: Keep each sentence focused on a single primary thought (roughly 15 to 25 words) rather
  than chaining multiple clauses and nested sub-lists with commas or `and`.
- **Convert embedded lists to bullets**: Extract inline inventories of three or more multi-word items into a vertical
  bulleted list introduced by a short lead-in sentence. State the category in the lead sentence and place specific
  items strictly in the bullets.
- **Atomic list items (one item per leaf bullet)**: Keep every leaf bullet focused on one discrete item within a single
  prose paragraph (under 85 words in documentation and 42 words in pull requests). Group related items under a category
  stem (`- **Group**:`) with indented sub-bullets, capping depth at two levels in pull requests and three in docs.
- **User readability versus internal specification (relocate, never drop)**: Keep `README.md` and user How-to guides
  focused on what features do and how to use them in plain English. Relocate internal variables (`@ide_*` and `#{...}`),
  Tree-sitter S-expressions, RPC protocols, and RGB hex tables into `CONTRIBUTING.md`, `AGENTS.md`, or
  `docs/*-architecture.md` to preserve full engineering context.
- **Zero aspirational documentation**: Document only behavior verified against the current codebase and test suite.

## Principle V: typography and formatting restraint

Apply uniform formatting restraint across every Markdown document:

- **One format per span**: Never combine bold, italics, code font, or hyperlinks on the same text. Clickable code
  references such as `` [`setup.sh`](../setup.sh) `` are valid, but never bold or italicize code spans or links. Never
  bold first-column table cells.
- **Strict role separation**:
  - **Code font**: Use backticks strictly for literal code, commands, flags (`--2pane`), and paths (`init.lua`). Also
    backtick `snake_case` identifiers and keyboard shortcuts (`Alt+h`, `Space e`), keeping sentence punctuation outside.
  - **Bold**: Use `**...**` only for UI labels and run-in headings at the start of list items followed by a colon (`:`).
    Never follow a run-in heading with a dash, and never bold mid-sentence emphasis or whole clauses.
  - **Italics**: Use `*...*` or `_..._` only when defining a term on first use or citing standalone work titles.
- **Sentence case headings**: Use sentence case for all document titles, section headings, and table column headers
  (capitalizing only the first word and proper nouns). Omit trailing punctuation, surround every heading with blank
  lines, and never leave a heading empty before a sibling heading.
- **Zero yellow and zero artificial bold in headings**: Never use yellow in Markdown headings and never apply bold font
  styles across entire headings (`bold = false`).
- **No decorative symbols, Latin abbreviations, or math arrows in prose**: Omit decorative emojis, GitHub shortcodes,
  and LaTeX or ASCII arrows. Avoid inequality signs (`>`) as prose connectors and write plain verbs ("maps to" or "takes
  precedence over") instead. Replace Latin abbreviations with plain English ("such as", "meaning", "and more", and
  "versus").
- **No horizontal section dividers**: Never place `---` thematic breaks between sections. Rely on Markdown headings for
  structural hierarchy.
- **Clean punctuation**:
  - **Parentheses**: Use sparingly and keep short. Never place critical requirements inside parentheses, never nest
    parentheses, and avoid optional plurals such as `file(s)`.
  - **Slashes and connectors**: Write "or" and "and" instead of slashes (`/`), ampersands (`&`), or plus signs (`+`) in
    prose. Reserve `/` for paths, URLs, and literal commands.
  - **Dashes**: Use hyphens (`-`) for compound modifiers, "to" for numeric ranges, and unspaced em-dashes (`—`)
    sparingly for clause breaks. Never use dashes to separate a list term from its definition.
- **List discipline and line wrapping**:
  - Use numbered lists strictly for sequential steps where order matters, and use bulleted lists for unordered sets
    with parallel grammatical structure.
  - Avoid italic parenthetical asides (`*(Note: ...)*`). State important details as normal sentences and reserve
    callout blocks (`> [!IMPORTANT]`) for destructive hazards or critical prerequisites.
  - Wrap tracked Markdown files and fenced code blocks at 120 columns, source-code doc and implementation comments at
    80 columns, and Git commit bodies at 72 columns. Leave prose paragraphs and list items unwrapped in web pull request
    and issue descriptions so web renderers reflow cleanly.
  - Tag every opening fenced code block with a language identifier and ensure embedded `json` and `yaml` blocks parse.

## Principle VI: surface-specific standards

Each repository text surface serves a distinct audience and structural contract:

- **READMEs**: Open with a two-to-three sentence summary stating what the software does and which platforms it targets,
  followed by a minimal quick-start block, guided workflows, a documentation map, and troubleshooting. Keep maintainer
  internals and AI agent instructions out of `README.md`.
- **Agent rules and skills**: Keep `AGENTS.md` at the repository root under 150 lines and 24,000 bytes. Scoped rules in
  `.agents/rules/*.md` require YAML frontmatter (`trigger`, `description`, and quoted `globs` when `*` appears) under
  24,000 bytes. Contributor skills in `.agents/skills/<name>/SKILL.md` stay under 500 lines with `kebab-case` `name`
  matching the directory, third-person "what and when" `description`, zero skill `README.md` files, and 1-level-deep
  `references/` links.
- **Pull request descriptions**: Use a standalone imperative title (72 characters or fewer, no trailing period). Follow
  the Inverted Pyramid inside `## Summary` and `## Verification` (with plain-text checkboxes). Open `## Summary` with
  one or two short sentences explaining why the prior code was insufficient, then list atomic subsystem changes below.
- **Issues**: Include OS and runtime environment, numbered reproduction steps, expected behavior, and actual terminal
  output for bug reports. State the workflow problem before proposing CLI schemas for feature requests.
- **Code and review comments**: Document exported functions and modules in complete sentences stating their contract
  and error behavior, wrapped at 80 columns. Explain non-obvious constraints ("why") in implementation comments, and
  critique code on engineering principles in reviews (`Nit:` for non-blocking polish).
- **Commit messages (Chris Beams' 7 rules)**: Write an imperative capitalized subject targeting 50 characters (hard cap
  72) with no trailing period. Separate it by a blank line from a 72-column wrapped body explaining what problem
  existed and why the change resolves it.
