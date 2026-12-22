# Links, Anchors, Includes, and Operational Doc Paths

Contract for validating references inside agent guidance documents without false positives on code blocks or placeholders.

## Clauses

### LINK-1. Markdown Links and Anchors

#### LINK-1.1. Link Resolution

LINK-1.1.1. Relative markdown links in `AGENTS.md` must resolve to an existing file or directory; missing targets report `agents-broken-link` with line number and hint.

LINK-1.1.2. Root-relative links starting with `/` resolve from the repository root even when written inside a nested `AGENTS.md`.

LINK-1.1.3. Link targets with titles (`"Title"`), query strings (`?raw=true`), URL-encoded characters (`%20`), parentheses in path segments (`(dashboard)`), and reference-style links (`[label][ref]`) are parsed accurately.

LINK-1.1.4. External URI schemes (`http:`, `https:`, `mailto:`, `tel:`, `data:`, `file:` case-insensitively) and same-page anchors (`#section`) are not checked as file paths.

#### LINK-1.2. Code Context Skipping

LINK-1.2.1. Links appearing inside fenced code blocks or inline code spans are ignored.

#### LINK-1.3. Heading Anchors

LINK-1.3.1. Local markdown links with `#anchor` validate that the target markdown file contains a matching GitHub-slugified heading, reporting `agents-broken-anchor` when missing.

### LINK-2. Include Graph and Operational Paths

#### LINK-2.1. `@include` Directives

LINK-2.1.1. Standalone `@path/to/file` directives in `AGENTS.md` and `CLAUDE.md` must resolve to existing files inside the repository root, reporting `broken-include` when missing or escaping the root.

LINK-2.1.2. Cyclic `@include` chains report `include-cycle` without hanging or looping infinitely.

#### LINK-2.2. Operational Inline-Code Paths

LINK-2.2.1. `operationalDocPaths` is configurable (disabled by default to avoid noise; enabled with `true` or `"error"`/`"warn"`), skips fenced code blocks, placeholders (`<x>`, `{x}`, `*`, `NNN-`), line suffixes (`:42`), URLs, system paths, and bare `*.md` filenames, and verifies real root-level and relative paths including `justfile`, `docker-compose.yml`, and `harnesslint.json`.
