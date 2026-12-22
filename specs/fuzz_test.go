package specs_test

import (
	"reflect"
	"strings"
	"testing"

	"github.com/Andrew-Sem/harness-linter/specs/contract"
	"github.com/Andrew-Sem/harness-linter/specs/extensions"
)

func FuzzLintAndFixInvariants(f *testing.F) {
	f.Add(
		`{"files":{"ignore":["**/node_modules/**","docs/"]},"linter":{"rules":{"operationalDocPaths":"error","contextBudget":{"level":"warn","maxLines":10,"maxChainLines":20}}}}`,
		"# Guide\n- [Doc](docs/a.md#sec)\n- [Route](apps/(dash)/page.tsx)\n@docs/inc.md\n`just verify`\n",
		"@AGENTS.md\n",
		".artifacts/\n!kept/\n",
		"import {\n  x\n} from '../internal/db';\n",
	)
	f.Add(
		`{"files":{"ignore":["apps/[broken"]}}`,
		"```md\n[bad](x)\n```\n[a][r]\n[r]: /docs/x.md?a=1#h\n",
		"custom content\n",
		"*\n!AGENTS.md\n",
		"<<<<<<< HEAD\na\n=======\nb\n>>>>>>> main\n",
	)
	f.Add(
		`{}`,
		"@[](((())))\n/Users/alice/repo\n.claude/worktrees/wt-1/a\n",
		"@AGENTS.md",
		"**/**/**/**\n",
		"---\nname: x\ndescription: >\n  hello\n---\n",
	)

	engine := extensions.NewEngine()

	f.Fuzz(func(t *testing.T, cfgJSON, agentsMD, claudeMD, gitignore, extra string) {
		if len(cfgJSON) > 4096 || len(agentsMD) > 8192 || len(claudeMD) > 4096 || len(gitignore) > 4096 || len(extra) > 4096 {
			return
		}

		buildFS := func() *extensions.MemoryFS {
			mfs := extensions.NewMemoryFS()
			if strings.TrimSpace(cfgJSON) != "" {
				mfs.SetFile("harnesslint.json", cfgJSON)
			}
			mfs.SetFile(".gitignore", gitignore)
			mfs.SetFile("AGENTS.md", agentsMD)
			if claudeMD != "" {
				mfs.SetFile("CLAUDE.md", claudeMD)
			}
			mfs.SetFile("docs/a.md", "# Sec\n"+extra)
			mfs.SetFile("docs/inc.md", agentsMD)
			mfs.SetFile("justfile", "verify:\n\techo ok\n")
			mfs.SetFile("package.json", `{"scripts":{"lint":"echo ok"}}`)
			mfs.SetFile(".agents/skills/demo/SKILL.md", extra)
			mfs.SetFile(".claude/settings.json", extra)
			mfs.SetFile("src/app.ts", extra)
			return mfs
		}

		deps1 := contract.Dependencies{FS: buildFS(), Git: &extensions.FakeGit{}}
		res1, err1 := engine.Lint(deps1, contract.Options{})
		deps2 := contract.Dependencies{FS: buildFS(), Git: &extensions.FakeGit{}}
		res2, err2 := engine.Lint(deps2, contract.Options{})

		if (err1 == nil) != (err2 == nil) {
			t.Fatalf("nondeterministic lint error: %v vs %v", err1, err2)
		}
		if err1 != nil {
			return
		}
		if !reflect.DeepEqual(res1, res2) {
			t.Fatalf("nondeterministic lint result:\n1: %+v\n2: %+v", res1, res2)
		}

		fixFS := buildFS()
		fixDeps := contract.Dependencies{FS: fixFS, Git: &extensions.FakeGit{}}
		fixRes1, fixErr1 := engine.Fix(fixDeps, contract.Options{})
		if fixErr1 != nil {
			t.Fatalf("fix failed after clean lint: %v", fixErr1)
		}

		for path := range fixFS.Writes() {
			if path == "CLAUDE.md" && claudeMD != "" {
				t.Fatalf("safe mechanical repair violated: overwrote existing CLAUDE.md (original %q)", claudeMD)
			}
		}

		fixRes2, fixErr2 := engine.Fix(fixDeps, contract.Options{})
		if fixErr2 != nil {
			t.Fatalf("second fix failed: %v", fixErr2)
		}
		if len(fixRes2.Applied) != 0 {
			t.Fatalf("fix is not idempotent: second run applied %+v", fixRes2.Applied)
		}
		if !reflect.DeepEqual(fixRes1.Remaining, fixRes2.Remaining) {
			t.Fatalf("fix remaining findings changed on second run:\n1: %+v\n2: %+v", fixRes1.Remaining, fixRes2.Remaining)
		}
	})
}

func FuzzDiffGuards(f *testing.F) {
	f.Add("src/app.test.ts", "it.skip('x', () => {})", "// @ts-ignore --", "biome.json")
	f.Add("pkg/a_test.go", "t.Skip()", "// nolint:errcheck", ".github/workflows/ci.yml")
	f.Add("tests/test_a.py", "@pytest.mark.skip", "# noqa: E501 # long URL", "src/ok.py")

	engine := extensions.NewEngine()

	f.Fuzz(func(t *testing.T, path, line1, line2, protected string) {
		if len(path) > 256 || len(line1) > 1024 || len(line2) > 1024 || len(protected) > 128 {
			return
		}
		mfs := extensions.NewMemoryFS()
		mfs.SetFile("AGENTS.md", "# Root\n")
		mfs.SetFile("CLAUDE.md", "@AGENTS.md\n")
		git := &extensions.FakeGit{
			Files: []contract.DiffFile{
				{
					Path:   path,
					Status: "M",
					AddedLines: []contract.DiffLine{
						{Line: 1, Text: line1},
						{Line: 2, Text: line2},
					},
				},
			},
		}
		deps := contract.Dependencies{FS: mfs, Git: git}
		res1, err1 := engine.Lint(deps, contract.Options{Changed: true})
		res2, err2 := engine.Lint(deps, contract.Options{Changed: true})
		if (err1 == nil) != (err2 == nil) || !reflect.DeepEqual(res1, res2) {
			t.Fatalf("nondeterministic diff lint: (%+v, %v) vs (%+v, %v)", res1, err1, res2, err2)
		}
	})
}

func FuzzMarkdownAndLinks(f *testing.F) {
	f.Add("[a](docs/b.md#h)", "# H\n## Sub_Head\n", "@docs/b.md\n")
	f.Add("```sh\n[x](missing)\n```\n`[y](missing)`\n", "## A\n## A\n", "@./docs/b.md\n")
	f.Add("[r][1]\n[1]: /docs/(group)/file%201.md?x=1#a\n", "# A\n", "@../escape.md\n")

	engine := extensions.NewEngine()

	f.Fuzz(func(t *testing.T, agents, targetDoc, includeDoc string) {
		if len(agents) > 4096 || len(targetDoc) > 4096 || len(includeDoc) > 4096 {
			return
		}
		mfs := extensions.NewMemoryFS()
		mfs.SetFile("harnesslint.json", `{"linter":{"rules":{"operationalDocPaths":"error"}}}`)
		mfs.SetFile("AGENTS.md", agents)
		mfs.SetFile("CLAUDE.md", "@AGENTS.md\n")
		mfs.SetFile("docs/b.md", targetDoc+"\n"+includeDoc)
		mfs.SetFile("docs/(group)/file 1.md", targetDoc)
		deps := contract.Dependencies{FS: mfs, Git: &extensions.FakeGit{}}
		res1, err1 := engine.Lint(deps, contract.Options{})
		res2, err2 := engine.Lint(deps, contract.Options{})
		if (err1 == nil) != (err2 == nil) || !reflect.DeepEqual(res1, res2) {
			t.Fatalf("nondeterministic markdown lint: (%+v, %v) vs (%+v, %v)", res1, err1, res2, err2)
		}
	})
}
