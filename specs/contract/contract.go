package contract

import "io/fs"

const (
	ExitOK       = 0
	ExitFindings = 1
	ExitError    = 2
)

type Severity string

const (
	SeverityOff   Severity = "off"
	SeverityWarn  Severity = "warn"
	SeverityError Severity = "error"
)

type Finding struct {
	Path     string   `json:"path"`
	Line     int      `json:"line,omitempty"`
	Rule     string   `json:"rule"`
	Severity Severity `json:"severity"`
	Message  string   `json:"message"`
	Hint     string   `json:"hint,omitempty"`
}

type AppliedFix struct {
	Path    string `json:"path"`
	Rule    string `json:"rule"`
	Message string `json:"message"`
}

type LintResult struct {
	Findings []Finding `json:"findings"`
}

type FixResult struct {
	Applied   []AppliedFix `json:"applied"`
	Remaining []Finding    `json:"remaining"`
}

type Entry struct {
	Path            string
	Name            string
	IsDir           bool
	IsRegular       bool
	IsSymlink       bool
	IsBrokenSymlink bool
	EscapesRoot     bool
	Size            int64
}

type WorkspaceFS interface {
	ReadDir(rel string) ([]Entry, error)
	ReadFile(rel string) ([]byte, error)
	Open(rel string) (fs.File, error)
	Stat(rel string) (Entry, bool, error)
	Lstat(rel string) (Entry, bool, error)
	WriteFile(rel string, data []byte, perm fs.FileMode) error
}

type Options struct {
	ConfigPath string
}

type Dependencies struct {
	FS WorkspaceFS
}

type Engine interface {
	Lint(deps Dependencies, opts Options) (LintResult, error)
	Fix(deps Dependencies, opts Options) (FixResult, error)
}
