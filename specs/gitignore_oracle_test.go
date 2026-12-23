package specs_test

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/Andrew-Sem/harness-linter/specs/contract"
	"github.com/Andrew-Sem/harness-linter/specs/extensions"
)

func TestGitignoreDifferentialOracle(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git binary not available")
	}

	bins, err := extensions.BuildBinaries()
	if err != nil {
		t.Fatalf("build binaries: %v", err)
	}

	cases := []struct {
		name      string
		gitignore map[string]string
		dirs      []string
	}{
		{
			name: "file rule with dir negation and re-include",
			gitignore: map[string]string{
				".gitignore": "*.md\n!docs/\n!keep/AGENTS.md\n",
			},
			dirs: []string{"docs", "keep", "other"},
		},
		{
			name: "anchored and doublestar and nested gitignore",
			gitignore: map[string]string{
				".gitignore":      "/top/\n**/skip/**\nbuild/\n!build/\nbuild/*.tmp\n",
				"apps/.gitignore": "local/\n!local/\nlocal/AGENTS.md\n",
				"deep/.gitignore": "*.md\n!AGENTS.md\n",
			},
			dirs: []string{
				"top",
				"nested/top",
				"a/skip/b",
				"build",
				"apps/local",
				"apps/ok",
				"deep",
			},
		},
		{
			name: "trailing slash dir rule vs file and comments",
			gitignore: map[string]string{
				".gitignore":     "# comment\n\nAGENTS.md/\nignored-dir/\nfoo/**\n!foo/AGENTS.md\nbar/**\n",
				"bar/.gitignore": "!/AGENTS.md\n",
			},
			dirs: []string{".", "ignored-dir", "visible", "foo", "foo/sub", "bar", "bar/sub"},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			initCmd := exec.Command("git", "init", "-q")
			initCmd.Dir = dir
			if out, err := initCmd.CombinedOutput(); err != nil {
				t.Fatalf("git init failed: %v (%s)", err, string(out))
			}

			writeDiskFile(t, filepath.Join(dir, "harnesslint.json"), `{"files":{"useDefaultIgnores":false,"useGitignore":true},"linter":{"rules":{"pairing":"off","claudeInclude":"off"}}}`+"\n")
			for rel, content := range tc.gitignore {
				writeDiskFile(t, filepath.Join(dir, filepath.FromSlash(rel)), content)
			}

			var agentPaths []string
			for _, d := range tc.dirs {
				rel := "AGENTS.md"
				if d != "." {
					rel = d + "/AGENTS.md"
				}
				writeDiskFile(t, filepath.Join(dir, filepath.FromSlash(rel)), "- [Bad](missing.md)\n")
				agentPaths = append(agentPaths, rel)
			}

			res, err := extensions.RunCommand(bins.Lint, dir, "--format", "json", ".")
			if err != nil {
				t.Fatalf("run harnesslint: %v", err)
			}
			if res.ExitCode != contract.ExitOK && res.ExitCode != contract.ExitFindings {
				t.Fatalf("unexpected exit %d stderr=%q", res.ExitCode, res.Stderr)
			}

			var report struct {
				Findings []contract.Finding `json:"findings"`
			}
			if err := json.Unmarshal([]byte(res.Stdout), &report); err != nil {
				t.Fatalf("unmarshal json: %v (stdout=%q)", err, res.Stdout)
			}
			lintedAgents := make(map[string]bool)
			for _, f := range report.Findings {
				if f.Rule == "agents-broken-link" {
					lintedAgents[f.Path] = true
				}
			}

			for _, rel := range agentPaths {
				gitIgnored := gitCheckIgnore(t, dir, rel)
				lintIgnored := !lintedAgents[rel]
				if gitIgnored != lintIgnored {
					t.Errorf("gitignore mismatch for %s: git ignored=%v, harnesslint ignored=%v", rel, gitIgnored, lintIgnored)
				}
			}
		})
	}
}

func gitCheckIgnore(t *testing.T, repoDir, rel string) bool {
	t.Helper()
	cmd := exec.Command("git", "check-ignore", "-q", "--no-index", rel)
	cmd.Dir = repoDir
	err := cmd.Run()
	if err == nil {
		return true
	}
	if exitErr, ok := err.(*exec.ExitError); ok && exitErr.ExitCode() == 1 {
		return false
	}
	if _, statErr := os.Stat(filepath.Join(repoDir, filepath.FromSlash(rel))); statErr != nil {
		t.Fatalf("missing test file %s: %v", rel, statErr)
	}
	t.Fatalf("git check-ignore failed for %s: %v", rel, err)
	return false
}
