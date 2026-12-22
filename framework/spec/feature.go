package spec

import (
	"flag"
	"fmt"
	"os"
	"regexp"
	"slices"
	"strings"
	"sync"
	"testing"
)

type Problem interface {
	String() string
}

type textProblem string

func (p textProblem) String() string {
	return string(p)
}

func Problemf(format string, args ...any) Problem {
	return textProblem(fmt.Sprintf(format, args...))
}

type Custom interface {
	Covered() []string
	Run() []Problem
}

type Feature struct {
	mu       sync.Mutex
	t        *testing.T
	contract string
	clauses  clauses
	covered  []string
	failed   []string
}

type group struct {
	id, title string
}

type clauses struct {
	groups []group
	leaves []string
}

var clausePattern = regexp.MustCompile(`^(#+ )?([A-Z]+-[0-9]+(?:\.[0-9]+)*)\. (.*)$`)

func NewFeature(t *testing.T, contract string) *Feature {
	t.Helper()
	text, err := os.ReadFile(contract)
	if err != nil {
		t.Fatalf("cannot read contract: %v", err)
	}
	c, problems := parseClauses(string(text))
	for _, p := range problems {
		t.Errorf("contract %s: %s", contract, p)
	}
	f := &Feature{t: t, contract: contract, clauses: c}
	t.Cleanup(func() {
		f.mu.Lock()
		defer f.mu.Unlock()
		if filteredRun() {
			t.Logf("selected coverage: %v", linked(f.clauses.leaves, f.covered))
			t.Logf("failing: %v", linked(f.clauses.leaves, f.failed))
			return
		}
		for _, line := range groupReport(f.clauses, f.covered) {
			t.Log(line)
		}
		uncov := uncovered(f.clauses.leaves, f.covered)
		t.Logf("uncovered: %v", uncov)
		t.Logf("failing: %v", linked(f.clauses.leaves, f.failed))
		if len(uncov) > 0 {
			t.Errorf("contract %s has uncovered clauses: %v", contract, uncov)
		}
	})
	return f
}

func parseClauses(text string) (clauses, []string) {
	var c clauses
	var problems []string
	var area, requirement string
	seen := map[string]bool{}
	inFence := false
	for _, rawLine := range strings.Split(text, "\n") {
		line := strings.TrimRight(rawLine, "\r")
		if strings.HasPrefix(strings.TrimSpace(line), "```") {
			inFence = !inFence
			continue
		}
		if inFence {
			continue
		}
		m := clausePattern.FindStringSubmatch(line)
		if m == nil {
			continue
		}
		heading, id, rest := m[1] != "", m[2], strings.TrimSpace(m[3])
		if seen[id] {
			problems = append(problems, fmt.Sprintf("%s appears twice", id))
			continue
		}
		seen[id] = true
		switch levels := strings.Count(id, ".") + 1; {
		case heading && levels == 1:
			area, requirement = id, ""
			c.groups = append(c.groups, group{id: id, title: rest})
		case heading && levels == 2:
			if !strings.HasPrefix(id, area+".") {
				problems = append(problems, fmt.Sprintf("%s is not under heading %s", id, parentOf(id)))
			}
			requirement = id
			c.groups = append(c.groups, group{id: id, title: rest})
		case !heading && levels == 3:
			if requirement == "" || !strings.HasPrefix(id, requirement+".") {
				problems = append(problems, fmt.Sprintf("%s is not under heading %s", id, parentOf(id)))
			}
			c.leaves = append(c.leaves, id)
		default:
			problems = append(problems, fmt.Sprintf("%s must be a heading with one or two levels or a clause with three levels", id))
		}
	}
	for _, g := range c.groups {
		if len(leavesUnder(c.leaves, g.id)) == 0 {
			problems = append(problems, fmt.Sprintf("%s has no clauses", g.id))
		}
	}
	return c, problems
}

func parentOf(id string) string {
	return id[:strings.LastIndex(id, ".")]
}

func leavesUnder(leaves []string, groupID string) []string {
	var under []string
	for _, id := range leaves {
		if strings.HasPrefix(id, groupID+".") {
			under = append(under, id)
		}
	}
	return under
}

func groupReport(c clauses, covered []string) []string {
	var lines []string
	for _, g := range c.groups {
		under := leavesUnder(c.leaves, g.id)
		linkedCount := len(under) - len(uncovered(under, covered))
		status := "partial"
		switch linkedCount {
		case 0:
			status = "none"
		case len(under):
			status = "complete"
		}
		lines = append(lines, fmt.Sprintf("%s %s: %s, %d of %d", g.id, g.title, status, linkedCount, len(under)))
	}
	return lines
}

func linked(clauses, ids []string) []string {
	var in []string
	for _, id := range clauses {
		if slices.Contains(ids, id) {
			in = append(in, id)
		}
	}
	return in
}

func uncovered(clauses, covered []string) []string {
	var rest []string
	for _, id := range clauses {
		if !slices.Contains(covered, id) {
			rest = append(rest, id)
		}
	}
	return rest
}

func (f *Feature) Run(name string, describe func() Custom) {
	f.t.Helper()
	f.t.Run(name, func(t *testing.T) {
		t.Helper()
		f.check(t, describe)
	})
}

func (f *Feature) RunParallel(name string, describe func() Custom) {
	f.t.Helper()
	f.t.Run(name, func(t *testing.T) {
		t.Helper()
		t.Parallel()
		f.check(t, describe)
	})
}

func (f *Feature) check(t *testing.T, describe func() Custom) {
	t.Helper()
	c := describe()
	covers := c.Covered()
	for _, id := range covers {
		switch {
		case slices.Contains(f.clauses.leaves, id):
		case slices.ContainsFunc(f.clauses.groups, func(g group) bool { return g.id == id }):
			t.Errorf("%s is a heading in contract %s; cover its clauses instead", id, f.contract)
		default:
			t.Errorf("clause %s is not in contract %s", id, f.contract)
		}
	}
	f.mu.Lock()
	f.covered = append(f.covered, covers...)
	f.mu.Unlock()
	problems := c.Run()
	if len(problems) > 0 {
		f.mu.Lock()
		f.failed = append(f.failed, covers...)
		f.mu.Unlock()
	}
	for _, problem := range problems {
		t.Errorf("%s", problem)
	}
}

func filteredRun() bool {
	run := flag.Lookup("test.run")
	return run != nil && run.Value.String() != ""
}
