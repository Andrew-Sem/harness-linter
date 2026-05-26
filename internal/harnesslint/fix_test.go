package harnesslint

import (
	"os"
	"path/filepath"
	"testing"
)

func TestFixCreatesMissingClaude(t *testing.T) {
	root := t.TempDir()
	writeFile(t, filepath.Join(root, "AGENTS.md"), "# Root\n")

	result := runFix(t, root)
	requireAppliedRule(t, result.Applied, "agents-missing-claude")
	requireFileContent(t, filepath.Join(root, "CLAUDE.md"), claudeInclude+"\n")
	if len(result.Remaining) != 0 {
		t.Fatalf("expected no remaining issues, got %+v", result.Remaining)
	}
}

func TestFixLeavesInvalidClaudeContentAsRemainingIssue(t *testing.T) {
	root := t.TempDir()
	writeFile(t, filepath.Join(root, "AGENTS.md"), "# Root\n")
	writeFile(t, filepath.Join(root, "CLAUDE.md"), "wrong\n")

	result := runFix(t, root)
	if len(result.Applied) != 0 {
		t.Fatalf("expected no applied fixes, got %+v", result.Applied)
	}
	requireRemainingRule(t, result.Remaining, "claude-invalid-content")
}

func TestFixLeavesMissingAgentsAsRemainingIssue(t *testing.T) {
	root := t.TempDir()
	writeFile(t, filepath.Join(root, "CLAUDE.md"), claudeInclude+"\n")

	result := runFix(t, root)
	if len(result.Applied) != 0 {
		t.Fatalf("expected no applied fixes, got %+v", result.Applied)
	}
	requireRemainingRule(t, result.Remaining, "claude-missing-agents")
}

func TestFixLeavesBrokenLinksAsRemainingIssue(t *testing.T) {
	root := t.TempDir()
	writeFile(t, filepath.Join(root, "AGENTS.md"), "- [Missing](docs/missing.md)\n")
	writeFile(t, filepath.Join(root, "CLAUDE.md"), claudeInclude+"\n")

	result := runFix(t, root)
	if len(result.Applied) != 0 {
		t.Fatalf("expected no applied fixes, got %+v", result.Applied)
	}
	requireRemainingRule(t, result.Remaining, "agents-broken-link")
}

func TestFixRespectsIgnoredClaudePath(t *testing.T) {
	root := t.TempDir()
	writeFile(t, filepath.Join(root, configFileName), "{\n  \"files\": {\n    \"ignore\": [\"CLAUDE.md\"]\n  }\n}\n")
	writeFile(t, filepath.Join(root, "AGENTS.md"), "# Root\n")

	result := runFix(t, root)
	if len(result.Applied) != 0 {
		t.Fatalf("expected no applied fixes, got %+v", result.Applied)
	}
	if len(result.Remaining) != 0 {
		t.Fatalf("expected no remaining issues, got %+v", result.Remaining)
	}
	if _, err := os.Stat(filepath.Join(root, "CLAUDE.md")); !os.IsNotExist(err) {
		t.Fatalf("expected CLAUDE.md to remain absent, stat err=%v", err)
	}
}

func runFix(t *testing.T, root string) FixResult {
	t.Helper()

	result, err := Fix(root)
	if err != nil {
		t.Fatal(err)
	}

	return result
}

func requireAppliedRule(t *testing.T, fixes []AppliedFix, rule string) {
	t.Helper()

	for _, fix := range fixes {
		if fix.Rule == rule {
			return
		}
	}

	t.Fatalf("expected applied rule %q in %+v", rule, fixes)
}

func requireRemainingRule(t *testing.T, issues []Issue, rule string) {
	t.Helper()

	for _, issue := range issues {
		if issue.Rule == rule {
			return
		}
	}

	t.Fatalf("expected remaining rule %q in %+v", rule, issues)
}

func requireFileContent(t *testing.T, path, want string) {
	t.Helper()

	content, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(content) != want {
		t.Fatalf("unexpected file content in %s: got %q want %q", path, string(content), want)
	}
}
