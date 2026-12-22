//go:build ignore

package main

import (
	"bytes"
	"flag"
	"fmt"
	"go/ast"
	"go/parser"
	"go/printer"
	"go/token"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"sync"
)

type mutant struct {
	id       int
	relFile  string
	line     int
	desc     string
	mutated  []byte
	original []byte
}

func main() {
	workers := flag.Int("workers", min(runtime.NumCPU(), 8), "parallel workers")
	fileFilter := flag.String("file", "", "optional substring filter on file name")
	flag.Parse()

	root, err := os.Getwd()
	if err != nil {
		fatalf("getwd: %v", err)
	}

	mutants, err := collectMutants(root, *fileFilter)
	if err != nil {
		fatalf("collect mutants: %v", err)
	}
	fmt.Printf("collected %d mutants across internal/harnesslint (running with %d workers)\n", len(mutants), *workers)

	workDirs := make([]string, *workers)
	for i := 0; i < *workers; i++ {
		dir, err := os.MkdirTemp("", "harnesslint-mutate-*")
		if err != nil {
			fatalf("mkdirtemp: %v", err)
		}
		defer os.RemoveAll(dir)
		if err := copyRepo(root, dir); err != nil {
			fatalf("copy repo: %v", err)
		}
		workDirs[i] = dir
	}

	type result struct {
		m        mutant
		killed   bool
		compiled bool
	}

	jobs := make(chan mutant)
	results := make(chan result, len(mutants))
	var wg sync.WaitGroup

	for i := 0; i < *workers; i++ {
		wg.Add(1)
		go func(dir string) {
			defer wg.Done()
			for m := range jobs {
				target := filepath.Join(dir, m.relFile)
				if err := os.WriteFile(target, m.mutated, 0o644); err != nil {
					results <- result{m: m, killed: false, compiled: false}
					continue
				}
				cmd := exec.Command("go", "test", "-failfast", "-count=1", "-timeout", "3s", "-run", "TestDiscovery|TestPairing|TestLinks|TestGuards|TestDiffGuards", "./specs")
				cmd.Dir = dir
				out, err := cmd.CombinedOutput()
				_ = os.WriteFile(target, m.original, 0o644)

				if err == nil {
					results <- result{m: m, killed: false, compiled: true}
					continue
				}
				s := string(out)
				if strings.Contains(s, "[build failed]") {
					results <- result{m: m, killed: true, compiled: false}
					continue
				}
				results <- result{m: m, killed: true, compiled: true}
			}
		}(workDirs[i])
	}

	go func() {
		for _, m := range mutants {
			jobs <- m
		}
		close(jobs)
	}()

	go func() {
		wg.Wait()
		close(results)
	}()

	var killed, survived, uncompiled int
	var survivors []mutant
	for r := range results {
		if !r.compiled {
			uncompiled++
			continue
		}
		if r.killed {
			killed++
		} else {
			survived++
			survivors = append(survivors, r.m)
		}
	}

	sort.Slice(survivors, func(i, j int) bool {
		if survivors[i].relFile != survivors[j].relFile {
			return survivors[i].relFile < survivors[j].relFile
		}
		if survivors[i].line != survivors[j].line {
			return survivors[i].line < survivors[j].line
		}
		return survivors[i].desc < survivors[j].desc
	})

	tested := killed + survived
	score := 0.0
	if tested > 0 {
		score = float64(killed) * 100 / float64(tested)
	}
	fmt.Printf("mutation result: %d killed, %d survived (%d skipped/uncompiled), score: %.1f%%\n", killed, survived, uncompiled, score)
	for _, s := range survivors {
		fmt.Printf("SURVIVED %s:%d: %s\n", s.relFile, s.line, s.desc)
	}
}

func collectMutants(root, fileFilter string) ([]mutant, error) {
	dir := filepath.Join(root, "internal", "harnesslint")
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}

	var mutants []mutant
	nextID := 1

	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".go") || strings.HasSuffix(e.Name(), "_test.go") {
			continue
		}
		if e.Name() == "os_adapter.go" {
			continue
		}
		if fileFilter != "" && !strings.Contains(e.Name(), fileFilter) {
			continue
		}
		rel := filepath.Join("internal", "harnesslint", e.Name())
		full := filepath.Join(root, rel)
		origBytes, err := os.ReadFile(full)
		if err != nil {
			return nil, err
		}

		fset := token.NewFileSet()
		fileAst, err := parser.ParseFile(fset, full, origBytes, parser.ParseComments)
		if err != nil {
			return nil, err
		}

		ast.Inspect(fileAst, func(n ast.Node) bool {
			switch node := n.(type) {
			case *ast.BinaryExpr:
				origOp := node.Op
				var newOp token.Token
				switch origOp {
				case token.EQL:
					newOp = token.NEQ
				case token.NEQ:
					newOp = token.EQL
				case token.LAND:
					newOp = token.LOR
				case token.LOR:
					newOp = token.LAND
				case token.LSS:
					newOp = token.LEQ
				case token.LEQ:
					newOp = token.LSS
				case token.GTR:
					newOp = token.GEQ
				case token.GEQ:
					newOp = token.GTR
				default:
					return true
				}
				node.Op = newOp
				var buf bytes.Buffer
				if err := printer.Fprint(&buf, fset, fileAst); err == nil {
					mutants = append(mutants, mutant{
						id:       nextID,
						relFile:  rel,
						line:     fset.Position(node.OpPos).Line,
						desc:     fmt.Sprintf("%s -> %s", origOp, newOp),
						mutated:  buf.Bytes(),
						original: origBytes,
					})
					nextID++
				}
				node.Op = origOp
			}
			return true
		})
	}
	return mutants, nil
}

func copyRepo(src, dst string) error {
	for _, item := range []string{"go.mod", "framework", "internal", "specs"} {
		srcPath := filepath.Join(src, item)
		dstPath := filepath.Join(dst, item)
		info, err := os.Stat(srcPath)
		if err != nil {
			return err
		}
		if !info.IsDir() {
			data, err := os.ReadFile(srcPath)
			if err != nil {
				return err
			}
			if err := os.WriteFile(dstPath, data, 0o644); err != nil {
				return err
			}
			continue
		}
		err = filepath.WalkDir(srcPath, func(p string, d fs.DirEntry, walkErr error) error {
			if walkErr != nil {
				return walkErr
			}
			rel, err := filepath.Rel(srcPath, p)
			if err != nil {
				return err
			}
			target := filepath.Join(dstPath, rel)
			if d.IsDir() {
				return os.MkdirAll(target, 0o755)
			}
			data, err := os.ReadFile(p)
			if err != nil {
				return err
			}
			return os.WriteFile(target, data, 0o644)
		})
		if err != nil {
			return err
		}
	}
	return nil
}

func fatalf(format string, args ...any) {
	fmt.Fprintf(os.Stderr, format+"\n", args...)
	os.Exit(1)
}
