package specs_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/Andrew-Sem/harness-linter/framework/spec"
	"github.com/Andrew-Sem/harness-linter/specs/extensions"
)

func TestLinks(t *testing.T) {
	f := spec.NewFeature(t, "links.md")

	f.RunParallel("relative links to files and dirs pass while missing, escaping symlinks, and backslash traversal fail cleanly", func() spec.Custom {
		return extensions.NewScenario().
			Covers("LINK-1.1.1").
			GivenFile("docs/guide.md", "# Guide\n").
			GivenDir("apps/web").
			GivenEscapingSymlink("docs/escape.md", "outside\n").
			GivenFile("AGENTS.md",
				"- [Guide](docs/guide.md)\n"+
					"- [Web](apps/web/)\n"+
					"- [Missing](docs/missing.md)\n"+
					"- [Escape](docs/escape.md)\n"+
					"- [Win](..\\..\\etc\\passwd)\n").
			GivenFile("CLAUDE.md", "@AGENTS.md\n").
			WhenLint().
			Then("missing, symlink escape, and backslash escape all report agents-broken-link without crashing").
			ExpectFindings(
				extensions.ExpectedFinding{Path: "AGENTS.md", Rule: "agents-broken-link", Line: 3, MessageContains: "docs/missing.md"},
				extensions.ExpectedFinding{Path: "AGENTS.md", Rule: "agents-broken-link", Line: 4, MessageContains: "symlink"},
				extensions.ExpectedFinding{Path: "AGENTS.md", Rule: "agents-broken-link", Line: 5, MessageContains: "escapes"},
			)
	})

	f.RunParallel("root-relative links including / resolve from repo root while RFC 3986 schemes and // URLs are ignored", func() spec.Custom {
		return extensions.NewScenario().
			Covers("LINK-1.1.2").
			GivenFile("docs/arch.md", "# Arch\n").
			GivenFile("apps/web/AGENTS.md",
				"- [Arch](/docs/arch.md)\n"+
					"- [Root](/)\n"+
					"- [CDN](//cdn.example.com/a.js)\n"+
					"- [Web](HTTPS://example.com/a)\n"+
					"- [SSH](ssh://git@github.com/org/repo)\n"+
					"- [S3](s3://bucket/key)\n"+
					"- [Mail](mailto:a@b.com)\n").
			GivenFile("apps/web/CLAUDE.md", "@AGENTS.md\n").
			WhenLint().
			Then("root-relative links and external schemes pass").
			ExpectFindings()
	})

	f.RunParallel("complex targets, quoted titles with parens/angle, escaped chars, nested images, wrapped links, and ref defs work", func() spec.Custom {
		return extensions.NewScenario().
			Covers("LINK-1.1.3").
			GivenFile("docs/my guide.md", "# Guide\n").
			GivenFile("docs/a(b)_c.md", "# Esc\n").
			GivenFile("apps/web/src/app/(dashboard)/page.tsx", "export default function Page() {}\n").
			GivenFile("docs/ref.md", "# Ref\n").
			GivenFile("AGENTS.md",
				"- [Titled](docs/my%20guide.md?raw=true \"Tooltip\")\n"+
					"- [Escaped](docs/a\\(b\\)\\_c.md)\n"+
					"- [Route](apps/web/src/app/(dashboard)/page.tsx)\n"+
					"- [BadTitleParen](docs/missing-paren.md \"Use ( here\")\n"+
					"- [BadTitleAngle](docs/missing-angle.md \"a < b\")\n"+
					"- [![CI](docs/missing-badge.svg)](https://example.com)\n"+
					"- See [wrapped\n  broken](docs/missing-wrapped.md)\n"+
					"- [SpacedRef][rs]\n"+
					"- [FirstWins][dup]\n"+
					"- [MultiRef][mr]\n\n"+
					"[rs]: <docs/my guide.md> \"Guide\"\n"+
					"[dup]: docs/ref.md\n"+
					"[dup]: docs/unused-duplicate.md\n"+
					"[mr]:\n  docs/missing-multi.md\n").
			GivenFile("CLAUDE.md", "@AGENTS.md\n").
			WhenLint().
			Then("valid complex links pass and all four hidden broken links are caught while duplicate second ref is ignored").
			ExpectFindings(
				extensions.ExpectedFinding{Path: "AGENTS.md", Rule: "agents-broken-link", MessageContains: "docs/missing-paren.md"},
				extensions.ExpectedFinding{Path: "AGENTS.md", Rule: "agents-broken-link", MessageContains: "docs/missing-angle.md"},
				extensions.ExpectedFinding{Path: "AGENTS.md", Rule: "agents-broken-link", MessageContains: "docs/missing-badge.svg"},
				extensions.ExpectedFinding{Path: "AGENTS.md", Rule: "agents-broken-link", MessageContains: "docs/missing-wrapped.md"},
				extensions.ExpectedFinding{Path: "AGENTS.md", Rule: "agents-broken-link", MessageContains: "docs/missing-multi.md"},
			)
	})

	f.RunParallel("GFM footnotes and prose labels are not misparsed as ref defs while inline links on them are checked", func() spec.Custom {
		return extensions.NewScenario().
			Covers("LINK-1.1.4").
			GivenFile("AGENTS.md",
				"[^1]: See [broken](docs/missing-in-footnote.md) for details.\n"+
					"[NOTE]: Run tests before pushing.\n").
			GivenFile("CLAUDE.md", "@AGENTS.md\n").
			WhenLint().
			Then("only the real broken inline link inside the footnote is flagged").
			ExpectFindings(extensions.ExpectedFinding{
				Path:            "AGENTS.md",
				Rule:            "agents-broken-link",
				Line:            1,
				MessageContains: "docs/missing-in-footnote.md",
			})
	})

	f.RunParallel("fences, 4-space indented code, blockquoted fences, multiline inline code, escaped brackets, and HTML comments are skipped", func() spec.Custom {
		return extensions.NewScenario().
			Covers("LINK-1.2.1").
			GivenFile("AGENTS.md",
				"Use `[label](docs/fake.md)` and \\[escaped](docs/escaped.md).\n"+
					"Multi `line\n@AGENTS.md\n[code](docs/in-multiline-code.md)` span.\n"+
					"<!-- [commented](docs/in-comment.md) -->\n\n"+
					"    ```bash\n"+
					"    echo unclosed indented fence\n\n"+
					"> ```md\n"+
					"> [bq](docs/in-bq.md)\n"+
					"> ```\n\n"+
					"- [RealBroken](docs/real-broken.md)\n").
			GivenFile("CLAUDE.md", "@AGENTS.md\n").
			WhenLint().
			Then("only the real link after the 4-space indented fence is flagged").
			ExpectFindings(extensions.ExpectedFinding{
				Path:            "AGENTS.md",
				Rule:            "agents-broken-link",
				MessageContains: "docs/real-broken.md",
			})
	})

	f.RunParallel("cross-file and same-page anchors match GitHub slugs including UTF-8, Setext, links in headings, and collision-free duplicates", func() spec.Custom {
		return extensions.NewScenario().
			Covers("LINK-1.3.1").
			GivenFile("docs/guide.md",
				"Setext Title\n============\n\n"+
					"## [Setup](https://example.com) &amp; `Keys`\n\n"+
					"## __Bold__ <code>foo</code>\n\n"+
					"## Настройка среды\n\n"+
					"# API\n# API-1\n# API\n").
			GivenFile("AGENTS.md",
				"# Local Heading\n"+
					"- [Setext](docs/guide.md#setext-title)\n"+
					"- [LinkHead](docs/guide.md#setup--keys)\n"+
					"- [BoldHtml](docs/guide.md#bold-foo)\n"+
					"- [Cyrillic](docs/guide.md#%D0%BD%D0%B0%D1%81%D1%82%D1%80%D0%BE%D0%B9%D0%BA%D0%B0-%D1%81%D1%80%D0%B5%D0%B4%D1%8B)\n"+
					"- [Dup2](docs/guide.md#api-2)\n"+
					"- [PlainLines](docs/guide.md?plain=1#L1-L3)\n"+
					"- [SameOK](#local-heading)\n"+
					"- [SameBad](#missing-local)\n"+
					"- [CrossBad](docs/guide.md#non-existent)\n").
			GivenFile("CLAUDE.md", "@AGENTS.md\n").
			WhenLint().
			Then("valid GitHub anchors pass while broken same-page and cross-file anchors fail").
			ExpectFindings(
				extensions.ExpectedFinding{Path: "AGENTS.md", Rule: "agents-broken-anchor", MessageContains: "#missing-local"},
				extensions.ExpectedFinding{Path: "AGENTS.md", Rule: "agents-broken-anchor", MessageContains: "#non-existent"},
			)
	})

	f.RunParallel("brokenAnchors works even when brokenLinks is off", func() spec.Custom {
		return extensions.NewScenario().
			Covers("LINK-1.3.2").
			GivenConfig(`{"linter":{"rules":{"brokenLinks":"off","brokenAnchors":"error"}}}`).
			GivenFile("docs/guide.md", "# Present\n").
			GivenFile("AGENTS.md", "- [MissingFile](docs/nope.md)\n- [BadAnchor](docs/guide.md#nope)\n").
			GivenFile("CLAUDE.md", "@AGENTS.md\n").
			WhenLint().
			Then("only broken anchor is reported while broken link is suppressed").
			ExpectFindings(extensions.ExpectedFinding{
				Path:            "AGENTS.md",
				Rule:            "agents-broken-anchor",
				MessageContains: "#nope",
			})
	})

	f.RunParallel("include directives check direct, transitive, extensionless, and symlink-escaping includes without flagging handles", func() spec.Custom {
		return extensions.NewScenario().
			Covers("LINK-2.1.1").
			GivenConfig(`{"linter": {"rules": {"claudeInclude": "off"}}}`).
			GivenFile("docs/shared.md", "@docs/transitive-missing.md\n").
			GivenEscapingSymlink("docs/outside.md", "# secret\n").
			GivenFile("AGENTS.md",
				"@docs/shared.md\n"+
					"@docs/missing-no-ext\n"+
					"@docs/_private_/missing.md\n"+
					"@docs/outside.md\n"+
					"@../../etc/passwd\n"+
					"@john.doe\n"+
					"@pytest.mark.slow\n"+
					"@scope/pkg@1.2.3\n").
			GivenFile("CLAUDE.md", "@docs/missing-in-claude.md\n").
			WhenLint().
			Then("direct, transitive, extensionless, underscore-flanked, and escaping includes fail while handles and decorators pass").
			ExpectFindings(
				extensions.ExpectedFinding{Path: "docs/shared.md", Rule: "broken-include", MessageContains: "docs/transitive-missing.md"},
				extensions.ExpectedFinding{Path: "AGENTS.md", Rule: "broken-include", MessageContains: "docs/missing-no-ext"},
				extensions.ExpectedFinding{Path: "AGENTS.md", Rule: "broken-include", MessageContains: "docs/_private_/missing.md"},
				extensions.ExpectedFinding{Path: "AGENTS.md", Rule: "broken-include", MessageContains: "symlink"},
				extensions.ExpectedFinding{Path: "AGENTS.md", Rule: "broken-include", MessageContains: "../../etc/passwd"},
				extensions.ExpectedFinding{Path: "CLAUDE.md", Rule: "broken-include", MessageContains: "docs/missing-in-claude.md"},
			)
	})

	f.RunParallel("cyclic includes report exact line and deep diamond include DAG finishes instantaneously", func() spec.Custom {
		s := extensions.NewScenario().
			Covers("LINK-2.1.2").
			GivenConfig(`{"linter":{"rules":{"contextBudget":"off"}}}`).
			GivenFile("AGENTS.md", "@docs/a.md\n@dag/d0.md\n").
			GivenFile("CLAUDE.md", "@AGENTS.md\n").
			GivenFile("docs/a.md", "@docs/b.md\n").
			GivenFile("docs/b.md", "@docs/a.md\n")
		for i := 0; i < 30; i++ {
			next := fmt.Sprintf("@dag/d%d.md\n@dag/d%d.md\n", i+1, i+1)
			s.GivenFile(fmt.Sprintf("dag/d%d.md", i), next)
		}
		s.GivenFile("dag/d30.md", "# Leaf\n"+strings.Repeat("[", 5000)+"\n")
		return s.
			WhenLint().
			Then("cycle is reported at line 1 and 30-level diamond DAG finishes in linear time").
			ExpectFindings(extensions.ExpectedFinding{
				Path: "AGENTS.md",
				Rule: "include-cycle",
				Line: 1,
			})
	})

	f.RunParallel("percent-encoded NUL reports broken link and pathological inline link input parses linearly", func() spec.Custom {
		return extensions.NewScenario().
			Covers("LINK-1.1.5").
			GivenConfig(`{"linter":{"rules":{"contextBudget":"off"}}}`).
			GivenFile("AGENTS.md",
				"[nul](bad%00path)\n"+
					strings.Repeat("[x](", 50000)+"[trailing](docs/trailing-missing.md)\n"+
					strings.Repeat("[ok](https://example.org)\n", 5000)).
			GivenFile("CLAUDE.md", "@AGENTS.md\n").
			WhenLint().
			Then("NUL link and trailing link after pathological prefix both report agents-broken-link linearly").
			ExpectFindings(
				extensions.ExpectedFinding{Path: "AGENTS.md", Rule: "agents-broken-link", Line: 1, MessageContains: "bad"},
				extensions.ExpectedFinding{Path: "AGENTS.md", Rule: "agents-broken-link", Line: 2, MessageContains: "docs/trailing-missing.md"},
			)
	})

	f.RunParallel("reference labels collapse internal whitespace and non-canonical CLAUDE.md links are checked", func() spec.Custom {
		return extensions.NewScenario().
			Covers("LINK-1.1.6").
			GivenConfig(`{"linter":{"rules":{"claudeInclude":"off"}}}`).
			GivenFile("docs/ok.md", "# OK\n").
			GivenFile("AGENTS.md", "[a b]\n\n[a b]: docs/ok.md\n[a  b]: docs/unused.md\n").
			GivenFile("CLAUDE.md", "- [Missing](docs/claude-missing.md)\n").
			WhenLint().
			Then("duplicate whitespace-equivalent ref is ignored and non-canonical CLAUDE.md broken link is caught").
			ExpectFindings(extensions.ExpectedFinding{
				Path:            "CLAUDE.md",
				Rule:            "agents-broken-link",
				MessageContains: "docs/claude-missing.md",
			})
	})

	f.RunParallel("unmatched backtick and HTML comment marker inside inline code do not suppress subsequent links", func() spec.Custom {
		return extensions.NewScenario().
			Covers("LINK-1.2.2").
			GivenFile("AGENTS.md",
				"A literal ` character [bad1](docs/missing1.md)\n"+
					"@docs/missing-inc.md\n\n"+
					"Use `<!--` to start a comment.\n\n"+
					"[bad2](docs/missing2.md)\n").
			GivenFile("CLAUDE.md", "@AGENTS.md\n").
			WhenLint().
			Then("all three findings are reported despite unmatched backtick and backticked HTML comment").
			ExpectFindings(
				extensions.ExpectedFinding{Path: "AGENTS.md", Rule: "agents-broken-link", Line: 1, MessageContains: "docs/missing1.md"},
				extensions.ExpectedFinding{Path: "AGENTS.md", Rule: "broken-include", Line: 2, MessageContains: "docs/missing-inc.md"},
				extensions.ExpectedFinding{Path: "AGENTS.md", Rule: "agents-broken-link", Line: 6, MessageContains: "docs/missing2.md"},
			)
	})

	f.RunParallel("heading slugs handle parenthesized link URLs, code underscores, and thousands of duplicates linearly", func() spec.Custom {
		dups := strings.Repeat("# Dup\n", 3000)
		return extensions.NewScenario().
			Covers("LINK-1.3.3").
			GivenFile("docs/heads.md",
				"# [Guide](https://example.org/(dashboard)/setup)\n\n"+
					"# `__init__`\n\n"+
					dups).
			GivenFile("AGENTS.md",
				"- [Guide](docs/heads.md#guide)\n"+
					"- [Init](docs/heads.md#__init__)\n"+
					"- [Dup2999](docs/heads.md#dup-2999)\n").
			GivenFile("CLAUDE.md", "@AGENTS.md\n").
			WhenLint().
			Then("all three valid anchors resolve quickly with zero findings").
			ExpectFindings()
	})

	f.RunParallel("distinct cycles in one file and cycles shared across two AGENTS.md files are all reported", func() spec.Custom {
		return extensions.NewScenario().
			Covers("LINK-2.1.3").
			GivenFile("AGENTS.md", "@a.md\n@b.md\n@shared.md\n").
			GivenFile("CLAUDE.md", "@AGENTS.md\n").
			GivenFile("a.md", "@AGENTS.md\n").
			GivenFile("b.md", "@AGENTS.md\n").
			GivenFile("shared.md", "@shared.md\n").
			GivenFile("sub/AGENTS.md", "@../shared.md\n").
			GivenFile("sub/CLAUDE.md", "@AGENTS.md\n").
			WhenLint().
			Then("all three cyclic directives in root AGENTS.md plus sub/AGENTS.md cycle are reported").
			ExpectFindings(
				extensions.ExpectedFinding{Path: "AGENTS.md", Rule: "include-cycle", Line: 1},
				extensions.ExpectedFinding{Path: "AGENTS.md", Rule: "include-cycle", Line: 2},
				extensions.ExpectedFinding{Path: "AGENTS.md", Rule: "include-cycle", Line: 3},
				extensions.ExpectedFinding{Path: "sub/AGENTS.md", Rule: "include-cycle", Line: 1},
			)
	})
}
