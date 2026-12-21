package main

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

const (
	maxFileLines = 120
	maxFuncLines = 60
	maxDirFiles  = 6
	maxCyclo     = 15
)

var skipDirs = map[string]bool{
	".git": true, "vendor": true, "node_modules": true, "dist": true, ".astro": true,
}

func main() {
	var violations []string
	dirCounts := map[string]int{}
	err := filepath.WalkDir(".", func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() && skipDirs[d.Name()] {
			return filepath.SkipDir
		}
		if d.IsDir() {
			return nil
		}
		dir := filepath.ToSlash(filepath.Dir(path))
		if dir != "." {
			dirCounts[dir]++
		}
		if strings.HasSuffix(path, ".go") {
			violations = append(violations, checkFile(path)...)
		}
		return nil
	})
	if err != nil {
		fmt.Fprintf(os.Stderr, "quality-gate: walk error: %v\n", err)
		os.Exit(1)
	}
	for dir, n := range dirCounts {
		if n > maxDirFiles {
			violations = append(violations, fmt.Sprintf("%s: %d files (max %d)", dir, n, maxDirFiles))
		}
	}
	if len(violations) > 0 {
		for _, v := range violations {
			fmt.Fprintln(os.Stderr, "FAIL:", v)
		}
		os.Exit(1)
	}
	fmt.Printf("OK: files <= %d lines, funcs <= %d lines, cyclo <= %d, subdirs <= %d total files, no any/interface{}, boundaries clean\n",
		maxFileLines, maxFuncLines, maxCyclo, maxDirFiles)
}
