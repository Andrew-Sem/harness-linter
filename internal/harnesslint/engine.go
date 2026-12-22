package harnesslint

import (
	"fmt"
	"sort"

	"github.com/Andrew-Sem/harness-linter/specs/contract"
)

type Engine struct{}

func NewEngine() *Engine {
	return &Engine{}
}

func (e *Engine) Lint(deps contract.Dependencies, opts contract.Options) (contract.LintResult, error) {
	if deps.FS == nil {
		return contract.LintResult{}, fmt.Errorf("workspace filesystem is required")
	}

	cfg, err := loadConfig(deps.FS, opts.ConfigPath)
	if err != nil {
		return contract.LintResult{}, err
	}

	diffMode := opts.Changed || opts.Staged || opts.Base != ""
	var diffFiles []contract.DiffFile
	var diffPathSet map[string]bool
	if diffMode {
		if deps.Git == nil {
			return contract.LintResult{}, fmt.Errorf("git provider is required in diff mode")
		}
		diffFiles, err = deps.Git.Diff(opts.Base, opts.Staged)
		if err != nil {
			return contract.LintResult{}, err
		}
		diffPathSet = make(map[string]bool, len(diffFiles))
		for _, df := range diffFiles {
			diffPathSet[cleanRelPath(df.Path)] = true
		}
	}

	idx, err := buildRepoIndex(deps.FS, cfg)
	if err != nil {
		return contract.LintResult{}, err
	}

	var findings []contract.Finding

	pairingFindings, err := checkPairingAndNested(deps.FS, idx)
	if err != nil {
		return contract.LintResult{}, err
	}
	findings = append(findings, pairingFindings...)

	linkFindings, err := checkLinksAndIncludes(deps.FS, idx)
	if err != nil {
		return contract.LintResult{}, err
	}
	findings = append(findings, linkFindings...)

	guardFindings, err := checkGuards(deps.FS, idx)
	if err != nil {
		return contract.LintResult{}, err
	}
	findings = append(findings, guardFindings...)

	if diffMode {
		filtered := findings[:0]
		for _, f := range findings {
			if diffPathSet[cleanRelPath(f.Path)] {
				filtered = append(filtered, f)
			}
		}
		findings = filtered
		findings = append(findings, checkDiffGuards(diffFiles, idx)...)
	}

	sortFindings(findings)
	if findings == nil {
		findings = []contract.Finding{}
	}
	return contract.LintResult{Findings: findings}, nil
}

func (e *Engine) Fix(deps contract.Dependencies, opts contract.Options) (contract.FixResult, error) {
	if deps.FS == nil {
		return contract.FixResult{}, fmt.Errorf("workspace filesystem is required")
	}

	cfg, err := loadConfig(deps.FS, opts.ConfigPath)
	if err != nil {
		return contract.FixResult{}, err
	}

	idx, err := buildRepoIndex(deps.FS, cfg)
	if err != nil {
		return contract.FixResult{}, err
	}

	applied, err := applyPairingFixes(deps.FS, idx)
	if err != nil {
		return contract.FixResult{}, err
	}

	sort.Slice(applied, func(i, j int) bool {
		if applied[i].Path != applied[j].Path {
			return applied[i].Path < applied[j].Path
		}
		if applied[i].Rule != applied[j].Rule {
			return applied[i].Rule < applied[j].Rule
		}
		return applied[i].Message < applied[j].Message
	})
	if applied == nil {
		applied = []contract.AppliedFix{}
	}

	lintRes, err := e.Lint(deps, opts)
	if err != nil {
		return contract.FixResult{}, err
	}

	return contract.FixResult{
		Applied:   applied,
		Remaining: lintRes.Findings,
	}, nil
}

func sortFindings(findings []contract.Finding) {
	sort.Slice(findings, func(i, j int) bool {
		if findings[i].Path != findings[j].Path {
			return findings[i].Path < findings[j].Path
		}
		if findings[i].Line != findings[j].Line {
			return findings[i].Line < findings[j].Line
		}
		if findings[i].Rule != findings[j].Rule {
			return findings[i].Rule < findings[j].Rule
		}
		return findings[i].Message < findings[j].Message
	})
}

func HasErrors(findings []contract.Finding) bool {
	for _, f := range findings {
		if f.Severity == contract.SeverityError {
			return true
		}
	}
	return false
}
