# Harness Linter

Language-agnostic repository harness linter and safe fixer for coding-agent codebases.

Ships as an npm package with prebuilt native Go binaries. No Go toolchain is required in downstream repositories.

## Install

```sh
npm install --save-dev @andrew-semyonov/harness-linter
```

## Usage

```sh
npx harnesslint .
npx harnesslint --format json .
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
- `contextBudget`: enforces per-file `AGENTS.md` size limits (default `maxLines: 100`, `maxChars: 8000`).
- `brokenLinks` / `brokenAnchors`: validates markdown links (files, directories, `#heading` anchors, including same-page and percent-encoded UTF-8 anchors) in `AGENTS.md`, skipping code blocks and HTML comments.
- `includeGraph`: validates `@path/to/file` directives (including transitive includes), prevents symlink escapes, and detects cycles in linear time.
- `machinePaths`: flags local user paths (`/Users/<name>/...`, `/home/<name>/...`, `C:\Users\...`, `C:/Users/...`, `C:\\Users\\...`, `file:///...`) and local worktree paths across markdown and agent config files.
- `repoHygiene`: detects unresolved Git merge conflict blocks (streaming, including >2 MiB and UTF-16 files, skipping Markdown code fences) and broken symlinks, safely ignoring non-regular files (FIFOs, sockets, device nodes).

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
      "contextBudget": {
        "level": "error",
        "maxLines": 100,
        "maxChars": 8000
      },
      "brokenLinks": "error",
      "machinePaths": "error",
      "repoHygiene": "error"
    }
  }
}
```

`.gitignore` files (root and nested) and default ignores (`**/.git/**`, `**/node_modules/**`, `**/dist/**`, `**/vendor/**`, `thoughts/**`, `bin/**`) are respected by default. Set `files.useGitignore: false` or `files.useDefaultIgnores: false` to override.

## Architecture

Behavior is specified by numbered contracts in `specs/*.md` and verified by executable specifications in `specs/*_test.go` using `framework/spec`. `internal/` is completely replaceable from the contracts and specs.
