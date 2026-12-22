package specs_test

import (
	"testing"

	"github.com/Andrew-Sem/harness-linter/framework/spec"
	"github.com/Andrew-Sem/harness-linter/specs/contract"
	"github.com/Andrew-Sem/harness-linter/specs/extensions"
)

func TestPairing(t *testing.T) {
	f := spec.NewFeature(t, "pairing.md")

	f.RunParallel("AGENTS.md without CLAUDE.md reports missing shim with hint", func() spec.Custom {
		return extensions.NewScenario().
			Covers("PAIR-1.1.1").
			GivenFile("AGENTS.md", "# Root\n").
			WhenLint().
			Then("missing CLAUDE.md is reported with remediation hint").
			ExpectFindings(extensions.ExpectedFinding{
				Path:         "AGENTS.md",
				Rule:         "agents-missing-claude",
				Severity:     contract.SeverityError,
				HintContains: "harnessfix",
			})
	})

	f.RunParallel("CLAUDE.md without AGENTS.md reports missing canonical guide", func() spec.Custom {
		return extensions.NewScenario().
			Covers("PAIR-1.1.2").
			GivenFile("CLAUDE.md", "@AGENTS.md\n").
			WhenLint().
			Then("missing AGENTS.md is reported").
			ExpectFindings(extensions.ExpectedFinding{
				Path:     "CLAUDE.md",
				Rule:     "claude-missing-agents",
				Severity: contract.SeverityError,
			})
	})

	f.RunParallel("CLAUDE.md with extra text reports invalid content", func() spec.Custom {
		return extensions.NewScenario().
			Covers("PAIR-1.1.3").
			GivenFile("AGENTS.md", "# Root\n").
			GivenFile("CLAUDE.md", "custom instructions\n").
			WhenLint().
			Then("invalid shim content is reported").
			ExpectFindings(extensions.ExpectedFinding{
				Path:     "CLAUDE.md",
				Rule:     "claude-invalid-content",
				Severity: contract.SeverityError,
			})
	})

	f.RunParallel("pairing supports warn level and custom shim list", func() spec.Custom {
		return extensions.NewScenario().
			Covers("PAIR-1.1.4").
			GivenConfig(`{
				"linter": {
					"rules": {
						"pairing": { "level": "warn", "shims": ["CLAUDE.md", "GEMINI.md"] },
						"claudeInclude": "off"
					}
				}
			}`).
			GivenFile("AGENTS.md", "# Root\n").
			GivenFile("CLAUDE.md", "custom\n").
			WhenLint().
			Then("missing custom shim is reported as warning while claudeInclude is off").
			ExpectFindings(extensions.ExpectedFinding{
				Path:     "AGENTS.md",
				Rule:     "agents-missing-shim",
				Severity: contract.SeverityWarn,
			})
	})

	f.RunParallel("default nestedGuide conflict mode allows standalone README but rejects conflict with AGENTS.md", func() spec.Custom {
		return extensions.NewScenario().
			Covers("PAIR-1.2.1").
			GivenFile("packages/ui/README.md", "# Standalone package docs\n").
			GivenFile("apps/web/AGENTS.md", "# Web agent guide\n").
			GivenFile("apps/web/CLAUDE.md", "@AGENTS.md\n").
			GivenFile("apps/web/README.md", "# Conflicting readme\n").
			WhenLint().
			Then("only conflicting README next to AGENTS.md is flagged").
			ExpectFindings(extensions.ExpectedFinding{
				Path: "apps/web/README.md",
				Rule: "nested-guide-file",
			})
	})

	f.RunParallel("nestedGuide forbid mode rejects any nested README or index.md", func() spec.Custom {
		return extensions.NewScenario().
			Covers("PAIR-1.2.2").
			GivenConfig(`{"linter": {"rules": {"nestedGuide": {"level": "error", "mode": "forbid"}}}}`).
			GivenFile("docs/InDeX.mD", "# Docs\n").
			WhenLint().
			Then("nested index.md is rejected in forbid mode").
			ExpectFindings(extensions.ExpectedFinding{
				Path: "docs/InDeX.mD",
				Rule: "nested-guide-file",
			})
	})

	f.RunParallel("nestedGuide off allows README next to AGENTS.md", func() spec.Custom {
		return extensions.NewScenario().
			Covers("PAIR-1.2.2").
			GivenConfig(`{"linter": {"rules": {"nestedGuide": "off"}}}`).
			GivenFile("apps/web/AGENTS.md", "# Web\n").
			GivenFile("apps/web/CLAUDE.md", "@AGENTS.md\n").
			GivenFile("apps/web/README.md", "# Allowed\n").
			WhenLint().
			Then("no finding is produced when nestedGuide is off").
			ExpectFindings()
	})

	f.RunParallel("fix creates missing CLAUDE.md shim with canonical include", func() spec.Custom {
		return extensions.NewScenario().
			Covers("PAIR-2.1.1").
			GivenFile("AGENTS.md", "# Root\n").
			WhenFix().
			Then("CLAUDE.md is created and no issues remain").
			ExpectAppliedRules("agents-missing-claude").
			ExpectWrites(map[string]string{"CLAUDE.md": "@AGENTS.md\n"}).
			ExpectFindings()
	})

	f.RunParallel("fix never overwrites non-canonical CLAUDE.md", func() spec.Custom {
		return extensions.NewScenario().
			Covers("PAIR-2.2.1").
			GivenFile("AGENTS.md", "# Root\n").
			GivenFile("CLAUDE.md", "human authored guidance\n").
			WhenFix().
			Then("nothing is written and invalid content remains").
			ExpectAppliedRules().
			ExpectWrites(nil).
			ExpectFindings(extensions.ExpectedFinding{
				Path: "CLAUDE.md",
				Rule: "claude-invalid-content",
			})
	})

	f.RunParallel("fix refuses to write over directory or broken symlink named CLAUDE.md", func() spec.Custom {
		return extensions.NewScenario().
			Covers("PAIR-2.2.2").
			GivenFile("a/AGENTS.md", "# A\n").
			GivenDir("a/CLAUDE.md").
			GivenFile("b/AGENTS.md", "# B\n").
			GivenBrokenSymlink("b/CLAUDE.md").
			GivenConfig(`{"linter": {"rules": {"repoHygiene": "off"}}}`).
			WhenFix().
			Then("neither unsafe target is written and both remain findings").
			ExpectAppliedRules().
			ExpectWrites(nil).
			ExpectFindings(
				extensions.ExpectedFinding{Path: "a/CLAUDE.md", Rule: "claude-invalid-target"},
				extensions.ExpectedFinding{Path: "b/CLAUDE.md", Rule: "claude-invalid-target"},
			)
	})
}
