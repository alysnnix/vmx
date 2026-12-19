//go:build ignore

package main

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

const (
	maxFileLines = 120
	maxFuncLines = 60
)

func main() {
	var violations []string
	err := filepath.WalkDir(".", func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if d.Name() == ".git" || d.Name() == "vendor" {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(path, ".go") {
			return nil
		}
		violations = append(violations, checkFile(path)...)
		return nil
	})
	if err != nil {
		fmt.Fprintf(os.Stderr, "quality-gate: walk error: %v\n", err)
		os.Exit(1)
	}
	if len(violations) > 0 {
		for _, v := range violations {
			fmt.Fprintln(os.Stderr, "FAIL:", v)
		}
		os.Exit(1)
	}
	fmt.Printf("OK: all Go files <= %d lines and all functions <= %d lines\n", maxFileLines, maxFuncLines)
}

func checkFile(path string) []string {
	var errs []string
	data, err := os.ReadFile(path)
	if err != nil {
		return []string{fmt.Sprintf("%s: read error: %v", path, err)}
	}
	lines := strings.Count(string(data), "\n")
	if len(data) > 0 && data[len(data)-1] != '\n' {
		lines++
	}
	if lines > maxFileLines {
		errs = append(errs, fmt.Sprintf("%s: %d lines (max %d)", path, lines, maxFileLines))
	}

	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, path, data, 0)
	if err != nil {
		return append(errs, fmt.Sprintf("%s: parse error: %v", path, err))
	}
	ast.Inspect(file, func(n ast.Node) bool {
		switch fn := n.(type) {
		case *ast.FuncDecl:
			if fn.Body == nil {
				return true
			}
			nLines := spanLines(fset, fn.Pos(), fn.End())
			if nLines > maxFuncLines {
				errs = append(errs, fmt.Sprintf("%s: func %s is %d lines (max %d)", path, fn.Name.Name, nLines, maxFuncLines))
			}
		case *ast.FuncLit:
			nLines := spanLines(fset, fn.Pos(), fn.End())
			if nLines > maxFuncLines {
				pos := fset.Position(fn.Pos())
				errs = append(errs, fmt.Sprintf("%s:%d: anonymous func is %d lines (max %d)", path, pos.Line, nLines, maxFuncLines))
			}
		}
		return true
	})
	return errs
}

func spanLines(fset *token.FileSet, start, end token.Pos) int {
	return fset.Position(end).Line - fset.Position(start).Line + 1
}
