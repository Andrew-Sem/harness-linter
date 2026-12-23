# CLI Interface and Compatibility

Contract for the `harnesslint` and `harnessfix` binaries, flags, output formats, exit codes, and v0.1 configuration compatibility.

## Clauses

### CLI-1. Flags and Output

#### CLI-1.1. Help, Version, and Exit Codes

CLI-1.1.1. `harnesslint --help` and `harnessfix --help` print usage to stdout and exit with code 0; `--version` prints the version and exits with code 0.

CLI-1.1.2. `harnesslint` exits with code 0 when there are no error findings (including when only warnings exist), code 1 when at least one error finding exists, and code 2 on invalid flags, bad config, or runtime errors.

CLI-1.1.3. JSON `null` rule values and malformed trailing closing delimiters (`{}}`, `{}]`) in `harnesslint.json` fail with exit code 2, and stdout write failures on `--help`/`--version` return exit code 2.

#### CLI-1.2. Formats and Streams

CLI-1.2.1. `harnesslint --format json` writes a valid JSON object containing `findings` (with `path`, optional `line`, `rule`, `severity`, `message`, `hint`) to stdout and nothing to stderr on normal runs.

CLI-1.2.2. Text output includes rule, severity, path (and line when available), message, and hint on stdout, while fatal errors go to stderr.

### CLI-2. Compatibility and Real OS Guarantees

#### CLI-2.1. v0.1 Config Compatibility

CLI-2.1.1. Existing v0.1 `harnesslint.json` configs using `files.ignore` and boolean `linter.rules` (`pairing`, `claudeInclude`, `brokenLinks`) load without error and preserve rule semantics.

#### CLI-2.2. Real OS Integration

CLI-2.2.1. Running the compiled `harnesslint` binary against a symlinked repository root lints the target directory and reports findings.

CLI-2.2.2. Running the compiled `harnesslint` binary on a directory containing lowercase `agents.md` does not treat it as canonical `AGENTS.md`, even on case-insensitive macOS filesystems.

CLI-2.2.3. Running the compiled `harnessfix` binary creates missing `CLAUDE.md` shims and prints applied fixes and remaining findings cleanly.

CLI-2.2.4. Running the compiled `harnesslint` binary on a directory containing a FIFO, a symlink to `/dev/zero`, an `ENOTDIR` link (`AGENTS.md/foo.md`), a whitespace-only directory (`" "`), and a symlink escaping the repository root completes safely without hanging, OOMing, or crashing.
