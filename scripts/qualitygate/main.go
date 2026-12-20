package main

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

const (
	maxFileLines      = 120
	maxFuncLines      = 60
	maxDirSourceFiles = 10
	maxCyclo          = 15
)

func main() {
	var violations []string
	dirCounts := map[string]int{}
	err := filepath.WalkDir(".", func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() && (d.Name() == ".git" || d.Name() == "vendor") {
			return filepath.SkipDir
		}
		if d.IsDir() || !strings.HasSuffix(path, ".go") {
			return nil
		}
		if !strings.HasSuffix(path, "_test.go") {
			dirCounts[filepath.ToSlash(filepath.Dir(path))]++
		}
		violations = append(violations, checkFile(path)...)
		return nil
	})
	if err != nil {
		fmt.Fprintf(os.Stderr, "quality-gate: walk error: %v\n", err)
		os.Exit(1)
	}
	for dir, n := range dirCounts {
		if n > maxDirSourceFiles {
			violations = append(violations, fmt.Sprintf("%s: %d source Go files (max %d)", dir, n, maxDirSourceFiles))
		}
	}
	if len(violations) > 0 {
		for _, v := range violations {
			fmt.Fprintln(os.Stderr, "FAIL:", v)
		}
		os.Exit(1)
	}
	fmt.Printf("OK: files <= %d lines, funcs <= %d lines, cyclo <= %d, dirs <= %d source files, boundaries clean\n",
		maxFileLines, maxFuncLines, maxCyclo, maxDirSourceFiles)
}
