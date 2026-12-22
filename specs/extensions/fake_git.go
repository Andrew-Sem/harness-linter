package extensions

import (
	"errors"

	"github.com/Andrew-Sem/harness-linter/specs/contract"
)

type FakeGit struct {
	Files []contract.DiffFile
	Err   error
}

func (g *FakeGit) Diff(base string, staged bool) ([]contract.DiffFile, error) {
	if g == nil {
		return nil, errors.New("git not configured")
	}
	if g.Err != nil {
		return nil, g.Err
	}
	out := make([]contract.DiffFile, len(g.Files))
	copy(out, g.Files)
	return out, nil
}
