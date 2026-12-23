package specs_test

import (
	"encoding/binary"
	"strings"
	"testing"
	"unicode/utf16"

	"github.com/Andrew-Sem/harness-linter/framework/spec"
	"github.com/Andrew-Sem/harness-linter/specs/contract"
	"github.com/Andrew-Sem/harness-linter/specs/extensions"
)

func TestGuards(t *testing.T) {
	f := spec.NewFeature(t, "guards.md")

	f.RunParallel("contextBudget is enabled by default with maxLines 100 and maxChars 8000", func() spec.Custom {
		manyLines := strings.Repeat("a\n", 101)
		manyChars := strings.Repeat("x", 8001) + "\n"
		return extensions.NewScenario().
			Covers("GUARD-1.1.1").
			GivenFile("a/AGENTS.md", manyLines).
			GivenFile("a/CLAUDE.md", "@AGENTS.md\n").
			GivenFile("b/AGENTS.md", manyChars).
			GivenFile("b/CLAUDE.md", "@AGENTS.md\n").
			GivenFile("ok/AGENTS.md", strings.Repeat("short line\n", 40)).
			GivenFile("ok/CLAUDE.md", "@AGENTS.md\n").
			WhenLint().
			Then("files exceeding default 100 lines or 8000 chars fail while concise file passes").
			ExpectFindings(
				extensions.ExpectedFinding{Path: "a/AGENTS.md", Rule: "agents-context-budget", MessageContains: "maxLines"},
				extensions.ExpectedFinding{Path: "b/AGENTS.md", Rule: "agents-context-budget", MessageContains: "maxChars"},
			)
	})

	f.RunParallel("contextBudget limits and severity are configurable", func() spec.Custom {
		return extensions.NewScenario().
			Covers("GUARD-1.1.2").
			GivenConfig(`{"linter":{"rules":{"contextBudget":{"level":"warn","maxLines":3,"maxChars":20}}}}`).
			GivenFile("AGENTS.md", "1\n2\n3\n4\n").
			GivenFile("CLAUDE.md", "@AGENTS.md\n").
			WhenLint().
			Then("configured limit emits warning").
			ExpectFindings(extensions.ExpectedFinding{
				Path:            "AGENTS.md",
				Rule:            "agents-context-budget",
				Severity:        contract.SeverityWarn,
				MessageContains: "maxLines",
			})
	})

	f.RunParallel("machinePaths catches unix, unicode, WSL, Windows forward/escaped, file URI, and worktree paths across docs and agent configs", func() spec.Custom {
		return extensions.NewScenario().
			Covers("GUARD-2.1.1").
			GivenFile("docs/spec.md",
				"Mac /Users/andrew/Projects/app/a.ts\n"+
					"Unicode /home/андрей/repo/a.go\n"+
					"WSL /mnt/c/Users/alice/repo/a.ts\n"+
					"WinBack C:\\Users\\bob\\repo\\file.go\n"+
					"WinFwd C:/Users/bob/.claude/plan.md\n"+
					"URI [x](file:///Users/andrew/repo/a.md)\n"+
					"VSCode vscode://file/Users/andrew/repo/b.md\n"+
					"WT1 ./.worktrees/fix-1/a.ts\n"+
					"WT2 .codex/worktrees/wt-2/a.ts\n"+
					"WT3 .t3/worktrees/wt-3/a.ts\n").
			GivenFile(".mcp.json", `{"cwd":"C:\\Users\\andrew\\repo"}`+"\n").
			GivenFile("apps/web/.claude/settings.json", `{"cwd":"/Users/alice/repo"}`+"\n").
			WhenLint().
			Then("all machine-specific paths across markdown, root .mcp.json, and nested .claude configs are flagged").
			ExpectFindings(
				extensions.ExpectedFinding{Path: "docs/spec.md", Rule: "machine-path", Line: 1},
				extensions.ExpectedFinding{Path: "docs/spec.md", Rule: "machine-path", Line: 2},
				extensions.ExpectedFinding{Path: "docs/spec.md", Rule: "machine-path", Line: 3},
				extensions.ExpectedFinding{Path: "docs/spec.md", Rule: "machine-path", Line: 4},
				extensions.ExpectedFinding{Path: "docs/spec.md", Rule: "machine-path", Line: 5},
				extensions.ExpectedFinding{Path: "docs/spec.md", Rule: "machine-path", Line: 6},
				extensions.ExpectedFinding{Path: "docs/spec.md", Rule: "machine-path", Line: 7},
				extensions.ExpectedFinding{Path: "docs/spec.md", Rule: "machine-path", Line: 8},
				extensions.ExpectedFinding{Path: "docs/spec.md", Rule: "machine-path", Line: 9},
				extensions.ExpectedFinding{Path: "docs/spec.md", Rule: "machine-path", Line: 10},
				extensions.ExpectedFinding{Path: ".mcp.json", Rule: "machine-path", Line: 1},
				extensions.ExpectedFinding{Path: "apps/web/.claude/settings.json", Rule: "machine-path", Line: 1},
			)
	})

	f.RunParallel("machinePaths handles delimiters and multiple hits per line while ignoring routes, Shared, and placeholders", func() spec.Custom {
		return extensions.NewScenario().
			Covers("GUARD-2.1.2").
			GivenFile("docs/spec.md",
				"GET /home/dashboard and POST /Users/login and [Home](/home/overview)\n"+
					"Shared /Users/Shared/company/plugins\n"+
					"Placeholders /Users/<user>/repo /home/{name}/app /Users/dev-<name>/repo /Users/your_name/repo /Users/example/repo.\n"+
					"DIR=/Users/alice/repo and .worktrees/example/src\n"+
					"**/Users/bob/app** and </home/carol/app>\n").
			WhenLint().
			Then("routes, Shared, and placeholders pass while delimiter-bounded leaks and worktrees named example fail").
			ExpectFindings(
				extensions.ExpectedFinding{Path: "docs/spec.md", Rule: "machine-path", Line: 4, MessageContains: "/Users/alice/repo"},
				extensions.ExpectedFinding{Path: "docs/spec.md", Rule: "machine-path", Line: 4, MessageContains: ".worktrees/example/src"},
				extensions.ExpectedFinding{Path: "docs/spec.md", Rule: "machine-path", Line: 5, MessageContains: "/Users/bob/app"},
				extensions.ExpectedFinding{Path: "docs/spec.md", Rule: "machine-path", Line: 5, MessageContains: "/home/carol/app"},
			)
	})

	f.RunParallel("repoHygiene detects wide, bare, diff3, BOM, UTF-16, and >2MiB conflicts while skipping fences, quotes, and binaries", func() spec.Custom {
		large := append([]byte("<<<<<<< HEAD\na\n=======\nb\n>>>>>>> main\n"), []byte(strings.Repeat("x", 2*1024*1024+100))...)
		utf16Data := encodeUTF16LEWithBOM("<<<<<<< HEAD\na\n=======\nb\n>>>>>>> main\n")
		binData := append([]byte{0x89, 'P', 'N', 'G', 0x00, 0x01}, []byte("\n<<<<<<< HEAD\na\n=======\nb\n>>>>>>> main\n")...)

		return extensions.NewScenario().
			Covers("GUARD-3.1.1").
			GivenFile("docs/ok.md",
				"Heading\n=======\n\n"+
					">>>>>>> 7-level blockquote\n\n"+
					"```text\n<<<<<<< HEAD\na\n=======\nb\n>>>>>>> main\n```\n").
			GivenFile("src/multi.ts",
				"\uFEFF<<<<<<< HEAD\na\n||||||| base\nc\n=======\nb\n>>>>>>> main\n"+
					"ok();\n"+
					"<<<<<<<<<< ours\nx\n==========\ny\n>>>>>>>>>> theirs\n"+
					"<<<<<<<\np\n=======\nq\n>>>>>>>\n").
			GivenBytes("data/large.json", large).
			GivenBytes("data/utf16.txt", utf16Data).
			GivenBytes("assets/img.png", binData).
			WhenLint().
			Then("all real conflict blocks are reported across BOM, wide, bare, >2MiB, and UTF-16 while fences, quotes, and binaries pass").
			ExpectFindings(
				extensions.ExpectedFinding{Path: "src/multi.ts", Rule: "merge-conflict-marker", Line: 1},
				extensions.ExpectedFinding{Path: "src/multi.ts", Rule: "merge-conflict-marker", Line: 9},
				extensions.ExpectedFinding{Path: "src/multi.ts", Rule: "merge-conflict-marker", Line: 14},
				extensions.ExpectedFinding{Path: "data/large.json", Rule: "merge-conflict-marker", Line: 1},
				extensions.ExpectedFinding{Path: "data/utf16.txt", Rule: "merge-conflict-marker", Line: 1},
			)
	})

	f.RunParallel("repoHygiene flags broken symlinks and safely skips special, unreadable, and escaping symlink files", func() spec.Custom {
		return extensions.NewScenario().
			Covers("GUARD-3.1.2").
			GivenBrokenSymlink("docs/dangling.md").
			GivenEscapingSymlink("docs/escape.txt", "<<<<<<< HEAD\na\n=======\nb\n>>>>>>> main\n").
			GivenSpecialFile("tmp.fifo").
			GivenUnreadableFile("secret.txt").
			WhenLint().
			Then("only the broken symlink is reported without crashing or reading through symlinks or special files").
			ExpectFindings(
				extensions.ExpectedFinding{Path: "docs/dangling.md", Rule: "broken-symlink"},
			)
	})

	f.RunParallel("contextBudget counts LF and CRLF lines consistently", func() spec.Custom {
		return extensions.NewScenario().
			Covers("GUARD-1.1.3").
			GivenConfig(`{"linter":{"rules":{"contextBudget":{"level":"error","maxLines":1,"maxChars":100}}}}`).
			GivenFile("lf/AGENTS.md", "\n").
			GivenFile("lf/CLAUDE.md", "@AGENTS.md\n").
			GivenFile("crlf/AGENTS.md", "\r\n").
			GivenFile("crlf/CLAUDE.md", "@AGENTS.md\n").
			GivenFile("two-lf/AGENTS.md", "\n\n").
			GivenFile("two-lf/CLAUDE.md", "@AGENTS.md\n").
			GivenFile("two-crlf/AGENTS.md", "\r\n\r\n").
			GivenFile("two-crlf/CLAUDE.md", "@AGENTS.md\n").
			WhenLint().
			Then("single-line LF and CRLF both pass while two-line LF and CRLF both fail").
			ExpectFindings(
				extensions.ExpectedFinding{Path: "two-lf/AGENTS.md", Rule: "agents-context-budget"},
				extensions.ExpectedFinding{Path: "two-crlf/AGENTS.md", Rule: "agents-context-budget"},
			)
	})

	f.RunParallel("machinePaths handles colon prefixes, colon-joined paths, spaced Windows names, backslash worktrees, and ignores HTTP URLs", func() spec.Custom {
		return extensions.NewScenario().
			Covers("GUARD-2.1.3").
			GivenFile("docs/spec.md",
				"cwd:/home/alice/app\n"+
					"PATH=/home/alice/bin:/home/bob/bin\n"+
					`"C:\Users\Alice Smith\repo"`+"\n"+
					`C:\src\.git\worktrees\demo`+"\n"+
					"https://host/.worktrees/demo/app and https://host/mnt/c/Users/alice/app\n").
			WhenLint().
			Then("all five real leaks are reported while HTTP URLs pass").
			ExpectFindings(
				extensions.ExpectedFinding{Path: "docs/spec.md", Rule: "machine-path", Line: 1, MessageContains: "/home/alice/app"},
				extensions.ExpectedFinding{Path: "docs/spec.md", Rule: "machine-path", Line: 2, MessageContains: "/home/alice/bin"},
				extensions.ExpectedFinding{Path: "docs/spec.md", Rule: "machine-path", Line: 2, MessageContains: "/home/bob/bin"},
				extensions.ExpectedFinding{Path: "docs/spec.md", Rule: "machine-path", Line: 3, MessageContains: `C:\Users\Alice Smith\repo`},
				extensions.ExpectedFinding{Path: "docs/spec.md", Rule: "machine-path", Line: 4, MessageContains: `.git\worktrees\demo`},
			)
	})

	f.RunParallel("repoHygiene tracks nested conflicts, fences inside conflicts, and streams huge single-line and UTF-16 files", func() spec.Custom {
		hugeSingleLine := append([]byte(strings.Repeat("x", 3*1024*1024)), []byte("\n<<<<<<< HEAD\na\n=======\nb\n>>>>>>> main\n")...)
		return extensions.NewScenario().
			Covers("GUARD-3.1.3").
			GivenFile("src/nested.txt",
				"<<<<<<< outer\n"+
					"<<<<<<<< inner\n"+
					"========\n"+
					">>>>>>>> inner\n"+
					"=======\n"+
					">>>>>>> outer\n").
			GivenFile("src/unmatched-inner.txt",
				"<<<<<<< HEAD\n"+
					"<<<<<<<< example\n"+
					"=======\n"+
					">>>>>>> main\n").
			GivenFile("README.md",
				"<<<<<<< HEAD\n"+
					"```go\n"+
					"=======\n"+
					"other\n"+
					">>>>>>> main\n").
			GivenBytes("data/huge-line.txt", hugeSingleLine).
			WhenLint().
			Then("nested, unmatched-inner, fence-interrupted, and huge-single-line conflicts are all reported").
			ExpectFindings(
				extensions.ExpectedFinding{Path: "src/nested.txt", Rule: "merge-conflict-marker", Line: 1},
				extensions.ExpectedFinding{Path: "src/nested.txt", Rule: "merge-conflict-marker", Line: 2},
				extensions.ExpectedFinding{Path: "src/unmatched-inner.txt", Rule: "merge-conflict-marker", Line: 1},
				extensions.ExpectedFinding{Path: "README.md", Rule: "merge-conflict-marker", Line: 1},
				extensions.ExpectedFinding{Path: "data/huge-line.txt", Rule: "merge-conflict-marker", Line: 2},
			)
	})
}

func encodeUTF16LEWithBOM(s string) []byte {
	encoded := utf16.Encode([]rune(s))
	out := make([]byte, 2+len(encoded)*2)
	out[0], out[1] = 0xFF, 0xFE
	for i, v := range encoded {
		binary.LittleEndian.PutUint16(out[2+i*2:], v)
	}
	return out
}
