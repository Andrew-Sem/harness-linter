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
		`{"files":{"ignore":["**/node_modules/**","docs/"]},"linter":{"rules":{"contextBudget":{"level":"warn","maxLines":10,"maxChars":200}}}}`,
		"# Guide\n- [Doc](docs/a.md#sec)\n- [Route](apps/(dash)/page.tsx)\n@docs/inc.md\n",
		"@AGENTS.md\n",
		".artifacts/\n!kept/\n",
		"<<<<<<< HEAD\na\n=======\nb\n>>>>>>> main\n",
	)
	f.Add(
		`{"files":{"ignore":["apps/[broken"]}}`,
		"```md\n[bad](x)\n```\n[a][r]\n[r]: /docs/x.md?a=1#h\n",
		"custom content\n",
		"*\n!AGENTS.md\n",
		"C:/Users/alice/repo\n",
	)
	f.Add(
		`{}`,
		"@[](((())))\n/Users/alice/repo\n.claude/worktrees/wt-1/a\n",
		"@AGENTS.md",
		"**/**/**/**\n",
		"[^1]: footnote\n",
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
			mfs.SetFile(".mcp.json", extra)
			mfs.SetFile("src/app.txt", extra)
			return mfs
		}

		deps1 := contract.Dependencies{FS: buildFS()}
		res1, err1 := engine.Lint(deps1, contract.Options{})
		deps2 := contract.Dependencies{FS: buildFS()}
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
		fixDeps := contract.Dependencies{FS: fixFS}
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

func FuzzMarkdownAndLinks(f *testing.F) {
	f.Add("[a](docs/b.md#h)", "# H\n## Sub_Head\n", "@docs/b.md\n")
	f.Add("```sh\n[x](missing)\n```\n`[y](missing)`\n", "## A\n## A\n", "@./docs/b.md\n")
	f.Add("[r][1]\n[1]: <docs/(group)/file 1.md>\n", "Title\n=====\n", "@../escape.md\n")

	engine := extensions.NewEngine()

	f.Fuzz(func(t *testing.T, agents, targetDoc, includeDoc string) {
		if len(agents) > 4096 || len(targetDoc) > 4096 || len(includeDoc) > 4096 {
			return
		}
		mfs := extensions.NewMemoryFS()
		mfs.SetFile("AGENTS.md", agents)
		mfs.SetFile("CLAUDE.md", "@AGENTS.md\n")
		mfs.SetFile("docs/b.md", targetDoc+"\n"+includeDoc)
		mfs.SetFile("docs/(group)/file 1.md", targetDoc)
		deps := contract.Dependencies{FS: mfs}
		res1, err1 := engine.Lint(deps, contract.Options{})
		res2, err2 := engine.Lint(deps, contract.Options{})
		if (err1 == nil) != (err2 == nil) || !reflect.DeepEqual(res1, res2) {
			t.Fatalf("nondeterministic markdown lint: (%+v, %v) vs (%+v, %v)", res1, err1, res2, err2)
		}
	})
}

func FuzzRepoHygieneAndMachinePaths(f *testing.F) {
	f.Add("<<<<<<< HEAD\na\n=======\nb\n>>>>>>> main\n", "/Users/andrew/repo/a.ts")
	f.Add("```md\n<<<<<<< HEAD\na\n=======\nb\n>>>>>>> main\n```\n", "C:\\\\Users\\\\alice\\\\repo")
	f.Add("GET /home/dashboard", "file:///Users/bob/app")

	engine := extensions.NewEngine()

	f.Fuzz(func(t *testing.T, doc, txt string) {
		if len(doc) > 4096 || len(txt) > 4096 {
			return
		}
		mfs := extensions.NewMemoryFS()
		mfs.SetFile("docs/doc.md", doc+"\n"+txt)
		mfs.SetFile("src/file.txt", doc+"\n"+txt)
		deps := contract.Dependencies{FS: mfs}
		res1, err1 := engine.Lint(deps, contract.Options{})
		res2, err2 := engine.Lint(deps, contract.Options{})
		if (err1 == nil) != (err2 == nil) || !reflect.DeepEqual(res1, res2) {
			t.Fatalf("nondeterministic guards lint: (%+v, %v) vs (%+v, %v)", res1, err1, res2, err2)
		}
	})
}
