package harnesslint

import (
	"fmt"
	"os"
	pathpkg "path"
	"regexp"
	"strings"

	"github.com/Andrew-Sem/harness-linter/specs/contract"
)

var lineAnchorRE = regexp.MustCompile(`^L\d+(?:-L\d+)?$`)

func resolveRepoTarget(fromFile, rawTarget string) (string, bool) {
	if strings.ContainsRune(rawTarget, 0) {
		return "", false
	}
	norm := strings.ReplaceAll(rawTarget, "\\", "/")
	if strings.HasPrefix(norm, "//") {
		return "", false
	}
	if strings.HasPrefix(norm, "/") {
		trimmed := strings.TrimPrefix(norm, "/")
		if trimmed == "" {
			return ".", true
		}
		clean := pathpkg.Clean(trimmed)
		if clean == ".." || strings.HasPrefix(clean, "../") {
			return "", false
		}
		return clean, true
	}
	dir := pathpkg.Dir(fromFile)
	joined := pathpkg.Clean(pathpkg.Join(dir, norm))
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
	parsedCache := make(map[string]parsedMarkdown)

	getParsed := func(rel string) (parsedMarkdown, bool, error) {
		if pm, ok := parsedCache[rel]; ok {
			return pm, true, nil
		}
		data, err := ws.ReadFile(rel)
		if err != nil {
			if os.IsPermission(err) {
				return parsedMarkdown{}, false, nil
			}
			return parsedMarkdown{}, false, err
		}
		pm := parseMarkdown(string(data))
		parsedCache[rel] = pm
		return pm, true, nil
	}

	reportedIncludes := make(map[string]bool)
	safeAcyclicNodes := make(map[string]bool)

	for _, file := range idx.files {
		if file.IsBrokenSymlink || !file.IsRegular || file.IsSymlink {
			continue
		}
		isAgents := file.Name == "AGENTS.md"
		isClaude := file.Name == "CLAUDE.md"
		if !isAgents && !isClaude {
			continue
		}

		data, err := ws.ReadFile(file.Path)
		if err != nil {
			return nil, err
		}
		pm := parseMarkdown(string(data))
		parsedCache[file.Path] = pm

		isCanonicalClaude := isClaude && strings.TrimSpace(string(data)) == canonicalClaudeInclude
		checkLinks := (isAgents || (isClaude && !isCanonicalClaude)) && cfg.brokenLinks.Level != contract.SeverityOff
		checkAnchors := (isAgents || (isClaude && !isCanonicalClaude)) && cfg.brokenAnchors.Level != contract.SeverityOff

		if checkLinks || checkAnchors {
			for _, link := range pm.Links {
				if link.Target == "" {
					if checkAnchors && link.Anchor != "" && !link.HasPlainQuery && !lineAnchorRE.MatchString(link.Anchor) {
						wantSlug := strings.ToLower(link.Anchor)
						if !pm.Headings[wantSlug] {
							findings = append(findings, contract.Finding{
								Path:     file.Path,
								Line:     link.Line,
								Rule:     "agents-broken-anchor",
								Severity: cfg.brokenAnchors.Level,
								Message:  fmt.Sprintf("anchor #%s not found in %s", link.Anchor, file.Path),
								Hint:     fmt.Sprintf("Check headings in %s and update #%s.", file.Path, link.Anchor),
							})
						}
					}
					continue
				}
				if isExternalURI(link.Target) {
					continue
				}
				if strings.ContainsRune(link.Target, 0) {
					if checkLinks {
						findings = append(findings, contract.Finding{
							Path:     file.Path,
							Line:     link.Line,
							Rule:     "agents-broken-link",
							Severity: cfg.brokenLinks.Level,
							Message:  fmt.Sprintf("invalid linked path: %s", link.Raw),
							Hint:     "Point markdown links only to valid files or directories inside the repository.",
						})
					}
					continue
				}
				resolved, ok := resolveRepoTarget(file.Path, link.Target)
				if !ok {
					if checkLinks {
						findings = append(findings, contract.Finding{
							Path:     file.Path,
							Line:     link.Line,
							Rule:     "agents-broken-link",
							Severity: cfg.brokenLinks.Level,
							Message:  fmt.Sprintf("link escapes repository root: %s", link.Target),
							Hint:     "Point markdown links only to files or directories inside the repository.",
						})
					}
					continue
				}
				entry, exists, err := ws.Stat(resolved)
				if err != nil {
					return nil, err
				}
				if !exists || entry.EscapesRoot {
					if checkLinks {
						msg := fmt.Sprintf("linked path does not exist: %s", link.Target)
						hint := fmt.Sprintf("Update or remove the broken link to %s.", link.Target)
						if exists && entry.EscapesRoot {
							msg = fmt.Sprintf("linked path escapes repository root via symlink: %s", link.Target)
							hint = "Point markdown links only to targets inside the repository."
						}
						findings = append(findings, contract.Finding{
							Path:     file.Path,
							Line:     link.Line,
							Rule:     "agents-broken-link",
							Severity: cfg.brokenLinks.Level,
							Message:  msg,
							Hint:     hint,
						})
					}
					continue
				}
				if checkAnchors && link.Anchor != "" && !link.HasPlainQuery && !lineAnchorRE.MatchString(link.Anchor) && !entry.IsDir && entry.IsRegular && strings.HasSuffix(strings.ToLower(resolved), ".md") {
					targetPM, loaded, err := getParsed(resolved)
					if err != nil {
						return nil, err
					}
					if loaded {
						wantSlug := strings.ToLower(link.Anchor)
						if !targetPM.Headings[wantSlug] {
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
		}

		if (isAgents || isClaude) && cfg.includeGraph.Level != contract.SeverityOff {
			if isCanonicalClaude {
				continue
			}
			incFindings, err := checkIncludeGraphForFile(ws, file.Path, pm, cfg.includeGraph.Level, getParsed, safeAcyclicNodes, reportedIncludes)
			if err != nil {
				return nil, err
			}
			findings = append(findings, incFindings...)
		}
	}

	return findings, nil
}

func resolveIncludeTarget(ws contract.WorkspaceFS, fromFile, rawTarget string) (string, bool, error) {
	if strings.ContainsRune(rawTarget, 0) {
		return "", false, nil
	}
	norm := strings.ReplaceAll(rawTarget, "\\", "/")
	if strings.HasPrefix(norm, "//") {
		return "", false, nil
	}
	if strings.HasPrefix(norm, "/") {
		trimmed := strings.TrimPrefix(norm, "/")
		if trimmed == "" {
			return "", false, nil
		}
		clean := pathpkg.Clean(trimmed)
		if clean == ".." || strings.HasPrefix(clean, "../") {
			return "", false, nil
		}
		return clean, true, nil
	}
	resolved, ok := resolveRepoTarget(fromFile, norm)
	if !ok {
		return "", false, nil
	}
	if _, exists, err := ws.Stat(resolved); err != nil {
		return "", false, err
	} else if exists {
		return resolved, true, nil
	}
	if !strings.HasPrefix(norm, ".") {
		rootCand := pathpkg.Clean(norm)
		if rootCand != "." && rootCand != ".." && !strings.HasPrefix(rootCand, "../") {
			if _, exists, err := ws.Stat(rootCand); err != nil {
				return "", false, err
			} else if exists {
				return rootCand, true, nil
			}
		}
	}
	return resolved, true, nil
}

func checkIncludeGraphForFile(
	ws contract.WorkspaceFS,
	startPath string,
	startPM parsedMarkdown,
	sev contract.Severity,
	getParsed func(string) (parsedMarkdown, bool, error),
	safeAcyclic map[string]bool,
	reported map[string]bool,
) ([]contract.Finding, error) {
	var findings []contract.Finding

	for _, rootInc := range startPM.Includes {
		visiting := map[string]bool{startPath: true}
		visitedInBranch := make(map[string]bool)

		var visitEdge func(parent string, inc includeDirective, originLine int) (bool, error)
		visitEdge = func(parent string, inc includeDirective, originLine int) (bool, error) {
			resolved, ok, err := resolveIncludeTarget(ws, parent, inc.Target)
			if err != nil {
				return false, err
			}
			if !ok {
				key := fmt.Sprintf("broken:%s:%d:%s", parent, inc.Line, inc.Target)
				if !reported[key] {
					reported[key] = true
					findings = append(findings, contract.Finding{
						Path:     parent,
						Line:     inc.Line,
						Rule:     "broken-include",
						Severity: sev,
						Message:  fmt.Sprintf("include directive escapes repository root: @%s", inc.Target),
						Hint:     "Use a repository-relative path for @include directives.",
					})
				}
				return false, nil
			}

			if visiting[resolved] {
				key := fmt.Sprintf("cycle:%s:%d:%s", startPath, originLine, resolved)
				if !reported[key] {
					reported[key] = true
					findings = append(findings, contract.Finding{
						Path:     startPath,
						Line:     originLine,
						Rule:     "include-cycle",
						Severity: sev,
						Message:  fmt.Sprintf("cyclic @include detected involving %s", resolved),
						Hint:     fmt.Sprintf("Break the circular @include chain leading back to %s.", resolved),
					})
				}
				return true, nil
			}

			entry, exists, err := ws.Stat(resolved)
			if err != nil {
				return false, err
			}
			if !exists || entry.IsDir || !entry.IsRegular || entry.EscapesRoot {
				key := fmt.Sprintf("broken:%s:%d:%s", parent, inc.Line, inc.Target)
				if !reported[key] {
					reported[key] = true
					msg := fmt.Sprintf("included file does not exist: @%s", inc.Target)
					hint := fmt.Sprintf("Create %s or remove @%s from %s.", resolved, inc.Target, parent)
					if exists && entry.EscapesRoot {
						msg = fmt.Sprintf("included file escapes repository root via symlink: @%s", inc.Target)
						hint = "Point @include directives only to files inside the repository."
					}
					findings = append(findings, contract.Finding{
						Path:     parent,
						Line:     inc.Line,
						Rule:     "broken-include",
						Severity: sev,
						Message:  msg,
						Hint:     hint,
					})
				}
				return false, nil
			}

			if safeAcyclic[resolved] || visitedInBranch[resolved] {
				return false, nil
			}

			nextPM, loaded, err := getParsed(resolved)
			if err != nil {
				return false, err
			}
			if !loaded {
				return false, nil
			}

			visiting[resolved] = true
			hasCycle := false
			for _, childInc := range nextPM.Includes {
				childCycle, err := visitEdge(resolved, childInc, originLine)
				if err != nil {
					delete(visiting, resolved)
					return false, err
				}
				if childCycle {
					hasCycle = true
				}
			}
			delete(visiting, resolved)

			visitedInBranch[resolved] = true
			if !hasCycle {
				safeAcyclic[resolved] = true
			}
			return hasCycle, nil
		}

		if _, err := visitEdge(startPath, rootInc, rootInc.Line); err != nil {
			return nil, err
		}
	}

	return findings, nil
}
