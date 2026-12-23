package specs_test

import (
	"testing"

	"github.com/Andrew-Sem/harness-linter/framework/spec"
	"github.com/Andrew-Sem/harness-linter/specs/extensions"
)

func TestDiscovery(t *testing.T) {
	f := spec.NewFeature(t, "discovery.md")

	f.RunParallel("nested doublestar ignore patterns match at any depth", func() spec.Custom {
		return extensions.NewScenario().
			Covers("DISC-1.1.1").
			GivenConfig(`{
				"files": {
					"useDefaultIgnores": false,
					"ignore": ["**/node_modules/**", "apps/*/dist/**", "**/README.md"]
				}
			}`).
			GivenFile("tools/e2e/node_modules/pkg/AGENTS.md", "# Ignored\n").
			GivenFile("apps/web/dist/AGENTS.md", "# Ignored\n").
			GivenFile("packages/ui/AGENTS.md", "# Guide\n").
			GivenFile("packages/ui/CLAUDE.md", "@AGENTS.md\n").
			GivenFile("packages/ui/README.md", "# Ignored readme\n").
			WhenLint().
			Then("none of the ignored paths produce findings").
			ExpectFindings()
	})

	f.RunParallel("trailing slash ignore pattern skips directory and descendants", func() spec.Custom {
		return extensions.NewScenario().
			Covers("DISC-1.1.2").
			GivenConfig(`{"files": {"ignore": ["scratch/"]}}`).
			GivenFile("scratch/AGENTS.md", "# Scratch\n").
			GivenFile("scratch/nested/AGENTS.md", "# Nested\n").
			WhenLint().
			Then("directory matched by trailing slash is skipped").
			ExpectFindings()
	})

	f.RunParallel("trailing slash ignore pattern does not ignore a regular file of the same name", func() spec.Custom {
		return extensions.NewScenario().
			Covers("DISC-1.1.4").
			GivenConfig(`{"files": {"ignore": ["AGENTS.md/"]}}`).
			GivenFile("AGENTS.md", "# Root\n").
			WhenLint().
			Then("regular file AGENTS.md is not ignored by directory-only AGENTS.md/").
			ExpectFindings(extensions.ExpectedFinding{
				Path: "AGENTS.md",
				Rule: "agents-missing-claude",
			})
	})

	f.RunParallel("directory negation in gitignore does not unignore files excluded by earlier file rules while wildcard negations survive pruning", func() spec.Custom {
		return extensions.NewScenario().
			Covers("DISC-1.2.3").
			GivenFile(".gitignore", "*.md\n!docs/\ngenerated/\n!gen*/AGENTS.md\n").
			GivenFile("docs/AGENTS.md", "- [Bad](missing.md)\n").
			GivenFile("generated/AGENTS.md", "- [Bad](missing2.md)\n").
			WhenLint().
			Then("docs/AGENTS.md stays ignored by *.md while wildcard-negated generated/AGENTS.md is linted").
			ExpectFindings(extensions.ExpectedFinding{
				Path:            "generated/AGENTS.md",
				Rule:            "agents-broken-link",
				MessageContains: "missing2.md",
			})
	})

	f.RunParallel("whitespace-only directory name is traversed without infinite recursion", func() spec.Custom {
		return extensions.NewScenario().
			Covers("DISC-2.1.3").
			GivenFile(" /AGENTS.md", "# Spaced dir\n").
			WhenLint().
			Then("whitespace-only directory is visited once and linted").
			ExpectFindings(extensions.ExpectedFinding{
				Path: " /AGENTS.md",
				Rule: "agents-missing-claude",
			})
	})

	f.RunParallel("invalid glob syntax in files.ignore returns config error", func() spec.Custom {
		return extensions.NewScenario().
			Covers("DISC-1.1.3").
			GivenConfig(`{"files": {"ignore": ["apps/[broken"]}}`).
			WhenLint().
			Then("config loader reports bad glob pattern").
			ExpectError("invalid ignore pattern")
	})

	f.RunParallel("default ignores skip nested node_modules and can be disabled", func() spec.Custom {
		return extensions.NewScenario().
			Covers("DISC-1.2.1").
			GivenFile(".opencode/node_modules/pkg/AGENTS.md", "# Vendor\n").
			GivenFile("apps/web/dist/AGENTS.md", "# Built\n").
			GivenFile("thoughts/AGENTS.md", "# Notes\n").
			WhenLint().
			Then("default ignores skip nested vendor and build directories").
			ExpectFindings()
	})

	f.RunParallel("disabling default ignores lints thoughts directory", func() spec.Custom {
		return extensions.NewScenario().
			Covers("DISC-1.2.1").
			GivenConfig(`{"files": {"useDefaultIgnores": false}}`).
			GivenFile("thoughts/AGENTS.md", "# Notes\n").
			WhenLint().
			Then("thoughts directory is linted when defaults are disabled").
			ExpectFindings(extensions.ExpectedFinding{
				Path: "thoughts/AGENTS.md",
				Rule: "agents-missing-claude",
			})
	})

	f.RunParallel("root and nested gitignore files are respected with negation", func() spec.Custom {
		return extensions.NewScenario().
			Covers("DISC-1.2.2").
			GivenFile(".gitignore", "# comment\n\n/rootonly/\n.artifacts/\n.claude/worktrees/\n!kept/\n").
			GivenFile("node_modules/pkg/AGENTS.md", "# Must never descend into config-ignored node_modules\n").
			GivenFile("rootonly/AGENTS.md", "# Ignored by anchored dir rule\n").
			GivenFile("nested/rootonly/AGENTS.md", "# Not ignored because /rootonly/ is root-anchored\n").
			GivenFile("nested/rootonly/CLAUDE.md", "@AGENTS.md\n").
			GivenFile(".artifacts/copy/AGENTS.md", "# Ignored\n").
			GivenFile(".claude/worktrees/wt1/AGENTS.md", "# Ignored\n").
			GivenFile("sub/.gitignore", "generated/\n!generated/AGENTS.md\n").
			GivenFile("sub/generated/skip/AGENTS.md", "# Ignored\n").
			GivenFile("sub/generated/AGENTS.md", "- [Missing](nope.md)\n").
			WhenLint().
			Then("gitignored directories are skipped while negated file is linted").
			ExpectFindings(extensions.ExpectedFinding{
				Path: "sub/generated/AGENTS.md",
				Rule: "agents-broken-link",
			})
	})

	f.RunParallel("useGitignore false ignores gitignore files", func() spec.Custom {
		return extensions.NewScenario().
			Covers("DISC-1.2.2").
			GivenConfig(`{"files": {"useGitignore": false}}`).
			GivenFile(".gitignore", ".artifacts/\n").
			GivenFile(".artifacts/AGENTS.md", "# Not ignored\n").
			WhenLint().
			Then("gitignore is bypassed when disabled").
			ExpectFindings(extensions.ExpectedFinding{
				Path: ".artifacts/AGENTS.md",
				Rule: "agents-missing-claude",
			})
	})

	f.RunParallel("exact on-disk casing is enforced for AGENTS.md", func() spec.Custom {
		return extensions.NewScenario().
			Covers("DISC-2.1.1").
			GivenFile("agents.md", "# Wrong case\n").
			GivenFile("CLAUDE.md", "@AGENTS.md\n").
			WhenLint().
			Then("lowercase agents.md does not satisfy pairing for CLAUDE.md").
			ExpectFindings(extensions.ExpectedFinding{
				Path: "CLAUDE.md",
				Rule: "claude-missing-agents",
			})
	})

	f.RunParallel("symlinked root directory is walked consistently", func() spec.Custom {
		return extensions.NewScenario().
			Covers("DISC-2.1.2").
			GivenFile("AGENTS.md", "# Root\n").
			WhenLint().
			Then("root findings are produced consistently").
			ExpectFindings(extensions.ExpectedFinding{
				Path: "AGENTS.md",
				Rule: "agents-missing-claude",
			})
	})
}
