package main

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strings"
)

var domainPkgs = map[string]bool{
	"internal/protocol": true, "internal/netns": true, "internal/cidata": true,
	"internal/provider": true, "internal/hooks": true, "internal/initwf": true, "internal/config": true,
}

func checkFile(path string) []string {
	data, err := os.ReadFile(path)
	if err != nil {
		return []string{fmt.Sprintf("%s: read error: %v", path, err)}
	}
	var errs []string
	if n := countLines(data); n > maxFileLines {
		errs = append(errs, fmt.Sprintf("%s: %d lines (max %d)", path, n, maxFileLines))
	}
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, path, data, 0)
	if err != nil {
		return append(errs, fmt.Sprintf("%s: parse error: %v", path, err))
	}
	errs = append(errs, checkImports(path, file)...)
	errs = append(errs, checkNoAny(path, fset, file)...)
	return append(errs, checkFuncs(path, fset, file)...)
}

func checkNoAny(path string, fset *token.FileSet, file *ast.File) []string {
	var errs []string
	ast.Inspect(file, func(n ast.Node) bool {
		switch x := n.(type) {
		case *ast.InterfaceType:
			if x.Methods == nil || len(x.Methods.List) == 0 {
				errs = append(errs, fmt.Sprintf("%s:%d: forbidden empty interface{}", path, fset.Position(x.Pos()).Line))
			}
		case *ast.Ident:
			if x.Name == "any" {
				errs = append(errs, fmt.Sprintf("%s:%d: forbidden type 'any' (use explicit types)", path, fset.Position(x.Pos()).Line))
			}
		}
		return true
	})
	return errs
}

func countLines(data []byte) int {
	n := strings.Count(string(data), "\n")
	if len(data) > 0 && data[len(data)-1] != '\n' {
		n++
	}
	return n
}

func checkImports(path string, file *ast.File) []string {
	if !domainPkgs[filepath.ToSlash(filepath.Dir(path))] {
		return nil
	}
	var errs []string
	for _, imp := range file.Imports {
		p := strings.Trim(imp.Path.Value, `"`)
		for _, bad := range []string{"/internal/controlplane", "/internal/daemon", "/internal/watch", "/cmd/"} {
			if strings.Contains(p, bad) {
				errs = append(errs, fmt.Sprintf("%s: domain package must not import %s", path, p))
			}
		}
	}
	return errs
}

func checkFuncs(path string, fset *token.FileSet, file *ast.File) []string {
	var errs []string
	isTest := strings.HasSuffix(path, "_test.go")
	ast.Inspect(file, func(n ast.Node) bool {
		fn, ok := n.(*ast.FuncDecl)
		if !ok || fn.Body == nil {
			return true
		}
		if nLines := fset.Position(fn.End()).Line - fset.Position(fn.Pos()).Line + 1; nLines > maxFuncLines {
			errs = append(errs, fmt.Sprintf("%s: func %s is %d lines (max %d)", path, fn.Name.Name, nLines, maxFuncLines))
		}
		if !isTest {
			if c := cyclo(fn.Body); c > maxCyclo {
				errs = append(errs, fmt.Sprintf("%s: func %s cyclomatic complexity %d (max %d)", path, fn.Name.Name, c, maxCyclo))
			}
		}
		return true
	})
	return errs
}

func cyclo(body *ast.BlockStmt) int {
	c := 1
	ast.Inspect(body, func(n ast.Node) bool {
		switch x := n.(type) {
		case *ast.IfStmt, *ast.ForStmt, *ast.RangeStmt, *ast.CaseClause, *ast.CommClause:
			c++
		case *ast.BinaryExpr:
			if x.Op == token.LAND || x.Op == token.LOR {
				c++
			}
		}
		return true
	})
	return c
}
