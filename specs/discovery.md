# Discovery and Ignore Rules

Contract for repository traversal, ignore pattern matching, `.gitignore` integration, and path normalization.

## Clauses

### DISC-1. Ignore Patterns

#### DISC-1.1. Glob Matching

DISC-1.1.1. Leading and nested `**` segments such as `**/node_modules/**`, `apps/*/dist/**`, and `**/README.md` match at zero or more directory depths.

DISC-1.1.2. A directory pattern with a trailing slash such as `docs/` matches the directory and every path inside it.

DISC-1.1.3. An invalid glob pattern in `files.ignore` fails configuration loading with a clear error instead of being silently ignored.

DISC-1.1.4. A trailing-slash pattern in `files.ignore` (such as `AGENTS.md/`) matches directories only and does not ignore a regular file of the same name.

#### DISC-1.2. Default Ignores and `.gitignore`

DISC-1.2.1. Default ignores skip `.git`, `node_modules`, `dist`, and `vendor` at any depth, plus root `thoughts` and `bin`, and `files.ignore` appends to defaults unless `files.useDefaultIgnores` is set to `false`.

DISC-1.2.2. Root and nested `.gitignore` files are respected by default (supporting comments, directory patterns, wildcards, and `!` negation), and can be disabled with `files.useGitignore: false`.

DISC-1.2.3. Negating a directory in `.gitignore` (`!docs/`) does not unignore files inside it that match an earlier file ignore rule (`*.md`), and wildcard negations (`!gen*/AGENTS.md`) are preserved when pruning ignored directories.

### DISC-2. Filesystem Semantics

#### DISC-2.1. Case Sensitivity and Symlinks

DISC-2.1.1. Agent guide filenames (`AGENTS.md`, `CLAUDE.md`) are matched by exact on-disk casing via directory listings, so lowercase `agents.md` is not treated as canonical `AGENTS.md` even on case-insensitive filesystems.

DISC-2.1.2. When the lint root itself is a symlink to a directory, the linter resolves and walks the target directory consistently across all rules.

DISC-2.1.3. Whitespace-only directory names (such as `" "`) are traversed cleanly without normalizing to `"."` or recursing infinitely.
