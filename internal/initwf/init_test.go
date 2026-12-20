package initwf

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRewriteWorkflowMultiDevAndSolo(t *testing.T) {
	src := `name: CI
jobs:
  linux:
    runs-on: ubuntu-latest
  mac:
    runs-on: macos-latest
  legacy:
    runs-on: ${{ contains(fromJSON(vars.VMX_ONLINE || '[]'), github.actor) && format('vmx-{0}', github.actor) || 'ubuntu-latest' }}
`
	got, n := RewriteWorkflow(src, false)
	if n != 2 {
		t.Fatalf("changed = %d, want 2", n)
	}
	if !strings.Contains(got, "runs-on: "+ExprMultiDev) {
		t.Fatalf("expected multi-dev expr in:\n%s", got)
	}
	if !strings.Contains(got, "runs-on: macos-latest") {
		t.Fatalf("macos-latest must not be touched:\n%s", got)
	}

	gotSolo, n2 := RewriteWorkflow(got, true)
	if n2 != 2 {
		t.Fatalf("solo switch changed = %d, want 2", n2)
	}
	if !strings.Contains(gotSolo, "runs-on: "+ExprSolo) {
		t.Fatalf("expected solo expr in:\n%s", gotSolo)
	}
}

func TestRunDryRunAndWrite(t *testing.T) {
	dir := t.TempDir()
	wfDir := filepath.Join(dir, ".github", "workflows")
	if err := os.MkdirAll(wfDir, 0o755); err != nil {
		t.Fatal(err)
	}
	p := filepath.Join(wfDir, "ci.yml")
	orig := "jobs:\n  test:\n    runs-on: ubuntu-latest\n"
	if err := os.WriteFile(p, []byte(orig), 0o644); err != nil {
		t.Fatal(err)
	}

	res, err := Run(dir, true, true)
	if err != nil || len(res) != 1 || !res[0].Changed {
		t.Fatalf("dry-run unexpected: res=%+v err=%v", res, err)
	}
	afterDry, _ := os.ReadFile(p)
	if string(afterDry) != orig {
		t.Fatalf("dry-run modified file")
	}

	res, err = Run(dir, true, false)
	if err != nil || !res[0].Changed {
		t.Fatalf("write unexpected: res=%+v err=%v", res, err)
	}
	afterWrite, _ := os.ReadFile(p)
	if !strings.Contains(string(afterWrite), ExprSolo) {
		t.Fatalf("expected ExprSolo in file:\n%s", string(afterWrite))
	}
}

func TestInitSkipsSymlinkWorkflows(t *testing.T) {
	dir := t.TempDir()
	wfDir := filepath.Join(dir, ".github", "workflows")
	if err := os.MkdirAll(wfDir, 0o755); err != nil {
		t.Fatal(err)
	}
	outside := filepath.Join(t.TempDir(), "secret.yml")
	orig := "jobs:\n  x:\n    runs-on: ubuntu-latest\n"
	if err := os.WriteFile(outside, []byte(orig), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(wfDir, "evil.yml")); err != nil {
		t.Fatal(err)
	}

	res, err := Run(dir, true, false)
	if err != nil {
		t.Fatalf("Run error: %v", err)
	}
	if len(res) != 0 {
		t.Fatalf("expected symlink to be skipped, got %+v", res)
	}
	got, _ := os.ReadFile(outside)
	if string(got) != orig {
		t.Fatalf("symlink target was modified!")
	}
}
