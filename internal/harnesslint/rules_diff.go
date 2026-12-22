package harnesslint

import (
	"fmt"
	"regexp"
	"strings"

	"github.com/Andrew-Sem/harness-linter/specs/contract"
)

var (
	testSkipRE = regexp.MustCompile(`\b(?:it|test|describe)\.skip\s*\(|\bt\.Skip(?:f|Now)?\s*\(|@pytest\.mark\.skip\b|\bpytest\.skip\s*\(`)

	tsIgnoreRE      = regexp.MustCompile(`//\s*@ts-(?:ignore|expect-error)\b(.*)$`)
	eslintDisableRE = regexp.MustCompile(`(?://|/\*)\s*eslint-disable(?:-next-line|-line)?\b(.*)$`)
	biomeIgnoreRE   = regexp.MustCompile(`(?://|/\*)\s*biome-ignore\b(.*)$`)
	goNolintRE      = regexp.MustCompile(`//\s*nolint(?::[^\s]+)?(.*)$`)
	pyNoqaRE        = regexp.MustCompile(`#\s*noqa(?::[^\s#]+)?(.*)$`)
)

func checkDiffGuards(diffFiles []contract.DiffFile, idx *repoIndex) []contract.Finding {
	cfg := idx.cfg
	var findings []contract.Finding

	for _, df := range diffFiles {
		if cfg.protectedPaths.Level != contract.SeverityOff && len(cfg.protectedPaths.Paths) > 0 {
			if matchesAnyGlob(cfg.protectedPaths.Paths, df.Path) {
				findings = append(findings, contract.Finding{
					Path:     df.Path,
					Rule:     "protected-path-modified",
					Severity: cfg.protectedPaths.Level,
					Message:  fmt.Sprintf("protected file modified in diff: %s", df.Path),
					Hint:     "Do not modify protected guardrail or CI configuration files unless explicitly authorized.",
				})
			}
		}

		if cfg.noWeakenedGuards.Level == contract.SeverityOff || idx.isIgnored(df.Path, false) {
			continue
		}
		for _, added := range df.AddedLines {
			if testSkipRE.MatchString(added.Text) {
				findings = append(findings, contract.Finding{
					Path:     df.Path,
					Line:     added.Line,
					Rule:     "weakened-guard-skip",
					Severity: cfg.noWeakenedGuards.Level,
					Message:  "newly added test skip detected in diff",
					Hint:     "Fix the underlying failure instead of skipping the test.",
				})
				continue
			}

			if isUnexplainedSuppression(added.Text) {
				findings = append(findings, contract.Finding{
					Path:     df.Path,
					Line:     added.Line,
					Rule:     "weakened-guard-suppression",
					Severity: cfg.noWeakenedGuards.Level,
					Message:  "newly added lint/type suppression without explanation reason",
					Hint:     "Fix the lint/type error, or add a clear inline reason explaining why suppression is required.",
				})
			}
		}
	}

	return findings
}

func isUnexplainedSuppression(line string) bool {
	if m := tsIgnoreRE.FindStringSubmatch(line); m != nil {
		return strings.TrimSpace(strings.TrimLeft(strings.TrimSpace(m[1]), ":-")) == ""
	}
	if m := eslintDisableRE.FindStringSubmatch(line); m != nil {
		rest := strings.TrimSuffix(strings.TrimSpace(m[1]), "*/")
		if idx := strings.Index(rest, "--"); idx >= 0 {
			return strings.TrimSpace(rest[idx+2:]) == ""
		}
		return true
	}
	if m := biomeIgnoreRE.FindStringSubmatch(line); m != nil {
		rest := strings.TrimSuffix(strings.TrimSpace(m[1]), "*/")
		if idx := strings.Index(rest, ":"); idx >= 0 {
			return strings.TrimSpace(rest[idx+1:]) == ""
		}
		return true
	}
	if m := goNolintRE.FindStringSubmatch(line); m != nil {
		rest := strings.TrimSpace(m[1])
		rest = strings.TrimPrefix(rest, "//")
		return strings.TrimSpace(rest) == ""
	}
	if m := pyNoqaRE.FindStringSubmatch(line); m != nil {
		rest := strings.TrimSpace(m[1])
		if idx := strings.Index(rest, "#"); idx >= 0 {
			return strings.TrimSpace(rest[idx+1:]) == ""
		}
		return true
	}
	return false
}
