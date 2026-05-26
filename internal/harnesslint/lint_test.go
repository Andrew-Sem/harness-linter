package harnesslint

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestLintMissingClaude(t *testing.T) {
	root := t.TempDir()
	writeFile(t, filepath.Join(root, "AGENTS.md"), "# Root\n")

	issues := runLint(t, root)
	requireRule(t, issues, "agents-missing-claude")
}

func TestLintMissingAgents(t *testing.T) {
	root := t.TempDir()
	writeFile(t, filepath.Join(root, "CLAUDE.md"), claudeInclude+"\n")

	issues := runLint(t, root)
	requireRule(t, issues, "claude-missing-agents")
}

func TestLintInvalidClaudeContent(t *testing.T) {
	root := t.TempDir()
	writeFile(t, filepath.Join(root, "AGENTS.md"), "# Root\n")
	writeFile(t, filepath.Join(root, "CLAUDE.md"), "something else\n")

	issues := runLint(t, root)
	requireRule(t, issues, "claude-invalid-content")
}

func TestLintValidClaudeContent(t *testing.T) {
	root := t.TempDir()
	writeFile(t, filepath.Join(root, "AGENTS.md"), "# Root\n")
	writeFile(t, filepath.Join(root, "CLAUDE.md"), claudeInclude+"\n")

	issues := runLint(t, root)
	if len(issues) != 0 {
		t.Fatalf("expected no issues, got %+v", issues)
	}
}

func TestLintRejectsNestedReadme(t *testing.T) {
	root := t.TempDir()
	writeFile(t, filepath.Join(root, "docs", "README.md"), "# Docs\n")

	issues := runLint(t, root)
	requireRule(t, issues, "nested-guide-file")
	requireIssueMessageContains(t, issues, "nested-guide-file", "move its directory guidance into AGENTS.md")
}

func TestLintRejectsNestedIndexCaseInsensitive(t *testing.T) {
	root := t.TempDir()
	writeFile(t, filepath.Join(root, "docs", "InDeX.mD"), "# Docs\n")

	issues := runLint(t, root)
	requireRule(t, issues, "nested-guide-file")
	requireIssueMessageContains(t, issues, "nested-guide-file", "if this directory already has AGENTS.md, merge the content there instead of keeping both files")
}

func TestLintAllowsRootReadmeAndIndex(t *testing.T) {
	root := t.TempDir()
	writeFile(t, filepath.Join(root, "README.md"), "# Root readme\n")
	writeFile(t, filepath.Join(root, "index.md"), "# Root index\n")

	issues := runLint(t, root)
	if len(issues) != 0 {
		t.Fatalf("expected no issues, got %+v", issues)
	}
}

func TestLintBrokenAgentLink(t *testing.T) {
	root := t.TempDir()
	writeFile(t, filepath.Join(root, "AGENTS.md"), "- [Missing](docs/missing.md)\n")
	writeFile(t, filepath.Join(root, "CLAUDE.md"), claudeInclude+"\n")

	issues := runLint(t, root)
	requireRule(t, issues, "agents-broken-link")
}

func TestLintValidAgentLink(t *testing.T) {
	root := t.TempDir()
	writeFile(t, filepath.Join(root, "docs", "present.md"), "# Present\n")
	writeFile(t, filepath.Join(root, "AGENTS.md"), "- [Present](docs/present.md)\n")
	writeFile(t, filepath.Join(root, "CLAUDE.md"), claudeInclude+"\n")

	issues := runLint(t, root)
	if len(issues) != 0 {
		t.Fatalf("expected no issues, got %+v", issues)
	}
}

func TestLintIgnoresExternalAndAnchorLinks(t *testing.T) {
	root := t.TempDir()
	writeFile(t, filepath.Join(root, "docs", "present.md"), "# Present\n")
	writeFile(t, filepath.Join(root, "AGENTS.md"), "- [External](https://example.com)\n- [Mail](mailto:test@example.com)\n- [Anchor](#section)\n- [Fragment](docs/present.md#section)\n")
	writeFile(t, filepath.Join(root, "CLAUDE.md"), claudeInclude+"\n")

	issues := runLint(t, root)
	if len(issues) != 0 {
		t.Fatalf("expected no issues, got %+v", issues)
	}
}

func TestLintIgnoresThoughtsDir(t *testing.T) {
	root := t.TempDir()
	writeFile(t, filepath.Join(root, "thoughts", "AGENTS.md"), "# Scratch\n")

	issues := runLint(t, root)
	if len(issues) != 0 {
		t.Fatalf("expected no issues, got %+v", issues)
	}
}

func TestLintConfigOverrideIgnorePaths(t *testing.T) {
	root := t.TempDir()
	writeFile(t, filepath.Join(root, configFileName), "{\n  \"files\": {\n    \"ignore\": [\"scratch/**\"]\n  }\n}\n")
	writeFile(t, filepath.Join(root, "thoughts", "AGENTS.md"), "# Scratch\n")

	issues := runLint(t, root)
	requireRule(t, issues, "agents-missing-claude")
}

func TestLintConfigIgnoreSpecificAgentsFile(t *testing.T) {
	root := t.TempDir()
	writeFile(t, filepath.Join(root, configFileName), "{\n  \"files\": {\n    \"ignore\": [\"docs/AGENTS.md\"]\n  }\n}\n")
	writeFile(t, filepath.Join(root, "docs", "AGENTS.md"), "# Docs\n")

	issues := runLint(t, root)
	if len(issues) != 0 {
		t.Fatalf("expected no issues, got %+v", issues)
	}
}

func TestLintConfigIgnoreSpecificClaudeFile(t *testing.T) {
	root := t.TempDir()
	writeFile(t, filepath.Join(root, configFileName), "{\n  \"files\": {\n    \"ignore\": [\"CLAUDE.md\"]\n  }\n}\n")
	writeFile(t, filepath.Join(root, "AGENTS.md"), "# Root\n")

	issues := runLint(t, root)
	if len(issues) != 0 {
		t.Fatalf("expected no issues, got %+v", issues)
	}
}

func TestLintConfigDisablePairing(t *testing.T) {
	root := t.TempDir()
	writeFile(t, filepath.Join(root, configFileName), "{\n  \"linter\": {\n    \"rules\": {\n      \"pairing\": false\n    }\n  }\n}\n")
	writeFile(t, filepath.Join(root, "AGENTS.md"), "# Root\n")

	issues := runLint(t, root)
	if len(issues) != 0 {
		t.Fatalf("expected no issues, got %+v", issues)
	}
}

func TestLintConfigDisableClaudeInclude(t *testing.T) {
	root := t.TempDir()
	writeFile(t, filepath.Join(root, configFileName), "{\n  \"linter\": {\n    \"rules\": {\n      \"claudeInclude\": false,\n      \"pairing\": false\n    }\n  }\n}\n")
	writeFile(t, filepath.Join(root, "AGENTS.md"), "# Root\n")
	writeFile(t, filepath.Join(root, "CLAUDE.md"), "wrong\n")

	issues := runLint(t, root)
	if len(issues) != 0 {
		t.Fatalf("expected no issues, got %+v", issues)
	}
}

func TestLintConfigDisableBrokenLinks(t *testing.T) {
	root := t.TempDir()
	writeFile(t, filepath.Join(root, configFileName), "{\n  \"linter\": {\n    \"rules\": {\n      \"brokenLinks\": false\n    }\n  }\n}\n")
	writeFile(t, filepath.Join(root, "AGENTS.md"), "- [Missing](docs/missing.md)\n")
	writeFile(t, filepath.Join(root, "CLAUDE.md"), claudeInclude+"\n")

	issues := runLint(t, root)
	if len(issues) != 0 {
		t.Fatalf("expected no issues, got %+v", issues)
	}
}

func TestLintDuplicateExecPlanIDs(t *testing.T) {
	root := t.TempDir()
	writeFile(t, filepath.Join(root, "docs", "exec-plans", "active", "001-first.md"), "# Exec Plan 001: First\n")
	writeFile(t, filepath.Join(root, "docs", "exec-plans", "completed", "001-second.md"), "# Exec Plan 001: Second\n")

	issues := runLint(t, root)
	requireRule(t, issues, "exec-plan-duplicate-id")
	requireIssueMessageContains(t, issues, "exec-plan-duplicate-id", "execution plan ID 001 is duplicated across")
}

func TestLintRejectsActiveExecPlanAtLintTime(t *testing.T) {
	root := t.TempDir()
	writeFile(t, filepath.Join(root, "docs", "exec-plans", "active", "002-task.md"), "# Exec Plan 002: Task\n\n- [ ] Step\n")

	issues := runLint(t, root)
	requireRule(t, issues, "exec-plan-active-present")
	requireIssueMessageContains(t, issues, "exec-plan-active-present", "move it to docs/exec-plans/completed/ before the final lint run")
}

func TestLintRejectsFullyCompletePlanInActive(t *testing.T) {
	root := t.TempDir()
	writeFile(t, filepath.Join(root, "docs", "exec-plans", "active", "003-task.md"), "# Exec Plan 003: Task\n\n- [x] Step\n")

	issues := runLint(t, root)
	requireRule(t, issues, "exec-plan-active-fully-complete")
	requireIssueMessageContains(t, issues, "exec-plan-active-fully-complete", "has no open checkboxes but still lives in docs/exec-plans/active/")
}

func TestLintRejectsOpenCheckboxesInCompletedPlan(t *testing.T) {
	root := t.TempDir()
	writeFile(t, filepath.Join(root, "docs", "exec-plans", "completed", "004-task.md"), "# Exec Plan 004: Task\n\n- [ ] Step\n")

	issues := runLint(t, root)
	requireRule(t, issues, "exec-plan-completed-open-checkbox")
	requireIssueMessageContains(t, issues, "exec-plan-completed-open-checkbox", "still has open checkboxes")
}

func TestLintRejectsBrokenOperationalDocPathInReadme(t *testing.T) {
	root := t.TempDir()
	writeFile(t, filepath.Join(root, "README.md"), "See `docs/missing.md`.\n")

	issues := runLint(t, root)
	requireRule(t, issues, "operational-doc-broken-path")
	requireIssueMessageContains(t, issues, "operational-doc-broken-path", "docs/missing.md")
}

func TestLintAcceptsExistingOperationalDocPath(t *testing.T) {
	root := t.TempDir()
	writeFile(t, filepath.Join(root, "docs", "present.md"), "# Present\n")
	writeFile(t, filepath.Join(root, "README.md"), "See `docs/present.md`.\n")

	issues := runLint(t, root)
	if len(issues) != 0 {
		t.Fatalf("expected no issues, got %+v", issues)
	}
}

func TestLintInvalidConfig(t *testing.T) {
	root := t.TempDir()
	writeFile(t, filepath.Join(root, configFileName), "{\n  \"linter\": {\n    \"unknown\": true\n  }\n}\n")

	_, err := Lint(root)
	if err == nil {
		t.Fatal("expected config error")
	}
}

func TestLintSmokeCurrentRepo(t *testing.T) {
	_, filename, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("failed to resolve test file path")
	}

	root := filepath.Clean(filepath.Join(filepath.Dir(filename), "..", ".."))
	issues := runLint(t, root)
	if len(issues) != 0 {
		t.Fatalf("expected no issues, got %+v", issues)
	}
}

func runLint(t *testing.T, root string) []Issue {
	t.Helper()

	issues, err := Lint(root)
	if err != nil {
		t.Fatal(err)
	}

	return issues
}

func requireRule(t *testing.T, issues []Issue, rule string) {
	t.Helper()

	for _, issue := range issues {
		if issue.Rule == rule {
			return
		}
	}

	t.Fatalf("expected rule %q in %+v", rule, issues)
}

func requireIssueMessageContains(t *testing.T, issues []Issue, rule, want string) {
	t.Helper()

	for _, issue := range issues {
		if issue.Rule == rule && strings.Contains(issue.Message, want) {
			return
		}
	}

	t.Fatalf("expected rule %q with message containing %q in %+v", rule, want, issues)
}

func writeFile(t *testing.T, path, content string) {
	t.Helper()

	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}

	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}
