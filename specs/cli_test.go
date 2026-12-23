package specs_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"testing"

	"github.com/Andrew-Sem/harness-linter/framework/spec"
	"github.com/Andrew-Sem/harness-linter/specs/contract"
	"github.com/Andrew-Sem/harness-linter/specs/extensions"
)

type cliCustom struct {
	covers []string
	fn     func() []spec.Problem
}

func (c cliCustom) Covered() []string   { return c.covers }
func (c cliCustom) Run() []spec.Problem { return c.fn() }

func TestCLI(t *testing.T) {
	f := spec.NewFeature(t, "cli.md")
	bins, err := extensions.BuildBinaries()
	if err != nil {
		t.Fatalf("build binaries: %v", err)
	}

	f.Run("help and version flags exit 0 on both binaries", func() spec.Custom {
		return cliCustom{
			covers: []string{"CLI-1.1.1"},
			fn: func() []spec.Problem {
				var problems []spec.Problem
				for _, bin := range []string{bins.Lint, bins.Fix} {
					for _, flag := range []string{"--help", "--version"} {
						out, err := extensions.RunCommand(bin, t.TempDir(), flag)
						if err != nil {
							problems = append(problems, spec.Problemf("%s %s error: %v", bin, flag, err))
							continue
						}
						if out.ExitCode != 0 {
							problems = append(problems, spec.Problemf("%s %s exit=%d stderr=%q", bin, flag, out.ExitCode, out.Stderr))
						}
						if strings.TrimSpace(out.Stdout) == "" {
							problems = append(problems, spec.Problemf("%s %s produced empty stdout", bin, flag))
						}
					}
				}
				return problems
			},
		}
	})

	f.Run("exit codes distinguish clean/warn (0), errors (1), and config/flag errors (2)", func() spec.Custom {
		return cliCustom{
			covers: []string{"CLI-1.1.2"},
			fn: func() []spec.Problem {
				var problems []spec.Problem

				warnDir := t.TempDir()
				writeDiskFile(t, filepath.Join(warnDir, "harnesslint.json"), `{"linter":{"rules":{"pairing":"warn"}}}`)
				writeDiskFile(t, filepath.Join(warnDir, "AGENTS.md"), "# Root\n")
				out, err := extensions.RunCommand(bins.Lint, warnDir, ".")
				if err != nil || out.ExitCode != contract.ExitOK {
					problems = append(problems, spec.Problemf("warn-only expected exit 0, got %d err=%v", out.ExitCode, err))
				}

				errDir := t.TempDir()
				writeDiskFile(t, filepath.Join(errDir, "AGENTS.md"), "# Root\n")
				out, err = extensions.RunCommand(bins.Lint, errDir, ".")
				if err != nil || out.ExitCode != contract.ExitFindings {
					problems = append(problems, spec.Problemf("findings expected exit 1, got %d err=%v", out.ExitCode, err))
				}

				badDir := t.TempDir()
				writeDiskFile(t, filepath.Join(badDir, "harnesslint.json"), `{"unknown": true}`)
				out, err = extensions.RunCommand(bins.Lint, badDir, ".")
				if err != nil || out.ExitCode != contract.ExitError {
					problems = append(problems, spec.Problemf("bad config expected exit 2, got %d err=%v", out.ExitCode, err))
				}

				out, err = extensions.RunCommand(bins.Lint, warnDir, "--no-such-flag")
				if err != nil || out.ExitCode != contract.ExitError {
					problems = append(problems, spec.Problemf("bad flag expected exit 2, got %d err=%v", out.ExitCode, err))
				}
				return problems
			},
		}
	})

	f.Run("null rule values and trailing closing delimiters fail with exit 2", func() spec.Custom {
		return cliCustom{
			covers: []string{"CLI-1.1.3"},
			fn: func() []spec.Problem {
				var problems []spec.Problem
				for _, cfg := range []string{
					`{"linter":{"rules":{"pairing":null}}}`,
					`{}}`,
					`{}]`,
				} {
					dir := t.TempDir()
					writeDiskFile(t, filepath.Join(dir, "harnesslint.json"), cfg)
					writeDiskFile(t, filepath.Join(dir, "AGENTS.md"), "# Root\n")
					out, err := extensions.RunCommand(bins.Lint, dir, ".")
					if err != nil || out.ExitCode != contract.ExitError {
						problems = append(problems, spec.Problemf("config %q expected exit 2, got %d err=%v stdout=%q", cfg, out.ExitCode, err, out.Stdout))
					}
				}
				return problems
			},
		}
	})

	f.Run("json format outputs valid json findings to stdout and empty stderr", func() spec.Custom {
		return cliCustom{
			covers: []string{"CLI-1.2.1"},
			fn: func() []spec.Problem {
				dir := t.TempDir()
				writeDiskFile(t, filepath.Join(dir, "AGENTS.md"), "# Root\n")
				out, err := extensions.RunCommand(bins.Lint, dir, "--format", "json", ".")
				if err != nil {
					return []spec.Problem{spec.Problemf("run error: %v", err)}
				}
				if out.ExitCode != contract.ExitFindings {
					return []spec.Problem{spec.Problemf("expected exit 1, got %d", out.ExitCode)}
				}
				if out.Stderr != "" {
					return []spec.Problem{spec.Problemf("expected empty stderr, got %q", out.Stderr)}
				}
				var parsed contract.LintResult
				if err := json.Unmarshal([]byte(out.Stdout), &parsed); err != nil {
					return []spec.Problem{spec.Problemf("invalid json: %v\n%s", err, out.Stdout)}
				}
				if len(parsed.Findings) != 1 || parsed.Findings[0].Rule != "agents-missing-claude" || parsed.Findings[0].Hint == "" {
					return []spec.Problem{spec.Problemf("unexpected parsed findings: %+v", parsed.Findings)}
				}
				return nil
			},
		}
	})

	f.Run("text format writes findings with hint to stdout and fatal errors to stderr", func() spec.Custom {
		return cliCustom{
			covers: []string{"CLI-1.2.2"},
			fn: func() []spec.Problem {
				dir := t.TempDir()
				writeDiskFile(t, filepath.Join(dir, "AGENTS.md"), "# Root\n")
				out, err := extensions.RunCommand(bins.Lint, dir, ".")
				if err != nil {
					return []spec.Problem{spec.Problemf("run error: %v", err)}
				}
				if !strings.Contains(out.Stdout, "agents-missing-claude") || !strings.Contains(out.Stdout, "hint:") {
					return []spec.Problem{spec.Problemf("expected rule and hint on stdout, got %q", out.Stdout)}
				}
				badOut, err := extensions.RunCommand(bins.Lint, dir, "/path/that/does/not/exist/harnesslint-test")
				if err != nil {
					return []spec.Problem{spec.Problemf("run error: %v", err)}
				}
				if badOut.ExitCode != contract.ExitError || strings.TrimSpace(badOut.Stderr) == "" {
					return []spec.Problem{spec.Problemf("expected exit 2 and stderr message, got exit=%d stderr=%q", badOut.ExitCode, badOut.Stderr)}
				}
				return nil
			},
		}
	})

	f.Run("v0.1 harnesslint.json format remains compatible", func() spec.Custom {
		return cliCustom{
			covers: []string{"CLI-2.1.1"},
			fn: func() []spec.Problem {
				dir := t.TempDir()
				writeDiskFile(t, filepath.Join(dir, "harnesslint.json"), `{
					"files": { "ignore": ["ignored/**"] },
					"linter": { "rules": { "pairing": true, "claudeInclude": true, "brokenLinks": false } }
				}`)
				writeDiskFile(t, filepath.Join(dir, "AGENTS.md"), "- [Missing](docs/missing.md)\n")
				writeDiskFile(t, filepath.Join(dir, "CLAUDE.md"), "@AGENTS.md\n")
				writeDiskFile(t, filepath.Join(dir, "ignored", "AGENTS.md"), "# Ignored\n")
				out, err := extensions.RunCommand(bins.Lint, dir, ".")
				if err != nil {
					return []spec.Problem{spec.Problemf("run error: %v", err)}
				}
				if out.ExitCode != contract.ExitOK {
					return []spec.Problem{spec.Problemf("expected exit 0, got %d stdout=%q stderr=%q", out.ExitCode, out.Stdout, out.Stderr)}
				}
				return nil
			},
		}
	})

	f.Run("compiled binary walks symlinked repo root", func() spec.Custom {
		return cliCustom{
			covers: []string{"CLI-2.2.1"},
			fn: func() []spec.Problem {
				base := t.TempDir()
				realDir := filepath.Join(base, "real")
				linkDir := filepath.Join(base, "link")
				writeDiskFile(t, filepath.Join(realDir, "AGENTS.md"), "# Real\n")
				if err := os.Symlink(realDir, linkDir); err != nil {
					return []spec.Problem{spec.Problemf("symlink: %v", err)}
				}
				out, err := extensions.RunCommand(bins.Lint, base, linkDir)
				if err != nil {
					return []spec.Problem{spec.Problemf("run error: %v", err)}
				}
				if out.ExitCode != contract.ExitFindings || !strings.Contains(out.Stdout, "agents-missing-claude") {
					return []spec.Problem{spec.Problemf("expected agents-missing-claude on symlink root, got exit=%d stdout=%q stderr=%q", out.ExitCode, out.Stdout, out.Stderr)}
				}
				return nil
			},
		}
	})

	f.Run("compiled binary enforces exact casing for agents.md on disk", func() spec.Custom {
		return cliCustom{
			covers: []string{"CLI-2.2.2"},
			fn: func() []spec.Problem {
				dir := t.TempDir()
				writeDiskFile(t, filepath.Join(dir, "agents.md"), "# Wrong case\n")
				writeDiskFile(t, filepath.Join(dir, "CLAUDE.md"), "@AGENTS.md\n")
				out, err := extensions.RunCommand(bins.Lint, dir, ".")
				if err != nil {
					return []spec.Problem{spec.Problemf("run error: %v", err)}
				}
				if out.ExitCode != contract.ExitFindings || !strings.Contains(out.Stdout, "claude-missing-agents") {
					return []spec.Problem{spec.Problemf("expected claude-missing-agents for lowercase agents.md, got exit=%d stdout=%q", out.ExitCode, out.Stdout)}
				}
				return nil
			},
		}
	})

	f.Run("compiled harnessfix creates missing CLAUDE.md and exits 0", func() spec.Custom {
		return cliCustom{
			covers: []string{"CLI-2.2.3"},
			fn: func() []spec.Problem {
				dir := t.TempDir()
				writeDiskFile(t, filepath.Join(dir, "AGENTS.md"), "# Root\n")
				out, err := extensions.RunCommand(bins.Fix, dir, ".")
				if err != nil {
					return []spec.Problem{spec.Problemf("run error: %v", err)}
				}
				if out.ExitCode != contract.ExitOK {
					return []spec.Problem{spec.Problemf("expected exit 0, got %d stdout=%q stderr=%q", out.ExitCode, out.Stdout, out.Stderr)}
				}
				content, err := os.ReadFile(filepath.Join(dir, "CLAUDE.md"))
				if err != nil || string(content) != "@AGENTS.md\n" {
					return []spec.Problem{spec.Problemf("expected created CLAUDE.md, err=%v content=%q", err, string(content))}
				}
				return nil
			},
		}
	})

	f.Run("compiled binary safely handles FIFO, /dev/zero symlink, ENOTDIR link, whitespace dir, and escaping symlink", func() spec.Custom {
		return cliCustom{
			covers: []string{"CLI-2.2.4"},
			fn: func() []spec.Problem {
				base := t.TempDir()
				repo := filepath.Join(base, "repo")
				outside := filepath.Join(base, "outside.md")
				writeDiskFile(t, outside, "# Outside\n")
				writeDiskFile(t, filepath.Join(repo, "AGENTS.md"), "- [BadDir](AGENTS.md/foo.md)\n- [Nul](bad%00path)\n- [Outside](escape.md)\n@escape.md\n")
				writeDiskFile(t, filepath.Join(repo, "CLAUDE.md"), "@AGENTS.md\n")
				if err := os.MkdirAll(filepath.Join(repo, " "), 0o755); err != nil {
					return []spec.Problem{spec.Problemf("mkdir space: %v", err)}
				}
				if err := os.Symlink(outside, filepath.Join(repo, "escape.md")); err != nil {
					return []spec.Problem{spec.Problemf("symlink outside: %v", err)}
				}
				if runtime.GOOS != "windows" {
					if err := syscall.Mkfifo(filepath.Join(repo, "pipe.fifo"), 0o600); err != nil {
						return []spec.Problem{spec.Problemf("mkfifo: %v", err)}
					}
					if err := os.Symlink("/dev/zero", filepath.Join(repo, "zero.link")); err != nil {
						return []spec.Problem{spec.Problemf("symlink /dev/zero: %v", err)}
					}
				}
				out, err := extensions.RunCommand(bins.Lint, repo, ".")
				if err != nil {
					return []spec.Problem{spec.Problemf("run error: %v", err)}
				}
				if out.ExitCode != contract.ExitFindings {
					return []spec.Problem{spec.Problemf("expected exit 1, got %d stdout=%q stderr=%q", out.ExitCode, out.Stdout, out.Stderr)}
				}
				if !strings.Contains(out.Stdout, "AGENTS.md/foo.md") || !strings.Contains(out.Stdout, "broken-include") || !strings.Contains(out.Stdout, "agents-broken-link") {
					return []spec.Problem{spec.Problemf("expected broken link and include findings, got %q", out.Stdout)}
				}
				return nil
			},
		}
	})
}

func writeDiskFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}
