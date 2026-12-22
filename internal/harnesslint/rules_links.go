package harnesslint

import (
	"fmt"
	pathpkg "path"
	"strings"

	"github.com/Andrew-Sem/harness-linter/specs/contract"
)

func resolveRepoTarget(fromFile, rawTarget string) (string, bool) {
	if strings.HasPrefix(rawTarget, "/") {
		clean := pathpkg.Clean(strings.TrimPrefix(rawTarget, "/"))
		if clean == "." || strings.HasPrefix(clean, "..") {
			return "", false
		}
		return clean, true
	}
	dir := pathpkg.Dir(fromFile)
	joined := pathpkg.Clean(pathpkg.Join(dir, rawTarget))
	if joined == ".." || strings.HasPrefix(joined, "../") {
		return "", false
	}
	if joined == "." {
		return ".", true
	}
	return joined, true
}

func checkLinksAndIncludes(ws contract.WorkspaceFS, idx *repoIndex) ([]contract.Finding, error) {
	cfg := idx.cfg
	var findings []contract.Finding
	headingCache := make(map[string]map[string]bool)

	getHeadings := func(rel string) (map[string]bool, error) {
		if h, ok := headingCache[rel]; ok {
			return h, nil
		}
		data, err := ws.ReadFile(rel)
		if err != nil {
			return nil, err
		}
		pm := parseMarkdown(string(data))
		headingCache[rel] = pm.Headings
		return pm.Headings, nil
	}

	for _, file := range idx.files {
		if file.IsBrokenSymlink {
			continue
		}
		isAgents := file.Name == "AGENTS.md"
		isClaude := file.Name == "CLAUDE.md"
		isSkill := file.Name == "SKILL.md" && strings.HasPrefix(file.Path, ".agents/skills/")
		isReadme := file.Path == "README.md"

		if !isAgents && !isClaude && !isSkill && !isReadme {
			continue
		}

		data, err := ws.ReadFile(file.Path)
		if err != nil {
			return nil, err
		}
		pm := parseMarkdown(string(data))

		checkAgentLinks := isAgents && cfg.brokenLinks.Level != contract.SeverityOff
		checkSkillLinks := isSkill && cfg.agentTooling.Level != contract.SeverityOff
		if checkAgentLinks || checkSkillLinks {
			sev := cfg.brokenLinks.Level
			if checkSkillLinks {
				sev = cfg.agentTooling.Level
			}
			for _, link := range pm.Links {
				if link.Target == "" || isExternalURI(link.Target) {
					continue
				}
				resolved, ok := resolveRepoTarget(file.Path, link.Target)
				if !ok {
					findings = append(findings, contract.Finding{
						Path:     file.Path,
						Line:     link.Line,
						Rule:     "agents-broken-link",
						Severity: sev,
						Message:  fmt.Sprintf("link escapes repository root: %s", link.Target),
						Hint:     "Point markdown links only to files or directories inside the repository.",
					})
					continue
				}
				entry, exists, err := ws.Stat(resolved)
				if err != nil {
					return nil, err
				}
				if !exists {
					findings = append(findings, contract.Finding{
						Path:     file.Path,
						Line:     link.Line,
						Rule:     "agents-broken-link",
						Severity: sev,
						Message:  fmt.Sprintf("linked path does not exist: %s", link.Target),
						Hint:     fmt.Sprintf("Update or remove the broken link to %s.", link.Target),
					})
					continue
				}
				if link.Anchor != "" && cfg.brokenAnchors.Level != contract.SeverityOff && !entry.IsDir && strings.HasSuffix(strings.ToLower(resolved), ".md") {
					headings, err := getHeadings(resolved)
					if err != nil {
						return nil, err
					}
					wantSlug := strings.ToLower(link.Anchor)
					if !headings[wantSlug] {
						findings = append(findings, contract.Finding{
							Path:     file.Path,
							Line:     link.Line,
							Rule:     "agents-broken-anchor",
							Severity: cfg.brokenAnchors.Level,
							Message:  fmt.Sprintf("anchor #%s not found in %s", link.Anchor, resolved),
							Hint:     fmt.Sprintf("Check headings in %s and update #%s.", resolved, link.Anchor),
						})
					}
				}
			}
		}

		if (isAgents || isClaude) && cfg.includeGraph.Level != contract.SeverityOff {
			if isClaude && strings.TrimSpace(string(data)) == canonicalClaudeInclude {
				continue
			}
			incFindings, err := checkIncludeGraphForFile(ws, file.Path, pm, cfg.includeGraph.Level)
			if err != nil {
				return nil, err
			}
			findings = append(findings, incFindings...)
		}

		if (isAgents || isReadme) && cfg.operationalDocPaths.Level != contract.SeverityOff {
			opFindings, err := checkOperationalDocPaths(ws, file.Path, pm, cfg.operationalDocPaths.Level)
			if err != nil {
				return nil, err
			}
			findings = append(findings, opFindings...)
		}
	}

	return findings, nil
}

func resolveIncludeTarget(ws contract.WorkspaceFS, fromFile, rawTarget string) (string, bool, error) {
	if strings.HasPrefix(rawTarget, "/") {
		clean := pathpkg.Clean(strings.TrimPrefix(rawTarget, "/"))
		if clean == "." || strings.HasPrefix(clean, "..") {
			return "", false, nil
		}
		return clean, true, nil
	}
	resolved, ok := resolveRepoTarget(fromFile, rawTarget)
	if !ok {
		return "", false, nil
	}
	if _, exists, err := ws.Stat(resolved); err != nil {
		return "", false, err
	} else if exists {
		return resolved, true, nil
	}
	if !strings.HasPrefix(rawTarget, ".") {
		rootCand := pathpkg.Clean(rawTarget)
		if rootCand != "." && !strings.HasPrefix(rootCand, "..") {
			if _, exists, err := ws.Stat(rootCand); err != nil {
				return "", false, err
			} else if exists {
				return rootCand, true, nil
			}
		}
	}
	return resolved, true, nil
}

func checkIncludeGraphForFile(ws contract.WorkspaceFS, startPath string, startPM parsedMarkdown, sev contract.Severity) ([]contract.Finding, error) {
	var findings []contract.Finding
	reportedCycles := make(map[string]bool)

	var visit func(current string, pm parsedMarkdown, stack []string, originLine int) error
	visit = func(current string, pm parsedMarkdown, stack []string, originLine int) error {
		for _, inc := range pm.Includes {
			resolved, ok, err := resolveIncludeTarget(ws, current, inc.Target)
			if err != nil {
				return err
			}
			if !ok {
				if current == startPath {
					findings = append(findings, contract.Finding{
						Path:     startPath,
						Line:     inc.Line,
						Rule:     "broken-include",
						Severity: sev,
						Message:  fmt.Sprintf("include directive escapes repository root: @%s", inc.Target),
						Hint:     "Use a repository-relative path for @include directives.",
					})
				}
				continue
			}

			line := originLine
			if current == startPath {
				line = inc.Line
			}
			inStack := false
			for _, s := range stack {
				if s == resolved {
					inStack = true
					break
				}
			}
			if inStack {
				key := startPath + "->" + resolved
				if !reportedCycles[key] {
					reportedCycles[key] = true
					findings = append(findings, contract.Finding{
						Path:     startPath,
						Line:     line,
						Rule:     "include-cycle",
						Severity: sev,
						Message:  fmt.Sprintf("cyclic @include detected involving %s", resolved),
						Hint:     fmt.Sprintf("Break the circular @include chain leading back to %s.", resolved),
					})
				}
				continue
			}

			entry, exists, err := ws.Stat(resolved)
			if err != nil {
				return err
			}
			if !exists || entry.IsDir {
				if current == startPath {
					findings = append(findings, contract.Finding{
						Path:     startPath,
						Line:     inc.Line,
						Rule:     "broken-include",
						Severity: sev,
						Message:  fmt.Sprintf("included file does not exist: @%s", inc.Target),
						Hint:     fmt.Sprintf("Create %s or remove @%s from %s.", resolved, inc.Target, startPath),
					})
				}
				continue
			}

			nextData, err := ws.ReadFile(resolved)
			if err != nil {
				return err
			}
			nextPM := parseMarkdown(string(nextData))
			if err := visit(resolved, nextPM, append(stack, resolved), line); err != nil {
				return err
			}
		}
		return nil
	}

	if err := visit(startPath, startPM, []string{startPath}, 0); err != nil {
		return nil, err
	}
	return findings, nil
}

var wellKnownRootFiles = map[string]bool{
	"justfile":           true,
	"Makefile":           true,
	"docker-compose.yml": true,
	"harnesslint.json":   true,
	"ARCHITECTURE.md":    true,
}

func checkOperationalDocPaths(ws contract.WorkspaceFS, docPath string, pm parsedMarkdown, sev contract.Severity) ([]contract.Finding, error) {
	seen := make(map[string]bool)
	var findings []contract.Finding

	for _, span := range pm.InlineCode {
		target := normalizeOperationalTarget(span.Value)
		if target == "" || seen[target] || !looksLikeOperationalPath(target) {
			continue
		}
		seen[target] = true

		exists, err := operationalTargetExists(ws, docPath, target)
		if err != nil {
			return nil, err
		}
		if !exists {
			findings = append(findings, contract.Finding{
				Path:     docPath,
				Line:     span.Line,
				Rule:     "operational-doc-broken-path",
				Severity: sev,
				Message:  fmt.Sprintf("operational doc references a path that does not exist: %s", target),
				Hint:     fmt.Sprintf("Update or remove the stale path reference %q.", target),
			})
		}
	}

	return findings, nil
}

func normalizeOperationalTarget(raw string) string {
	s := strings.TrimSpace(raw)
	s = strings.TrimRight(s, ".,;:")
	if idx := strings.LastIndex(s, ":"); idx > 0 {
		suffix := s[idx+1:]
		allDigits := len(suffix) > 0
		for _, r := range suffix {
			if r < '0' || r > '9' {
				allDigits = false
				break
			}
		}
		if allDigits {
			s = s[:idx]
		}
	}
	s = strings.TrimSuffix(s, "/")
	return strings.TrimSpace(s)
}

func looksLikeOperationalPath(target string) bool {
	if target == "" {
		return false
	}
	if strings.ContainsAny(target, " \t<>{}*?[]$()") {
		return false
	}
	if strings.HasPrefix(target, "@") || strings.HasPrefix(target, "/") || strings.Contains(target, "://") || strings.Contains(target, "NNN-") {
		return false
	}
	if base := pathpkg.Base(target); strings.HasPrefix(base, ".env") {
		return false
	}
	if wellKnownRootFiles[target] {
		return true
	}
	if !strings.Contains(target, "/") {
		return false
	}
	ext := strings.ToLower(pathpkg.Ext(target))
	switch ext {
	case ".md", ".json", ".yml", ".yaml", ".toml", ".go", ".ts", ".tsx", ".js", ".mjs", ".py", ".sh", ".rs":
		return true
	}
	for _, prefix := range []string{"docs/", "apps/", "packages/", "cmd/", "internal/", "src/", "lib/", "tools/", "scripts/", ".github/", ".agents/"} {
		if strings.HasPrefix(target, prefix) {
			return true
		}
	}
	return false
}

func operationalTargetExists(ws contract.WorkspaceFS, docPath, target string) (bool, error) {
	if resolved, ok := resolveRepoTarget(docPath, target); ok {
		if _, exists, err := ws.Stat(resolved); err != nil {
			return false, err
		} else if exists {
			return true, nil
		}
	}
	clean := cleanRelPath(target)
	if clean == ".." || strings.HasPrefix(clean, "../") {
		return false, nil
	}
	if _, exists, err := ws.Stat(clean); err != nil {
		return false, err
	} else if exists {
		return true, nil
	}
	return false, nil
}
