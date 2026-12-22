package specs_test

import (
	"testing"

	"github.com/Andrew-Sem/harness-linter/framework/spec"
	"github.com/Andrew-Sem/harness-linter/specs/extensions"
)

func TestLinks(t *testing.T) {
	f := spec.NewFeature(t, "links.md")

	f.RunParallel("relative links to existing files and directories pass while missing fails", func() spec.Custom {
		return extensions.NewScenario().
			Covers("LINK-1.1.1").
			GivenFile("docs/guide.md", "# Guide\n").
			GivenDir("apps/web").
			GivenFile("AGENTS.md", "- [Guide](docs/guide.md)\n- [Web](apps/web/)\n- [Missing](docs/missing.md)\n").
			GivenFile("CLAUDE.md", "@AGENTS.md\n").
			WhenLint().
			Then("only missing target fails with line number").
			ExpectFindings(extensions.ExpectedFinding{
				Path:            "AGENTS.md",
				Rule:            "agents-broken-link",
				Line:            3,
				MessageContains: "docs/missing.md",
			})
	})

	f.RunParallel("root-relative links resolve from repo root inside nested AGENTS.md", func() spec.Custom {
		return extensions.NewScenario().
			Covers("LINK-1.1.2").
			GivenFile("docs/arch.md", "# Arch\n").
			GivenFile("apps/web/AGENTS.md", "- [Arch](/docs/arch.md)\n").
			GivenFile("apps/web/CLAUDE.md", "@AGENTS.md\n").
			WhenLint().
			Then("root-relative link resolves against repo root").
			ExpectFindings()
	})

	f.RunParallel("titles, query strings, URL-encoded spaces, route-group parens, and reference links resolve", func() spec.Custom {
		return extensions.NewScenario().
			Covers("LINK-1.1.3").
			GivenFile("docs/my guide.md", "# Guide\n").
			GivenFile("apps/web/src/app/(dashboard)/page.tsx", "export default function Page() {}\n").
			GivenFile("docs/ref.md", "# Ref\n").
			GivenFile("AGENTS.md",
				"- [Titled](docs/my%20guide.md?raw=true \"Tooltip\")\n"+
					"- [Route](apps/web/src/app/(dashboard)/page.tsx)\n"+
					"- [RefLink][r1]\n"+
					"- [MissingRef][r2]\n\n"+
					"[r1]: docs/ref.md\n"+
					"[r2]: docs/nope.md\n").
			GivenFile("CLAUDE.md", "@AGENTS.md\n").
			WhenLint().
			Then("valid complex targets pass and missing reference link fails").
			ExpectFindings(extensions.ExpectedFinding{
				Path:            "AGENTS.md",
				Rule:            "agents-broken-link",
				MessageContains: "docs/nope.md",
			})
	})

	f.RunParallel("external schemes and same-page anchors are ignored", func() spec.Custom {
		return extensions.NewScenario().
			Covers("LINK-1.1.4").
			GivenFile("AGENTS.md",
				"# Section\n"+
					"- [Web](HTTPS://example.com/a)\n"+
					"- [Mail](mailto:a@b.com)\n"+
					"- [Tel](tel:+12345)\n"+
					"- [Data](data:text/plain;base64,QQ==)\n"+
					"- [File](file:///tmp/x)\n"+
					"- [Same](#section)\n").
			GivenFile("CLAUDE.md", "@AGENTS.md\n").
			WhenLint().
			Then("no external link produces a finding").
			ExpectFindings()
	})

	f.RunParallel("links inside fenced code blocks and inline code are ignored", func() spec.Custom {
		return extensions.NewScenario().
			Covers("LINK-1.2.1").
			GivenFile("AGENTS.md",
				"Use `[label](docs/fake.md)` format.\n\n"+
					"```markdown\n"+
					"- [Example](docs/also-fake.md)\n"+
					"```\n").
			GivenFile("CLAUDE.md", "@AGENTS.md\n").
			WhenLint().
			Then("links in code contexts are skipped").
			ExpectFindings()
	})

	f.RunParallel("local markdown anchor links validate target headings", func() spec.Custom {
		return extensions.NewScenario().
			Covers("LINK-1.3.1").
			GivenFile("docs/guide.md", "# Overview\n\n## API Setup & Keys\n").
			GivenFile("AGENTS.md",
				"- [Valid](docs/guide.md#api-setup--keys)\n"+
					"- [Broken](docs/guide.md#non-existent)\n").
			GivenFile("CLAUDE.md", "@AGENTS.md\n").
			WhenLint().
			Then("missing heading anchor is reported").
			ExpectFindings(extensions.ExpectedFinding{
				Path:            "AGENTS.md",
				Rule:            "agents-broken-anchor",
				MessageContains: "#non-existent",
			})
	})

	f.RunParallel("include directives must exist and stay within repo root", func() spec.Custom {
		return extensions.NewScenario().
			Covers("LINK-2.1.1").
			GivenConfig(`{"linter": {"rules": {"claudeInclude": "off"}}}`).
			GivenFile("docs/shared.md", "# Shared\n").
			GivenFile("AGENTS.md", "@docs/shared.md\n@docs/missing.md\n@../../etc/passwd\n@handle\n").
			GivenFile("CLAUDE.md", "@docs/missing-in-claude.md\n").
			WhenLint().
			Then("missing and escaping includes in AGENTS.md and CLAUDE.md are reported while @handle is ignored").
			ExpectFindings(
				extensions.ExpectedFinding{Path: "AGENTS.md", Rule: "broken-include", MessageContains: "docs/missing.md"},
				extensions.ExpectedFinding{Path: "AGENTS.md", Rule: "broken-include", MessageContains: "../../etc/passwd"},
				extensions.ExpectedFinding{Path: "CLAUDE.md", Rule: "broken-include", MessageContains: "docs/missing-in-claude.md"},
			)
	})

	f.RunParallel("cyclic include directives are detected cleanly", func() spec.Custom {
		return extensions.NewScenario().
			Covers("LINK-2.1.2").
			GivenFile("AGENTS.md", "@docs/a.md\n").
			GivenFile("CLAUDE.md", "@AGENTS.md\n").
			GivenFile("docs/a.md", "@docs/b.md\n").
			GivenFile("docs/b.md", "@docs/a.md\n").
			WhenLint().
			Then("include cycle is reported without hanging").
			ExpectFindings(extensions.ExpectedFinding{
				Path: "AGENTS.md",
				Rule: "include-cycle",
				Line: 1,
			})
	})

	f.RunParallel("operationalDocPaths verifies real paths including justfile while ignoring placeholders and fences", func() spec.Custom {
		return extensions.NewScenario().
			Covers("LINK-2.2.1").
			GivenConfig(`{"linter": {"rules": {"operationalDocPaths": "error"}}}`).
			GivenFile("docs/present.md", "# Present\n").
			GivenFile("README.md",
				"Check `docs/present.md`, `justfile`, `docs/missing.md`, `index.md`, `docs/<topic>.md`, `apps/*/src`, `docs/present.md:10`, `http://localhost/a.json`, `/etc/hosts.yml`.\n\n"+
					"```ts\nconst x = `docs/in-fence.md`;\n```\n").
			WhenLint().
			Then("only missing justfile and docs/missing.md are reported").
			ExpectFindings(
				extensions.ExpectedFinding{Path: "README.md", Rule: "operational-doc-broken-path", MessageContains: "justfile"},
				extensions.ExpectedFinding{Path: "README.md", Rule: "operational-doc-broken-path", MessageContains: "docs/missing.md"},
			)
	})
}
