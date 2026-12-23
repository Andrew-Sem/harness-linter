package extensions

import (
	"fmt"
	"slices"
	"sort"
	"strings"

	"github.com/Andrew-Sem/harness-linter/framework/spec"
	"github.com/Andrew-Sem/harness-linter/specs/contract"
)

type ExpectedFinding struct {
	Path            string
	Rule            string
	Severity        contract.Severity
	MessageContains string
	HintContains    string
	Line            int
}

type Scenario struct {
	fs              *MemoryFS
	covers          []string
	opts            contract.Options
	mode            string
	expectErr       bool
	errContains     string
	expectFindings  []ExpectedFinding
	hasFindingsSpec bool
	expectWrites    map[string]string
	hasWritesSpec   bool
	expectApplied   []string
	hasAppliedSpec  bool
}

func NewScenario() *Scenario {
	return &Scenario{
		fs: NewMemoryFS(),
	}
}

func (s *Scenario) Covers(ids ...string) *Scenario {
	s.covers = append(s.covers, ids...)
	return s
}

func (s *Scenario) GivenFile(rel, content string) *Scenario {
	s.fs.SetFile(rel, content)
	return s
}

func (s *Scenario) GivenBytes(rel string, data []byte) *Scenario {
	s.fs.SetBytes(rel, data)
	return s
}

func (s *Scenario) GivenDir(rel string) *Scenario {
	s.fs.SetDir(rel)
	return s
}

func (s *Scenario) GivenBrokenSymlink(rel string) *Scenario {
	s.fs.SetBrokenSymlink(rel)
	return s
}

func (s *Scenario) GivenEscapingSymlink(rel, content string) *Scenario {
	s.fs.SetEscapingSymlink(rel, content)
	return s
}

func (s *Scenario) GivenSpecialFile(rel string) *Scenario {
	s.fs.SetSpecialFile(rel)
	return s
}

func (s *Scenario) GivenUnreadableFile(rel string) *Scenario {
	s.fs.SetUnreadableFile(rel)
	return s
}

func (s *Scenario) GivenConfig(jsonContent string) *Scenario {
	s.fs.SetFile("harnesslint.json", jsonContent)
	return s
}

func (s *Scenario) WithOptions(opts contract.Options) *Scenario {
	s.opts = opts
	return s
}

func (s *Scenario) WhenLint() *Scenario {
	s.mode = "lint"
	return s
}

func (s *Scenario) WhenFix() *Scenario {
	s.mode = "fix"
	return s
}

func (s *Scenario) Then(string) *Scenario {
	return s
}

func (s *Scenario) ExpectError(contains string) *Scenario {
	s.expectErr = true
	s.errContains = contains
	return s
}

func (s *Scenario) ExpectFindings(want ...ExpectedFinding) *Scenario {
	s.hasFindingsSpec = true
	s.expectFindings = want
	return s
}

func (s *Scenario) ExpectWrites(writes map[string]string) *Scenario {
	s.hasWritesSpec = true
	if writes == nil {
		s.expectWrites = map[string]string{}
	} else {
		s.expectWrites = writes
	}
	return s
}

func (s *Scenario) ExpectAppliedRules(rules ...string) *Scenario {
	s.hasAppliedSpec = true
	s.expectApplied = rules
	return s
}

func (s *Scenario) Covered() []string {
	return s.covers
}

func (s *Scenario) Run() []spec.Problem {
	engine := NewEngine()
	deps := contract.Dependencies{FS: s.fs}

	var findings []contract.Finding
	var applied []contract.AppliedFix
	var err error

	switch s.mode {
	case "lint":
		res, runErr := engine.Lint(deps, s.opts)
		findings = res.Findings
		err = runErr
	case "fix":
		res, runErr := engine.Fix(deps, s.opts)
		applied = res.Applied
		findings = res.Remaining
		err = runErr
	default:
		return []spec.Problem{spec.Problemf("scenario must call WhenLint or WhenFix")}
	}

	if s.expectErr {
		if err == nil {
			return []spec.Problem{spec.Problemf("expected error containing %q, got nil (findings: %+v)", s.errContains, findings)}
		}
		if s.errContains != "" && !strings.Contains(err.Error(), s.errContains) {
			return []spec.Problem{spec.Problemf("expected error containing %q, got %q", s.errContains, err.Error())}
		}
		return nil
	}

	if err != nil {
		return []spec.Problem{spec.Problemf("unexpected error: %v", err)}
	}

	var problems []spec.Problem

	if s.hasFindingsSpec {
		if len(findings) != len(s.expectFindings) {
			problems = append(problems, spec.Problemf("expected %d findings, got %d:\nwant: %+v\ngot:  %+v", len(s.expectFindings), len(findings), s.expectFindings, findings))
		} else {
			used := make([]bool, len(findings))
			for _, want := range s.expectFindings {
				matched := false
				for i, got := range findings {
					if used[i] {
						continue
					}
					if findingMatches(got, want) {
						used[i] = true
						matched = true
						break
					}
				}
				if !matched {
					problems = append(problems, spec.Problemf("missing expected finding %+v in %+v", want, findings))
				}
			}
		}
	}

	if s.hasWritesSpec {
		gotWrites := s.fs.Writes()
		if len(gotWrites) != len(s.expectWrites) {
			problems = append(problems, spec.Problemf("expected writes %v, got %v", sortedKeys(s.expectWrites), sortedKeys(gotWrites)))
		} else {
			for k, wantVal := range s.expectWrites {
				gotVal, ok := gotWrites[k]
				if !ok {
					problems = append(problems, spec.Problemf("expected write to %q, got %v", k, gotWrites))
				} else if gotVal != wantVal {
					problems = append(problems, spec.Problemf("write to %q: want %q got %q", k, wantVal, gotVal))
				}
			}
		}
	}

	if s.hasAppliedSpec {
		var gotRules []string
		for _, a := range applied {
			gotRules = append(gotRules, a.Rule)
		}
		sort.Strings(gotRules)
		wantRules := append([]string(nil), s.expectApplied...)
		sort.Strings(wantRules)
		if !slices.Equal(gotRules, wantRules) {
			problems = append(problems, spec.Problemf("expected applied rules %v, got %v", wantRules, gotRules))
		}
	}

	return problems
}

func findingMatches(got contract.Finding, want ExpectedFinding) bool {
	if want.Path != "" && got.Path != want.Path {
		return false
	}
	if want.Rule != "" && got.Rule != want.Rule {
		return false
	}
	if want.Severity != "" && got.Severity != want.Severity {
		return false
	}
	if want.Line > 0 && got.Line != want.Line {
		return false
	}
	if want.MessageContains != "" && !strings.Contains(got.Message, want.MessageContains) {
		return false
	}
	if want.HintContains != "" && !strings.Contains(got.Hint, want.HintContains) {
		return false
	}
	return true
}

func sortedKeys(m map[string]string) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, fmt.Sprintf("%s", k))
	}
	sort.Strings(keys)
	return keys
}
