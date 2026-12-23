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
	fs := flag.NewFlagSet("harnessfix", flag.ContinueOnError)
	fs.SetOutput(io.Discard)

	var (
		showHelp    bool
		showVersion bool
		format      string
		configPath  string
	)

	fs.BoolVar(&showHelp, "help", false, "show help")
	fs.BoolVar(&showHelp, "h", false, "show help")
	fs.BoolVar(&showVersion, "version", false, "show version")
	fs.BoolVar(&showVersion, "v", false, "show version")
	fs.StringVar(&format, "format", "text", "output format: text or json")
	fs.StringVar(&configPath, "config", "", "path to config file relative to root")

	if err := fs.Parse(args); err != nil {
		fmt.Fprintf(stderr, "harnessfix: %v\n", err)
		return contract.ExitError
	}

	if showHelp {
		if _, err := fmt.Fprintln(stdout, "usage: harnessfix [flags] [root]\nflags:\n  --format text|json   output format (default text)\n  --config <path>      config file path relative to root\n  --version            print version\n  --help               print usage"); err != nil {
			fmt.Fprintf(stderr, "harnessfix: %v\n", err)
			return contract.ExitError
		}
		return contract.ExitOK
	}

	if showVersion {
		if _, err := fmt.Fprintf(stdout, "harnessfix %s\n", version); err != nil {
			fmt.Fprintf(stderr, "harnessfix: %v\n", err)
			return contract.ExitError
		}
		return contract.ExitOK
	}

	format = strings.ToLower(strings.TrimSpace(format))
	if format != "text" && format != "json" {
		fmt.Fprintf(stderr, "harnessfix: invalid format %q (expected text or json)\n", format)
		return contract.ExitError
	}

	pos := fs.Args()
	if len(pos) > 1 {
		fmt.Fprintln(stderr, "usage: harnessfix [flags] [root]")
		return contract.ExitError
	}
	root := "."
	if len(pos) == 1 {
		root = pos[0]
	}

	ws, err := harnesslint.NewOSWorkspaceFS(root)
	if err != nil {
		fmt.Fprintf(stderr, "harnessfix: %v\n", err)
		return contract.ExitError
	}

	engine := harnesslint.NewEngine()
	result, err := engine.Fix(
		contract.Dependencies{FS: ws},
		contract.Options{ConfigPath: configPath},
	)
	if err != nil {
		fmt.Fprintf(stderr, "harnessfix: %v\n", err)
		return contract.ExitError
	}

	if format == "json" {
		enc := json.NewEncoder(stdout)
		enc.SetIndent("", "  ")
		if err := enc.Encode(result); err != nil {
			fmt.Fprintf(stderr, "harnessfix: %v\n", err)
			return contract.ExitError
		}
	} else {
		for _, fix := range result.Applied {
			if _, err := fmt.Fprintf(stdout, "fixed %s: [%s] %s\n", fix.Path, fix.Rule, fix.Message); err != nil {
				fmt.Fprintf(stderr, "harnessfix: %v\n", err)
				return contract.ExitError
			}
		}
		for _, f := range result.Remaining {
			loc := f.Path
			if f.Line > 0 {
				loc = fmt.Sprintf("%s:%d", f.Path, f.Line)
			}
			if _, err := fmt.Fprintf(stdout, "%s: [%s] (%s) %s\n", loc, f.Rule, f.Severity, f.Message); err != nil {
				fmt.Fprintf(stderr, "harnessfix: %v\n", err)
				return contract.ExitError
			}
			if f.Hint != "" {
				if _, err := fmt.Fprintf(stdout, "  hint: %s\n", f.Hint); err != nil {
					fmt.Fprintf(stderr, "harnessfix: %v\n", err)
					return contract.ExitError
				}
			}
		}
	}

	if harnesslint.HasErrors(result.Remaining) {
		return contract.ExitFindings
	}
	return contract.ExitOK
}
