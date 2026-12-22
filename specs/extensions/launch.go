package extensions

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sync"
)

type Binaries struct {
	Lint string
	Fix  string
}

var (
	buildOnce sync.Once
	builtBins Binaries
	buildErr  error
)

func BuildBinaries() (Binaries, error) {
	buildOnce.Do(func() {
		_, filename, _, ok := runtime.Caller(0)
		if !ok {
			buildErr = os.ErrInvalid
			return
		}
		repoRoot := filepath.Clean(filepath.Join(filepath.Dir(filename), "..", ".."))
		dir, err := os.MkdirTemp("", "harnesslint-spec-bins-*")
		if err != nil {
			buildErr = err
			return
		}
		ext := ""
		if runtime.GOOS == "windows" {
			ext = ".exe"
		}
		lintBin := filepath.Join(dir, "harnesslint"+ext)
		fixBin := filepath.Join(dir, "harnessfix"+ext)

		for _, item := range []struct {
			out string
			pkg string
		}{
			{lintBin, "./cmd/harnesslint"},
			{fixBin, "./cmd/harnessfix"},
		} {
			cmd := exec.Command("go", "build", "-o", item.out, item.pkg)
			cmd.Dir = repoRoot
			if out, err := cmd.CombinedOutput(); err != nil {
				buildErr = &buildFailure{pkg: item.pkg, err: err, out: string(out)}
				return
			}
		}
		builtBins = Binaries{Lint: lintBin, Fix: fixBin}
	})
	return builtBins, buildErr
}

type buildFailure struct {
	pkg string
	err error
	out string
}

func (e *buildFailure) Error() string {
	return "go build " + e.pkg + ": " + e.err.Error() + "\n" + e.out
}

type RunOutput struct {
	ExitCode int
	Stdout   string
	Stderr   string
}

func RunCommand(bin string, dir string, args ...string) (RunOutput, error) {
	cmd := exec.Command(bin, args...)
	cmd.Dir = dir
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	err := cmd.Run()
	exitCode := 0
	if err != nil {
		if exitErr, ok := err.(*exec.ExitError); ok {
			exitCode = exitErr.ExitCode()
		} else {
			return RunOutput{}, err
		}
	}
	return RunOutput{
		ExitCode: exitCode,
		Stdout:   stdout.String(),
		Stderr:   stderr.String(),
	}, nil
}
