package spec

import (
	"slices"
	"testing"
)

func TestParseClausesValidHierarchy(t *testing.T) {
	doc := `# Demo

### DEMO-1. Area

#### DEMO-1.1. Requirement

DEMO-1.1.1. First promise.

DEMO-1.1.2. Second promise.
`
	c, problems := parseClauses(doc)
	if len(problems) != 0 {
		t.Fatalf("unexpected problems: %v", problems)
	}
	wantLeaves := []string{"DEMO-1.1.1", "DEMO-1.1.2"}
	if !slices.Equal(c.leaves, wantLeaves) {
		t.Fatalf("got leaves %v want %v", c.leaves, wantLeaves)
	}
}

func TestParseClausesIgnoresFencedCode(t *testing.T) {
	doc := `### DEMO-1. Area

#### DEMO-1.1. Requirement

DEMO-1.1.1. Real promise.

` + "```md\nDEMO-1.1.1. Duplicate inside fence.\n```" + `
`
	c, problems := parseClauses(doc)
	if len(problems) != 0 {
		t.Fatalf("unexpected problems: %v", problems)
	}
	if len(c.leaves) != 1 {
		t.Fatalf("got %v", c.leaves)
	}
}

func TestParseClausesReportsDuplicatesAndOrphans(t *testing.T) {
	doc := `### DEMO-1. Area

#### DEMO-1.1. Requirement

DEMO-1.1.1. First.
DEMO-1.1.1. Duplicate.
DEMO-1.2.1. Wrong requirement.
`
	_, problems := parseClauses(doc)
	if len(problems) < 2 {
		t.Fatalf("expected at least 2 problems, got %v", problems)
	}
}
