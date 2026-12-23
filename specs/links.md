# Links, Anchors, and Includes

Contract for validating references inside `AGENTS.md` (and non-canonical `CLAUDE.md`) without false positives on code contexts or parser DoS.

## Clauses

### LINK-1. Markdown Links and Anchors

#### LINK-1.1. Link Resolution

LINK-1.1.1. Relative markdown links in `AGENTS.md` must resolve to an existing file or directory inside the repository root; missing targets, symlink escapes, `ENOTDIR`/`ELOOP` paths, and backslash traversals report `agents-broken-link` instead of crashing.

LINK-1.1.2. Root-relative links starting with `/` resolve from the repository root (with `/` resolving to the root itself), while protocol-relative `//host/...` and RFC 3986 URI schemes are ignored as external.

LINK-1.1.3. Link targets with titles (including parentheses or `<` inside quotes), query strings (`?raw=true`), URL-encoded characters (`%20`), parentheses in path segments (`(dashboard)`), escaped characters (`\(`, `\_`), nested linked images (`[![alt](img)](url)`), wrapped multiline links, and reference-style links (including `<path with spaces>`, multiline definitions, and first-definition-wins) are parsed accurately.

LINK-1.1.4. GFM footnote definitions (`[^1]: ...`) and non-link `[NOTE]: ...` prose lines are not misparsed as broken reference links, and inline links on those lines are still validated.

LINK-1.1.5. Percent-encoded NUL bytes (`%00`) in link targets report `agents-broken-link` instead of aborting with `EINVAL`, and adversarial inputs (tens of thousands of unclosed `[x](` or valid links) parse without quadratic blowup.

LINK-1.1.6. Reference labels collapse internal whitespace (`[a b]` equals `[a  b]`), and links inside non-canonical `CLAUDE.md` files are checked when `brokenLinks` is enabled.

#### LINK-1.2. Code Context Skipping

LINK-1.2.1. Links and `@include` directives inside fenced code blocks (0-3 leading spaces), 4-space indented code blocks, blockquoted fences, inline code spans (including multiline), escaped brackets (`\[...](...)`), and HTML comments (`<!-- ... -->`) are ignored.

LINK-1.2.2. An unmatched backtick (`) is treated as literal text rather than suppressing the rest of the paragraph, and HTML comment markers inside inline code (`` `<!--` ``) do not open an HTML comment.

#### LINK-1.3. Heading Anchors

LINK-1.3.1. Both cross-file (`file.md#anchor`) and same-page (`#anchor`) markdown links validate against GitHub-slugified headings (including percent-encoded UTF-8 anchors, Setext headings, links/emphasis/HTML inside headings, and collision-free duplicate counters), while skipping `?plain=1` and `#L1-L10` line anchors.

LINK-1.3.2. `brokenAnchors` can be enabled independently even when `brokenLinks` is set to `"off"`.

LINK-1.3.3. Heading slugification handles parenthesized link URLs (`# [Guide](https://example.org/(dash)/setup)`), preserves literal underscores inside inline code (``# `__init__` ``), and handles thousands of duplicate headings without quadratic blowup.

### LINK-2. Include Graph

#### LINK-2.1. `@include` Directives

LINK-2.1.1. Standalone `@path/to/file` directives in `AGENTS.md` (and non-canonical `CLAUDE.md`) must resolve to existing files inside the repository root (including extensionless path targets and transitive includes), without flagging handles or decorators like `@john.doe` or `@pytest.mark.slow`.

LINK-2.1.2. Cyclic `@include` chains report `include-cycle` with exact line numbers, and acyclic diamond `@include` DAGs are memoized in linear time without exponential re-traversal.

LINK-2.1.3. Distinct cyclic `@include` directives in one file are all reported, and memoization does not hide cycle diagnostics from a second `AGENTS.md` referencing a cyclic shared file.
