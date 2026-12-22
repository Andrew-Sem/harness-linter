# Pairing, Shims, and Nested Guides

Contract for keeping canonical `AGENTS.md` files paired with compatibility shims (`CLAUDE.md`) and preventing conflicting nested guide files.

## Clauses

### PAIR-1. Guide Pairing and Shims

#### PAIR-1.1. Canonical Pairing

PAIR-1.1.1. Every non-ignored directory with `AGENTS.md` requires each configured shim (default `CLAUDE.md`) unless that shim path is ignored, emitting `agents-missing-claude` (or `agents-missing-shim` for custom shims) with a remediation hint.

PAIR-1.1.2. Every non-ignored directory with a configured shim (`CLAUDE.md`) requires a sibling `AGENTS.md` unless `AGENTS.md` is ignored, emitting `claude-missing-agents`.

PAIR-1.1.3. Every configured shim (`CLAUDE.md`) must contain only `@AGENTS.md` after trimming whitespace; otherwise `claude-invalid-content` is reported.

PAIR-1.1.4. `pairing` and `claudeInclude` support boolean values (`true`/`false`), severity levels (`"off"`, `"warn"`, `"error"`), and custom shim lists via `linter.rules.pairing`.

#### PAIR-1.2. Nested Guide Files

PAIR-1.2.1. By default (`nestedGuide` mode `conflict`), a non-root `README.md` or `index.md` (case-insensitive) is reported only when the same directory also contains `AGENTS.md`.

PAIR-1.2.2. In `nestedGuide` mode `forbid`, any non-root `README.md` or `index.md` is reported; setting `nestedGuide` to `false` or `"off"` disables the check completely.

### PAIR-2. Safe Mechanical Repair (`harnessfix`)

#### PAIR-2.1. Creating Missing Shims

PAIR-2.1.1. When `pairing` is enabled and `AGENTS.md` lacks a non-ignored sibling shim, `harnessfix` creates the shim containing `@AGENTS.md\n` and leaves no pairing issue behind.

#### PAIR-2.2. Refusing Unsafe Writes

PAIR-2.2.1. `harnessfix` never overwrites an existing non-canonical `CLAUDE.md` and reports it as a remaining `claude-invalid-content` finding.

PAIR-2.2.2. `harnessfix` never writes over a directory or symlink named `CLAUDE.md`, reporting an error finding instead of modifying the target.
