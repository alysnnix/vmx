package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCheckFileRules(t *testing.T) {
	dir := t.TempDir()

	clean := filepath.Join(dir, "clean.go")
	_ = os.WriteFile(clean, []byte("package p\nfunc ok(x int) int {\n\tif x > 0 {\n\t\treturn 1\n\t}\n\treturn 0\n}\n"), 0o644)
	if errs := checkFile(clean); len(errs) != 0 {
		t.Fatalf("expected clean file to pass, got %v", errs)
	}

	anyFile := filepath.Join(dir, "bad_any.go")
	_ = os.WriteFile(anyFile, []byte("package p\nfunc f(x any, y interface{}) {}\n"), 0o644)
	errs := checkFile(anyFile)
	joined := strings.Join(errs, "\n")
	if !strings.Contains(joined, "forbidden type 'any'") || !strings.Contains(joined, "forbidden empty interface{}") {
		t.Fatalf("expected any and interface{} violations, got %v", errs)
	}

	longLines := "package p\n" + strings.Repeat("// line\n", 125)
	longFile := filepath.Join(dir, "long.go")
	_ = os.WriteFile(longFile, []byte(longLines), 0o644)
	if errs := checkFile(longFile); len(errs) == 0 || !strings.Contains(errs[0], "126 lines") {
		t.Fatalf("expected line limit error, got %v", errs)
	}

	if errs := checkFile(filepath.Join(dir, "missing.go")); len(errs) == 0 {
		t.Fatal("expected read error for missing file")
	}
	badSyntax := filepath.Join(dir, "syntax.go")
	_ = os.WriteFile(badSyntax, []byte("package p\nfunc ({\n"), 0o644)
	if errs := checkFile(badSyntax); len(errs) == 0 {
		t.Fatal("expected parse error for bad syntax")
	}
}

func TestCountLinesAndDomainImportCheck(t *testing.T) {
	if n := countLines([]byte("a\nb")); n != 2 {
		t.Fatalf("countLines without trailing newline = %d, want 2", n)
	}
	dir := filepath.Join(t.TempDir(), "internal", "protocol")
	_ = os.MkdirAll(dir, 0o755)
	p := filepath.Join(dir, "bad.go")
	_ = os.WriteFile(p, []byte("package protocol\nimport _ \"github.com/alysnnix/vmx/internal/controlplane\"\n"), 0o644)
	orig, _ := os.Getwd()
	_ = os.Chdir(filepath.Dir(filepath.Dir(dir)))
	defer func() { _ = os.Chdir(orig) }()
	errs := checkFile(filepath.Join("internal", "protocol", "bad.go"))
	if len(errs) == 0 || !strings.Contains(errs[0], "domain package must not import") {
		t.Fatalf("expected domain boundary violation, got %v", errs)
	}
}
