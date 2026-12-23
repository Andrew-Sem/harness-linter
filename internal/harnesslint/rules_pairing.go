package harnesslint

import (
	"fmt"
	pathpkg "path"
	"strings"

	"github.com/Andrew-Sem/harness-linter/specs/contract"
)

const canonicalClaudeInclude = "@AGENTS.md"

func joinRel(dir, name string) string {
	if dir == "." || dir == "" {
		return name
	}
	return dir + "/" + name
}

func findExactEntry(entries []contract.Entry, name string) (contract.Entry, bool) {
	for _, e := range entries {
		if e.Name == name {
			return e, true
		}
	}
	return contract.Entry{}, false
}

func checkPairingAndNested(ws contract.WorkspaceFS, idx *repoIndex) ([]contract.Finding, error) {
	cfg := idx.cfg
	var findings []contract.Finding

	for _, dir := range idx.dirList {
		entries := idx.dirs[dir]
		agentsEntry, hasAgentsEntry := findExactEntry(entries, "AGENTS.md")
		hasAgents := hasAgentsEntry && agentsEntry.IsRegular && !agentsEntry.IsDir && !agentsEntry.IsBrokenSymlink

		agentsPath := joinRel(dir, "AGENTS.md")
		ignoredAgents := idx.isIgnored(agentsPath, false)

		if cfg.pairing.Level != contract.SeverityOff || cfg.claudeInclude.Level != contract.SeverityOff {
			for _, shimName := range cfg.pairing.Shims {
				shimPath := joinRel(dir, shimName)
				ignoredShim := idx.isIgnored(shimPath, false)
				shimEntry, hasShimEntry := findExactEntry(entries, shimName)
				hasShim := hasShimEntry && shimEntry.IsRegular && !shimEntry.IsDir && !shimEntry.IsSymlink && !shimEntry.IsBrokenSymlink

				if hasShimEntry && (shimEntry.IsDir || shimEntry.IsSymlink || !shimEntry.IsRegular) {
					sev := cfg.pairing.Level
					if sev == contract.SeverityOff {
						sev = cfg.claudeInclude.Level
					}
					if sev != contract.SeverityOff {
						findings = append(findings, contract.Finding{
							Path:     shimPath,
							Rule:     "claude-invalid-target",
							Severity: sev,
							Message:  fmt.Sprintf("%s must be a regular file, not a directory, symlink, or special file", shimName),
							Hint:     fmt.Sprintf("Replace %s with a regular file containing %q.", shimPath, canonicalClaudeInclude),
						})
					}
					continue
				}

				if cfg.pairing.Level != contract.SeverityOff && hasAgents && !hasShim && !ignoredShim {
					ruleName := "agents-missing-claude"
					if shimName != "CLAUDE.md" {
						ruleName = "agents-missing-shim"
					}
					findings = append(findings, contract.Finding{
						Path:     agentsPath,
						Rule:     ruleName,
						Severity: cfg.pairing.Level,
						Message:  fmt.Sprintf("AGENTS.md requires sibling %s for agent compatibility", shimName),
						Hint:     fmt.Sprintf("Run `harnessfix .` or create %s containing %q.", shimPath, canonicalClaudeInclude),
					})
				}

				if cfg.pairing.Level != contract.SeverityOff && hasShim && !hasAgents && !ignoredAgents {
					ruleName := "claude-missing-agents"
					if shimName != "CLAUDE.md" {
						ruleName = "shim-missing-agents"
					}
					findings = append(findings, contract.Finding{
						Path:     shimPath,
						Rule:     ruleName,
						Severity: cfg.pairing.Level,
						Message:  fmt.Sprintf("%s requires sibling AGENTS.md as the canonical source", shimName),
						Hint:     fmt.Sprintf("Create %s or remove orphaned %s.", agentsPath, shimPath),
					})
				}

				if cfg.claudeInclude.Level != contract.SeverityOff && hasShim {
					data, err := ws.ReadFile(shimPath)
					if err != nil {
						return nil, err
					}
					if strings.TrimSpace(string(data)) != canonicalClaudeInclude {
						findings = append(findings, contract.Finding{
							Path:     shimPath,
							Rule:     "claude-invalid-content",
							Severity: cfg.claudeInclude.Level,
							Message:  fmt.Sprintf("%s must contain only %q", shimName, canonicalClaudeInclude),
							Hint:     fmt.Sprintf("Move any custom instructions from %s into %s, then leave only %q in %s.", shimPath, agentsPath, canonicalClaudeInclude, shimPath),
						})
					}
				}
			}
		}

		if cfg.nestedGuide.Level != contract.SeverityOff && dir != "." {
			for _, e := range entries {
				if e.IsDir {
					continue
				}
				if !strings.EqualFold(e.Name, "README.md") && !strings.EqualFold(e.Name, "index.md") {
					continue
				}
				if cfg.nestedGuide.Mode == "conflict" && !hasAgents {
					continue
				}
				findings = append(findings, contract.Finding{
					Path:     e.Path,
					Rule:     "nested-guide-file",
					Severity: cfg.nestedGuide.Level,
					Message:  fmt.Sprintf("%s conflicts with directory guidance conventions in %s", e.Name, pathpkg.Dir(e.Path)),
					Hint:     fmt.Sprintf("Merge directory guidance into %s and remove %s.", agentsPath, e.Path),
				})
			}
		}
	}

	return findings, nil
}

func applyPairingFixes(ws contract.WorkspaceFS, idx *repoIndex) ([]contract.AppliedFix, error) {
	cfg := idx.cfg
	if cfg.pairing.Level == contract.SeverityOff {
		return nil, nil
	}

	var applied []contract.AppliedFix
	for _, dir := range idx.dirList {
		entries := idx.dirs[dir]
		agentsEntry, hasAgentsEntry := findExactEntry(entries, "AGENTS.md")
		hasAgents := hasAgentsEntry && agentsEntry.IsRegular && !agentsEntry.IsDir && !agentsEntry.IsBrokenSymlink
		if !hasAgents {
			continue
		}

		for _, shimName := range cfg.pairing.Shims {
			shimPath := joinRel(dir, shimName)
			if idx.isIgnored(shimPath, false) {
				continue
			}
			if _, existsInDir := findExactEntry(entries, shimName); existsInDir {
				continue
			}
			if _, existsOnDisk, err := ws.Lstat(shimPath); err != nil {
				return nil, err
			} else if existsOnDisk {
				continue
			}

			if err := ws.WriteFile(shimPath, []byte(canonicalClaudeInclude+"\n"), 0o644); err != nil {
				return nil, err
			}
			ruleName := "agents-missing-claude"
			if shimName != "CLAUDE.md" {
				ruleName = "agents-missing-shim"
			}
			applied = append(applied, contract.AppliedFix{
				Path:    shimPath,
				Rule:    ruleName,
				Message: fmt.Sprintf("created %s with canonical include", shimName),
			})
		}
	}

	return applied, nil
}
