# Algorithmic Harness Guards

Contract for language-agnostic, deterministic guardrails over agent instructions and repository file hygiene.

## Clauses

### GUARD-1. Context Budget

#### GUARD-1.1. Per-File `AGENTS.md` Limits

GUARD-1.1.1. `contextBudget` is enabled by default with `maxLines: 100` and `maxChars: 8000` per `AGENTS.md` file (no cumulative chain limit), reporting `agents-context-budget` when either limit is exceeded.

GUARD-1.1.2. `contextBudget` limits and severity (`"off"`, `"warn"`, `"error"`) are configurable in `harnesslint.json`.

GUARD-1.1.3. `contextBudget` counts lines consistently for LF (`\n`) and CRLF (`\r\n`) files.

### GUARD-2. Machine-Specific Paths

#### GUARD-2.1. User-Machine and Worktree Path Detection

GUARD-2.1.1. `machinePaths` flags absolute user-machine paths with a subpath (`/Users/<name>/<path>`, `/home/<name>/<path>`, Unicode usernames, `/mnt/c/Users/<name>/<path>`, `C:\Users\<name>\...`, `C:/Users/<name>/...`, JSON-escaped `C:\\Users\\<name>\\...`, `file:///...`, `vscode://file/...`) and local worktree paths (`.claude/worktrees/`, `.codex/worktrees/`, `.t3/worktrees/`, `.cursor/worktrees/`, `.git/worktrees/`, `.worktrees/`, with or without `./`) across markdown and agent config files (including root `.mcp.json` and nested `.claude/`/`.codex/`/`.cursor/`).

GUARD-2.1.2. `machinePaths` catches paths after common delimiters (`=`, `:`, `*`, `<`, `>`), reports all distinct violations per line, ignores HTTP/web routes (`/home/dashboard`, `/Users/login`), macOS `/Users/Shared/`, and placeholder usernames (`<user>`, `{name}`, `$USER`, `username`, `your-name`, `your_name`, `example`) even before sentence punctuation, without applying username placeholders to worktree names.

GUARD-2.1.3. `machinePaths` catches colon-delimited Unix paths (`cwd:/home/<user>/app`), separates colon-joined paths (`PATH=/home/<user>/bin:/home/<user2>/bin`), catches quoted Windows usernames with spaces (`"C:\Users\<first last>\repo"`) and Windows backslash worktree paths (`C:\src\.git\worktrees\<wt>`), and does not false-positive on HTTP/HTTPS URLs containing `.worktrees` or `/mnt/c/Users/`.

### GUARD-3. Repository Hygiene

#### GUARD-3.1. Conflict Markers and Broken Symlinks

GUARD-3.1.1. `repoHygiene` detects unresolved Git merge conflict blocks (`<<<<<<<` + `=======` + `>>>>>>>` of width >= 7, labeled or unlabeled, including diff3 `|||||||`, UTF-8 BOM, UTF-16 with BOM, and files larger than 2 MiB) via streaming without loading binary files into memory, skipping Markdown fenced code blocks and lone unpaired `>>>>>>>` lines.

GUARD-3.1.2. `repoHygiene` flags genuinely broken symlinks (`ENOENT`/`ELOOP`/`ENOTDIR`), never reads through valid symlinks or non-regular files (FIFOs, sockets, device nodes like `/dev/zero`), and skips unreadable files gracefully instead of crashing.

GUARD-3.1.3. `repoHygiene` tracks nested conflict markers accurately (reporting outer conflicts even with inner or unmatched openers and ignoring Markdown fences inside an active conflict) and scans both UTF-8/ASCII and UTF-16 files in bounded memory (including huge single-line files without newlines).
