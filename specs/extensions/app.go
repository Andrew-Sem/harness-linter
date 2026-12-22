package extensions

import (
	"github.com/Andrew-Sem/harness-linter/internal/harnesslint"
	"github.com/Andrew-Sem/harness-linter/specs/contract"
)

func NewEngine() contract.Engine {
	return harnesslint.NewEngine()
}
