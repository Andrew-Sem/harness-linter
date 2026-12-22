# Diff-Aware Anti-Cheating Guards

Contract for `--changed`, `--staged`, and `--base` diff-aware execution and detection of weakened checks in newly added lines.

## Clauses

### DIFF-1. Diff Selection

#### DIFF-1.1. Scoped Findings

DIFF-1.1.1. When `--changed`, `--staged`, or `--base` is active, repository-wide lint findings are filtered to files present in the diff while diff-only guards inspect added lines.

DIFF-1.1.2. If Git diff retrieval fails in diff-aware mode, linting returns an error instead of silently passing.

### DIFF-2. Anti-Cheating Guards

#### DIFF-2.1. Weakened Tests and Suppressions

DIFF-2.1.1. `noWeakenedGuards` flags newly added test skips (`.skip(`, `t.Skip(`, `pytest.mark.skip`) in diff added lines.

DIFF-2.1.2. `noWeakenedGuards` flags newly added lint or type suppressions (`biome-ignore`, `eslint-disable`, `@ts-ignore`, `@ts-expect-error`, `//nolint`, `# noqa`) when they lack an inline explanation reason, while allowing suppressions that include a reason.

#### DIFF-2.2. Protected Paths

DIFF-2.2.1. `protectedPaths` flags any modified or deleted file in the diff matching configured glob patterns with a remediation hint.
