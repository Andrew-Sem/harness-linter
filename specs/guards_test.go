package specs_test

import (
	"testing"

	"github.com/Andrew-Sem/harness-linter/framework/spec"
	"github.com/Andrew-Sem/harness-linter/specs/contract"
	"github.com/Andrew-Sem/harness-linter/specs/extensions"
)

func TestGuards(t *testing.T) {
	f := spec.NewFeature(t, "guards.md")

	f.RunParallel("machinePaths catches absolute user paths and worktree paths", func() spec.Custom {
		return extensions.NewScenario().
			Covers("GUARD-1.1.1").
			GivenFile("docs/spec.md",
				"Open /Users/andrew/Projects/app/src/a.ts\n"+
					"Windows C:\\Users\\bob\\repo\\file.go\n"+
					"Worktree .claude/worktrees/fix-1/a.ts\n").
			WhenLint().
			Then("all three machine-specific paths are flagged").
			ExpectFindings(
				extensions.ExpectedFinding{Path: "docs/spec.md", Rule: "machine-path", Line: 1},
				extensions.ExpectedFinding{Path: "docs/spec.md", Rule: "machine-path", Line: 2},
				extensions.ExpectedFinding{Path: "docs/spec.md", Rule: "machine-path", Line: 3},
			)
	})

	f.RunParallel("machinePaths ignores placeholder user paths and respects severity", func() spec.Custom {
		return extensions.NewScenario().
			Covers("GUARD-1.1.2").
			GivenConfig(`{"linter": {"rules": {"machinePaths": "warn"}}}`).
			GivenFile("docs/spec.md",
				"Example: /Users/<user>/repo and /home/{name}/app\n"+
					"Real: /home/alice/repo\n").
			WhenLint().
			Then("only real path is flagged as warning").
			ExpectFindings(extensions.ExpectedFinding{
				Path:     "docs/spec.md",
				Rule:     "machine-path",
				Severity: contract.SeverityWarn,
				Line:     2,
			})
	})

	f.RunParallel("staleCommands checks justfile, package.json, and Makefile commands", func() spec.Custom {
		return extensions.NewScenario().
			Covers("GUARD-1.2.1").
			GivenFile("justfile", "var := \"a:b\"\nverify:\n\techo ok\n@quiet-check:\n\techo quiet\ndeploy env=\"staging\":\n\techo {{env}}\n").
			GivenFile("package.json", `{"scripts": {"lint": "harnesslint ."}}`).
			GivenFile("Makefile", "VAR := 1\nbuild:\n\tgo build ./...\n").
			GivenFile("AGENTS.md",
				"Run `just verify`, `just quiet-check`, `just deploy`, `just gone`, `pnpm run lint`, `yarn install`, `yarn lint`, `yarn ghost-script`, `npm run missing`, `make build`, `make ghost`.\n\n"+
					"```bash\n# just commented-out\n```\n").
			GivenFile("CLAUDE.md", "@AGENTS.md\n").
			WhenLint().
			Then("missing commands are flagged while existing quiet recipes, yarn builtins, and shell comments pass").
			ExpectFindings(
				extensions.ExpectedFinding{Path: "AGENTS.md", Rule: "stale-command", MessageContains: "just gone"},
				extensions.ExpectedFinding{Path: "AGENTS.md", Rule: "stale-command", MessageContains: "yarn ghost-script"},
				extensions.ExpectedFinding{Path: "AGENTS.md", Rule: "stale-command", MessageContains: "npm run missing"},
				extensions.ExpectedFinding{Path: "AGENTS.md", Rule: "stale-command", MessageContains: "make ghost"},
			)
	})

	f.RunParallel("staleCommands skips runners whose manifest does not exist and ignores text fences", func() spec.Custom {
		return extensions.NewScenario().
			Covers("GUARD-1.2.2").
			GivenFile("package.json", `{"scripts": {"test": "go test"}}`).
			GivenFile("AGENTS.md",
				"Run `just anything` and `pnpm run test`.\n\n"+
					"```text\npnpm run example-only\n```\n").
			GivenFile("CLAUDE.md", "@AGENTS.md\n").
			WhenLint().
			Then("no stale command findings are reported").
			ExpectFindings()
	})

	f.RunParallel("contextBudget flags oversized single file and cumulative inheritance chain", func() spec.Custom {
		return extensions.NewScenario().
			Covers("GUARD-1.3.1").
			GivenConfig(`{
				"linter": {
					"rules": {
						"contextBudget": { "level": "error", "maxLines": 4, "maxChainLines": 6 }
					}
				}
			}`).
			GivenFile("AGENTS.md", "1\n2\n3\n4\n5\n").
			GivenFile("CLAUDE.md", "@AGENTS.md\n").
			GivenFile("sub/AGENTS.md", "a\nb\n").
			GivenFile("sub/CLAUDE.md", "@AGENTS.md\n").
			WhenLint().
			Then("both single-file and chain limits are reported").
			ExpectFindings(
				extensions.ExpectedFinding{Path: "AGENTS.md", Rule: "agents-context-budget", MessageContains: "maxLines"},
				extensions.ExpectedFinding{Path: "sub/AGENTS.md", Rule: "agents-context-budget", MessageContains: "maxChainLines"},
			)
	})

	f.RunParallel("agentTooling validates SKILL.md frontmatter and local links", func() spec.Custom {
		return extensions.NewScenario().
			Covers("GUARD-1.4.1").
			GivenFile(".agents/skills/good/SKILL.md", "---\nname: good\ndescription: >\n  Short\n  valid desc.\n---\nSee [helper](run.sh).\n").
			GivenFile(".agents/skills/good/run.sh", "#!/bin/sh\n").
			GivenFile(".agents/skills/bad/SKILL.md", "---\nname: wrong\ndescription: A very long description that exceeds the configured limit.\n---\nSee [missing](nope.sh).\n").
			GivenConfig(`{"linter": {"rules": {"brokenLinks": "off", "agentTooling": {"level": "error", "maxDescriptionChars": 30}}}}`).
			WhenLint().
			Then("mismatched name, long description, and broken skill link are reported").
			ExpectFindings(
				extensions.ExpectedFinding{Path: ".agents/skills/bad/SKILL.md", Rule: "skill-invalid-frontmatter", MessageContains: "name"},
				extensions.ExpectedFinding{Path: ".agents/skills/bad/SKILL.md", Rule: "skill-invalid-frontmatter", MessageContains: "description"},
				extensions.ExpectedFinding{Path: ".agents/skills/bad/SKILL.md", Rule: "agents-broken-link", MessageContains: "nope.sh"},
			)
	})

	f.RunParallel("agentTooling validates Claude hook script existence and executable bit", func() spec.Custom {
		return extensions.NewScenario().
			Covers("GUARD-1.4.2").
			GivenExecutableFile("scripts/ok-hook.sh", "#!/bin/sh\n").
			GivenFile("scripts/no-exec.sh", "#!/bin/sh\n").
			GivenFile(".claude/settings.json", `{
				"hooks": {
					"PreToolUse": [
						{ "hooks": [
							{ "type": "command", "command": "./scripts/ok-hook.sh" },
							{ "type": "command", "command": "$CLAUDE_PROJECT_DIR/scripts/no-exec.sh" },
							{ "type": "command", "command": "./scripts/missing.sh" }
						]}
					]
				}
			}`).
			WhenLint().
			Then("missing and non-executable hook scripts are reported").
			ExpectFindings(
				extensions.ExpectedFinding{Path: ".claude/settings.json", Rule: "hook-not-executable", MessageContains: "scripts/no-exec.sh"},
				extensions.ExpectedFinding{Path: ".claude/settings.json", Rule: "hook-missing-script", MessageContains: "scripts/missing.sh"},
			)
	})

	f.RunParallel("repoHygiene catches merge conflict markers and broken symlinks but allows Setext headings", func() spec.Custom {
		return extensions.NewScenario().
			Covers("GUARD-2.1.1").
			GivenFile("docs/title.md", "Heading\n=======\n").
			GivenFile("src/app.ts", "const a = 1;\n<<<<<<< HEAD\nconst b = 2;\n=======\nconst b = 3;\n>>>>>>> dev\n").
			GivenBrokenSymlink("docs/dangling.md").
			WhenLint().
			Then("conflict marker and broken symlink are flagged while Setext heading passes").
			ExpectFindings(
				extensions.ExpectedFinding{Path: "src/app.ts", Rule: "merge-conflict-marker", Line: 2},
				extensions.ExpectedFinding{Path: "docs/dangling.md", Rule: "broken-symlink"},
			)
	})

	f.RunParallel("importBoundaries enforces declarative layer restrictions across TS, Go, and Python", func() spec.Custom {
		return extensions.NewScenario().
			Covers("GUARD-2.2.1").
			GivenConfig(`{
				"linter": {
					"rules": {
						"importBoundaries": [
							{
								"from": "apps/frontend/**",
								"disallow": ["apps/backend/internal/**"],
								"hint": "Import from packages/api instead."
							},
							{
								"from": "pkg/domain/**",
								"disallow": ["internal/infra/**"],
								"hint": "Keep domain pure."
							}
						]
					}
				}
			}`).
			GivenFile("apps/frontend/src/page.ts", "// import { nope } from \"../../../apps/backend/internal/ignored\";\nimport {\n  db,\n} from \"../../../apps/backend/internal/db\";\n").
			GivenFile("pkg/domain/user.go", "package domain\nimport \"example.com/app/internal/infra/sql\"\n").
			GivenFile("apps/frontend/src/ok.py", "from packages.api import client\n").
			WhenLint().
			Then("disallowed TS and Go imports are flagged with hints").
			ExpectFindings(
				extensions.ExpectedFinding{Path: "apps/frontend/src/page.ts", Rule: "import-boundary", HintContains: "packages/api"},
				extensions.ExpectedFinding{Path: "pkg/domain/user.go", Rule: "import-boundary", HintContains: "Keep domain pure"},
			)
	})

	f.RunParallel("customRules evaluates declarative regex guards and rejects invalid regexes", func() spec.Custom {
		return extensions.NewScenario().
			Covers("GUARD-2.3.1").
			GivenConfig(`{
				"linter": {
					"rules": {
						"customRules": [
							{
								"id": "no-console-error",
								"pattern": "console\\.error\\(",
								"include": ["src/**/*.ts"],
								"exclude": ["src/logger.ts"],
								"message": "Use structured logger instead of console.error",
								"hint": "Call emitWideEvent() from src/logger.ts",
								"level": "error"
							}
						]
					}
				}
			}`).
			GivenFile("src/logger.ts", "export function log(e: unknown) { console.error(e); }\n").
			GivenFile("src/service.ts", "export function run() {\n  console.error('boom');\n}\n").
			WhenLint().
			Then("excluded logger passes and service triggers custom rule").
			ExpectFindings(extensions.ExpectedFinding{
				Path:         "src/service.ts",
				Rule:         "no-console-error",
				Line:         2,
				HintContains: "emitWideEvent",
			})
	})

	f.RunParallel("customRules rejects invalid regex at config load time", func() spec.Custom {
		return extensions.NewScenario().
			Covers("GUARD-2.3.1").
			GivenConfig(`{
				"linter": {
					"rules": {
						"customRules": [
							{ "id": "bad", "pattern": "[unclosed", "message": "oops" }
						]
					}
				}
			}`).
			WhenLint().
			Then("invalid regex fails configuration loading").
			ExpectError("invalid custom rule regex")
	})
}
