# Harness Linter

Deterministic repository harness linter and safe fixer for coding-agent codebases.

Ships as an npm package with prebuilt native Go binaries. No Go toolchain is required in downstream repositories.

## Install

```sh
npm install --save-dev @andrew-semyonov/harness-linter
```

## Usage

```sh
npx harnesslint .
npx harnesslint --format json .
npx harnesslint --changed .
npx harnessfix .
```

Exit codes:
- `0`: clean (or warnings only)
- `1`: one or more error findings
- `2`: invalid flags, invalid config, or runtime error

## Rules

All rules are configurable in `harnesslint.json` using booleans (`true`/`false`), severities (`"off"`, `"warn"`, `"error"`), or rule-specific objects:

- `pairing`: keeps `AGENTS.md` paired with sibling shims (default `CLAUDE.md`).
- `claudeInclude`: requires sibling shims to contain only `@AGENTS.md`.
- `nestedGuide`: prevents conflicting `README.md` / `index.md` files (`mode: "conflict"` by default, or `"forbid"`).
- `brokenLinks` / `brokenAnchors`: validates markdown links (files, directories, `#heading` anchors) in `AGENTS.md` and `SKILL.md`, skipping code blocks.
- `includeGraph`: validates `@path/to/file` directives and detects cycles.
- `operationalDocPaths`: optional check for inline-code paths in `README.md` and `AGENTS.md` (disabled by default).
- `machinePaths`: flags local user paths (`/Users/<user>/...`, `C:\Users\<user>\...`) and worktree paths in markdown and agent configs.
- `staleCommands`: verifies `just`, `npm run`, `pnpm run`, `yarn run`, and `make` commands in docs against `justfile`, `package.json`, and `Makefile`.
- `contextBudget`: enforces `maxLines` per `AGENTS.md` and `maxChainLines` across inherited `AGENTS.md` chains plus `@include` files.
- `agentTooling`: validates `.agents/skills/*/SKILL.md` frontmatter/links and `.claude/settings.json` hook scripts (`+x` and existence).
- `repoHygiene`: flags merge conflict markers and broken symlinks.
- `importBoundaries`: declarative `from` -> `disallow` import rules across TS/JS, Go, and Python.
- `customRules`: declarative regex rules with `include`, `exclude`, `message`, and `hint`.
- `noWeakenedGuards` / `protectedPaths`: diff-aware guards (`--changed`, `--staged`, `--base`) catching added test skips, unexplained lint suppressions, and edits to protected files.

## Configuration

Add `harnesslint.json` at the repository root:

```json
{
  "files": {
    "useGitignore": true,
    "ignore": [
      "coverage/**",
      "fixtures/generated/**"
    ]
  },
  "linter": {
    "rules": {
      "pairing": "error",
      "claudeInclude": "error",
      "brokenLinks": "error",
      "machinePaths": "error",
      "staleCommands": "error",
      "contextBudget": {
        "level": "warn",
        "maxLines": 200,
        "maxChainLines": 400
      }
    }
  }
}
```

`.gitignore` files (root and nested) and default ignores (`**/.git/**`, `**/node_modules/**`, `**/dist/**`, `**/vendor/**`, `thoughts/**`, `bin/**`) are respected by default. Set `files.useGitignore: false` or `files.useDefaultIgnores: false` to override.

## Architecture

Behavior is specified by numbered contracts in `specs/*.md` and verified by executable specifications in `specs/*_test.go` using `framework/spec`. `internal/` is completely replaceable from the contracts and specs.
