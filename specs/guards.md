# Algorithmic Agent Guards

Contract for deterministic, zero-LLM guardrails that catch common coding-agent failure modes.

## Clauses

### GUARD-1. Harness Hygiene

#### GUARD-1.1. Machine-Specific Paths

GUARD-1.1.1. `machinePaths` flags absolute user-machine paths (`/Users/<name>/...`, `/home/<name>/...`, `C:\Users\<name>\...`) and local worktree paths (`.claude/worktrees/...`, `.worktrees/...`) in markdown and agent configuration files.

GUARD-1.1.2. `machinePaths` ignores obvious placeholder paths such as `/Users/<user>/...` or `/home/{user}/...` and respects rule severity configuration.

#### GUARD-1.2. Stale Commands

GUARD-1.2.1. `staleCommands` extracts `just <recipe>`, `npm run <script>`, `pnpm run <script>`, `yarn <script>`, and `make <target>` references from `AGENTS.md`, `README.md`, and `SKILL.md` and flags commands missing from the repository's `justfile`, `package.json`, or `Makefile` when those manifests exist.

GUARD-1.2.2. `staleCommands` skips commands when the corresponding manifest file does not exist in the repository and ignores fenced example blocks marked `text` or non-command prose.

#### GUARD-1.3. Context Budget

GUARD-1.3.1. `contextBudget` reports `agents-context-budget` when an `AGENTS.md` exceeds `maxLines` or when the cumulative root-to-leaf `AGENTS.md` inheritance chain plus transitive `@include` files exceeds `maxChainLines`.

#### GUARD-1.4. Agent Tooling

GUARD-1.4.1. `agentTooling` validates `.agents/skills/*/SKILL.md` frontmatter (`name` matching folder name, non-empty `description` within `maxDescriptionChars`) and local markdown links inside `SKILL.md`.

GUARD-1.4.2. `agentTooling` validates command hook scripts referenced in `.claude/settings.json` (and `.claude/settings.local.json`), flagging missing scripts or scripts without the executable bit.

### GUARD-2. Repository and Code Guards

#### GUARD-2.1. Repo Hygiene

GUARD-2.1.1. `repoHygiene` flags unresolved Git merge conflict markers (`<<<<<<<`, `=======`, `>>>>>>>`) and broken symlinks in non-ignored files.

#### GUARD-2.2. Import Boundaries

GUARD-2.2.1. `importBoundaries` enforces declarative `from` -> `disallow` rules with custom `hint` across TypeScript/JavaScript, Go, and Python import statements.

#### GUARD-2.3. Custom Regex Rules

GUARD-2.3.1. `customRules` evaluates declarative regex rules (`id`, `pattern`, `include`, `exclude`, `message`, `hint`, `level`) and rejects invalid regular expressions at config load time.
