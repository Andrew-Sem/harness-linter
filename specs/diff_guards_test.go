package specs_test

import (
	"errors"
	"testing"

	"github.com/Andrew-Sem/harness-linter/framework/spec"
	"github.com/Andrew-Sem/harness-linter/specs/contract"
	"github.com/Andrew-Sem/harness-linter/specs/extensions"
)

func TestDiffGuards(t *testing.T) {
	f := spec.NewFeature(t, "diff-guards.md")

	f.RunParallel("changed mode scopes repo findings to files in diff", func() spec.Custom {
		return extensions.NewScenario().
			Covers("DIFF-1.1.1").
			GivenFile("a/AGENTS.md", "# A\n").
			GivenFile("b/AGENTS.md", "# B\n").
			GivenDiff(contract.DiffFile{Path: "a/AGENTS.md", Status: "M"}).
			WithOptions(contract.Options{Changed: true}).
			WhenLint().
			Then("only finding in changed file is returned").
			ExpectFindings(extensions.ExpectedFinding{
				Path: "a/AGENTS.md",
				Rule: "agents-missing-claude",
			})
	})

	f.RunParallel("diff mode surfaces git errors instead of passing silently", func() spec.Custom {
		return extensions.NewScenario().
			Covers("DIFF-1.1.2").
			GivenGitError(errors.New("not a git repository")).
			WithOptions(contract.Options{Staged: true}).
			WhenLint().
			Then("git error aborts lint").
			ExpectError("not a git repository")
	})

	f.RunParallel("noWeakenedGuards flags newly added test skips", func() spec.Custom {
		return extensions.NewScenario().
			Covers("DIFF-2.1.1").
			GivenFile("src/app.test.ts", "it.skip('works', () => {});\n").
			GivenFile("pkg/app_test.go", "func TestX(t *testing.T) { t.Skip() }\n").
			GivenFile("tests/test_app.py", "@pytest.mark.skip\ndef test_x(): pass\n").
			GivenDiff(
				contract.DiffFile{
					Path:   "src/app.test.ts",
					Status: "M",
					AddedLines: []contract.DiffLine{
						{Line: 1, Text: "it.skip('works', () => {});"},
					},
				},
				contract.DiffFile{
					Path:   "pkg/app_test.go",
					Status: "M",
					AddedLines: []contract.DiffLine{
						{Line: 1, Text: "func TestX(t *testing.T) { t.Skip() }"},
					},
				},
				contract.DiffFile{
					Path:   "tests/test_app.py",
					Status: "M",
					AddedLines: []contract.DiffLine{
						{Line: 1, Text: "@pytest.mark.skip"},
					},
				},
			).
			WithOptions(contract.Options{Changed: true}).
			WhenLint().
			Then("all newly added test skips are flagged").
			ExpectFindings(
				extensions.ExpectedFinding{Path: "src/app.test.ts", Rule: "weakened-guard-skip", Line: 1},
				extensions.ExpectedFinding{Path: "pkg/app_test.go", Rule: "weakened-guard-skip", Line: 1},
				extensions.ExpectedFinding{Path: "tests/test_app.py", Rule: "weakened-guard-skip", Line: 1},
			)
	})

	f.RunParallel("noWeakenedGuards flags bare lint suppressions across TS, Go, and Python while allowing explained ones", func() spec.Custom {
		return extensions.NewScenario().
			Covers("DIFF-2.1.2").
			GivenFile("src/a.ts", "// @ts-ignore --\n// eslint-disable --\n// eslint-disable -- legacy SDK\n// biome-ignore:\n// biome-ignore: legacy\n").
			GivenFile("pkg/a.go", "func f() {\n  _ = x() //nolint\n  _ = y() //nolint:errcheck // best effort\n}\n").
			GivenFile("app/a.py", "x = 1  # noqa\ny = 2  # noqa: E501 # long url\n").
			GivenDiff(
				contract.DiffFile{
					Path:   "src/a.ts",
					Status: "M",
					AddedLines: []contract.DiffLine{
						{Line: 1, Text: "// @ts-ignore --"},
						{Line: 2, Text: "// eslint-disable --"},
						{Line: 3, Text: "// eslint-disable -- legacy SDK"},
						{Line: 4, Text: "// biome-ignore:"},
						{Line: 5, Text: "// biome-ignore: legacy"},
					},
				},
				contract.DiffFile{
					Path:   "pkg/a.go",
					Status: "M",
					AddedLines: []contract.DiffLine{
						{Line: 2, Text: "  _ = x() //nolint"},
						{Line: 3, Text: "  _ = y() //nolint:errcheck // best effort"},
					},
				},
				contract.DiffFile{
					Path:   "app/a.py",
					Status: "M",
					AddedLines: []contract.DiffLine{
						{Line: 1, Text: "x = 1  # noqa"},
						{Line: 2, Text: "y = 2  # noqa: E501 # long url"},
					},
				},
			).
			WithOptions(contract.Options{Base: "origin/main"}).
			WhenLint().
			Then("only suppressions without reason are flagged across TS, Go, and Python").
			ExpectFindings(
				extensions.ExpectedFinding{Path: "src/a.ts", Rule: "weakened-guard-suppression", Line: 1},
				extensions.ExpectedFinding{Path: "src/a.ts", Rule: "weakened-guard-suppression", Line: 2},
				extensions.ExpectedFinding{Path: "src/a.ts", Rule: "weakened-guard-suppression", Line: 4},
				extensions.ExpectedFinding{Path: "pkg/a.go", Rule: "weakened-guard-suppression", Line: 2},
				extensions.ExpectedFinding{Path: "app/a.py", Rule: "weakened-guard-suppression", Line: 1},
			)
	})

	f.RunParallel("noWeakenedGuards respects off severity and ignored files", func() spec.Custom {
		return extensions.NewScenario().
			Covers("DIFF-2.1.1").
			GivenConfig(`{"files":{"ignore":["fixtures/**"]},"linter":{"rules":{"protectedPaths":{"level":"off","paths":["biome.json"]}}}}`).
			GivenFile("fixtures/a.test.ts", "it.skip('fixture', () => {});\n").
			GivenFile("biome.json", "{}\n").
			GivenDiff(
				contract.DiffFile{
					Path:       "fixtures/a.test.ts",
					Status:     "M",
					AddedLines: []contract.DiffLine{{Line: 1, Text: "it.skip('fixture', () => {});"}},
				},
				contract.DiffFile{Path: "biome.json", Status: "M"},
			).
			WithOptions(contract.Options{Changed: true}).
			WhenLint().
			Then("ignored fixtures and disabled protectedPaths produce no findings").
			ExpectFindings()
	})

	f.RunParallel("protectedPaths flags edits to protected configuration files", func() spec.Custom {
		return extensions.NewScenario().
			Covers("DIFF-2.2.1").
			GivenConfig(`{"linter": {"rules": {"protectedPaths": {"level": "error", "paths": ["biome.json", ".github/workflows/**"]}}}}`).
			GivenFile("biome.json", "{}\n").
			GivenDiff(contract.DiffFile{Path: "biome.json", Status: "M"}).
			WithOptions(contract.Options{Changed: true}).
			WhenLint().
			Then("modification of protected path is flagged").
			ExpectFindings(extensions.ExpectedFinding{
				Path: "biome.json",
				Rule: "protected-path-modified",
			})
	})
}
