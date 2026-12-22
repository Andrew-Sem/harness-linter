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
	IsSymlink       bool
	IsBrokenSymlink bool
	Executable      bool
	Size            int64
}

type WorkspaceFS interface {
	ReadDir(rel string) ([]Entry, error)
	ReadFile(rel string) ([]byte, error)
	Stat(rel string) (Entry, bool, error)
	Lstat(rel string) (Entry, bool, error)
	WriteFile(rel string, data []byte, perm fs.FileMode) error
}

type DiffLine struct {
	Line int
	Text string
}

type DiffFile struct {
	Path       string
	Status     string
	AddedLines []DiffLine
}

type Git interface {
	Diff(base string, staged bool) ([]DiffFile, error)
}

type Options struct {
	ConfigPath string
	Changed    bool
	Staged     bool
	Base       string
}

type Dependencies struct {
	FS  WorkspaceFS
	Git Git
}

type Engine interface {
	Lint(deps Dependencies, opts Options) (LintResult, error)
	Fix(deps Dependencies, opts Options) (FixResult, error)
}
