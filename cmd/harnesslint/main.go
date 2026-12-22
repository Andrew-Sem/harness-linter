package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/Andrew-Sem/harness-linter/internal/harnesslint"
	"github.com/Andrew-Sem/harness-linter/specs/contract"
)

var version = "0.2.0"

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

func run(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("harnesslint", flag.ContinueOnError)
	fs.SetOutput(io.Discard)

	var (
		showHelp    bool
		showVersion bool
		format      string
		configPath  string
		changed     bool
		staged      bool
		base        string
	)

	fs.BoolVar(&showHelp, "help", false, "show help")
	fs.BoolVar(&showHelp, "h", false, "show help")
	fs.BoolVar(&showVersion, "version", false, "show version")
	fs.BoolVar(&showVersion, "v", false, "show version")
	fs.StringVar(&format, "format", "text", "output format: text or json")
	fs.StringVar(&configPath, "config", "", "path to config file relative to root")
	fs.BoolVar(&changed, "changed", false, "lint only files changed relative to HEAD")
	fs.BoolVar(&staged, "staged", false, "lint only staged files")
	fs.StringVar(&base, "base", "", "lint only files changed relative to base git ref")

	if err := fs.Parse(args); err != nil {
		fmt.Fprintf(stderr, "harnesslint: %v\n", err)
		return contract.ExitError
	}

	if showHelp {
		fmt.Fprintln(stdout, "usage: harnesslint [flags] [root]")
		fmt.Fprintln(stdout, "flags:")
		fmt.Fprintln(stdout, "  --format text|json   output format (default text)")
		fmt.Fprintln(stdout, "  --config <path>      config file path relative to root")
		fmt.Fprintln(stdout, "  --changed            lint only files changed vs HEAD")
		fmt.Fprintln(stdout, "  --staged             lint only staged files")
		fmt.Fprintln(stdout, "  --base <ref>         lint only files changed vs git ref")
		fmt.Fprintln(stdout, "  --version            print version")
		fmt.Fprintln(stdout, "  --help               print usage")
		return contract.ExitOK
	}

	if showVersion {
		fmt.Fprintf(stdout, "harnesslint %s\n", version)
		return contract.ExitOK
	}

	format = strings.ToLower(strings.TrimSpace(format))
	if format != "text" && format != "json" {
		fmt.Fprintf(stderr, "harnesslint: invalid format %q (expected text or json)\n", format)
		return contract.ExitError
	}

	pos := fs.Args()
	if len(pos) > 1 {
		fmt.Fprintln(stderr, "usage: harnesslint [flags] [root]")
		return contract.ExitError
	}
	root := "."
	if len(pos) == 1 {
		root = pos[0]
	}

	ws, err := harnesslint.NewOSWorkspaceFS(root)
	if err != nil {
		fmt.Fprintf(stderr, "harnesslint: %v\n", err)
		return contract.ExitError
	}

	engine := harnesslint.NewEngine()
	result, err := engine.Lint(
		contract.Dependencies{
			FS:  ws,
			Git: harnesslint.NewOSGit(ws.Root()),
		},
		contract.Options{
			ConfigPath: configPath,
			Changed:    changed,
			Staged:     staged,
			Base:       base,
		},
	)
	if err != nil {
		fmt.Fprintf(stderr, "harnesslint: %v\n", err)
		return contract.ExitError
	}

	if format == "json" {
		enc := json.NewEncoder(stdout)
		enc.SetIndent("", "  ")
		if err := enc.Encode(result); err != nil {
			fmt.Fprintf(stderr, "harnesslint: %v\n", err)
			return contract.ExitError
		}
	} else {
		for _, f := range result.Findings {
			loc := f.Path
			if f.Line > 0 {
				loc = fmt.Sprintf("%s:%d", f.Path, f.Line)
			}
			fmt.Fprintf(stdout, "%s: [%s] (%s) %s\n", loc, f.Rule, f.Severity, f.Message)
			if f.Hint != "" {
				fmt.Fprintf(stdout, "  hint: %s\n", f.Hint)
			}
		}
	}

	if harnesslint.HasErrors(result.Findings) {
		return contract.ExitFindings
	}
	return contract.ExitOK
}
