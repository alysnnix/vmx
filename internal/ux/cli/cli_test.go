package cli

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/alysnnix/vmx/internal/config"
	"github.com/alysnnix/vmx/internal/ux"
)

func TestRunGCAndLogsCLI(t *testing.T) {
	base := t.TempDir()
	paths := config.Paths{DataDir: base, LogsDir: filepath.Join(base, "logs"), ImagesDir: filepath.Join(base, "images")}
	var out, errBuf bytes.Buffer

	if code := RunGC(paths, base, []string{"--bad-flag"}, &out, &errBuf); code != 2 {
		t.Fatalf("bad flag code = %d", code)
	}
	if code := RunGC(paths, base, []string{"--dry-run"}, &out, &errBuf); code != 0 || !strings.Contains(out.String(), "Would remove") {
		t.Fatalf("dry run code=%d out=%q", code, out.String())
	}
	out.Reset()
	if code := RunGC(paths, base, nil, &out, &errBuf); code != 0 || !strings.Contains(out.String(), "Removed") {
		t.Fatalf("gc code=%d out=%q", code, out.String())
	}

	if code := RunLogs(paths, []string{"--bad-flag"}, &out, &errBuf); code != 2 {
		t.Fatalf("logs bad flag code=%d", code)
	}
	if code := RunLogs(paths, nil, &out, &errBuf); code != 1 {
		t.Fatalf("logs empty code=%d", code)
	}
	_, _ = ux.SaveLog(paths.LogsDir, "demo", "hello\nworld\n", time.Now())
	out.Reset()
	if code := RunLogs(paths, []string{"--list"}, &out, &errBuf); code != 0 || !strings.Contains(out.String(), "demo.log") {
		t.Fatalf("logs list code=%d out=%q", code, out.String())
	}
	out.Reset()
	if code := RunLogs(paths, []string{"--tail", "1"}, &out, &errBuf); code != 0 || !strings.Contains(out.String(), "world") {
		t.Fatalf("logs read code=%d out=%q", code, out.String())
	}
}

func TestRunServiceCLI(t *testing.T) {
	dir := t.TempDir()
	var out, errBuf bytes.Buffer
	okRun := func(string, ...string) ([]byte, error) { return nil, nil }
	failRun := func(string, ...string) ([]byte, error) { return []byte("err"), errors.New("fail") }

	if code := RunService(dir, "vmx", okRun, nil, &out, &errBuf); code != 2 {
		t.Fatalf("no args = %d", code)
	}
	if code := RunService(dir, "vmx", okRun, []string{"install"}, &out, &errBuf); code != 2 {
		t.Fatalf("install no repo = %d", code)
	}
	if code := RunService(dir, "vmx", failRun, []string{"install", "a/b"}, &out, &errBuf); code != 1 {
		t.Fatalf("install fail = %d", code)
	}
	if code := RunService(dir, "vmx", okRun, []string{"install", "a/b"}, &out, &errBuf); code != 0 {
		t.Fatalf("install ok = %d", code)
	}
	if code := RunService(dir, "vmx", okRun, []string{"status"}, &out, &errBuf); code != 0 || !strings.Contains(out.String(), "vmx-watch-a-b.service") {
		t.Fatalf("status = %d out=%q", code, out.String())
	}
	if code := RunService(dir, "vmx", okRun, []string{"uninstall"}, &out, &errBuf); code != 2 {
		t.Fatalf("uninstall no repo = %d", code)
	}
	if code := RunService(dir, "vmx", okRun, []string{"uninstall", "a/b"}, &out, &errBuf); code != 0 {
		t.Fatalf("uninstall ok = %d", code)
	}
	if code := RunService(dir, "vmx", okRun, []string{"unknown"}, &out, &errBuf); code != 2 {
		t.Fatalf("unknown = %d", code)
	}
	fileAsDir := filepath.Join(t.TempDir(), "f")
	_ = os.WriteFile(fileAsDir, []byte("x"), 0o644)
	if code := RunService(fileAsDir, "vmx", okRun, []string{"status"}, &out, &errBuf); code != 1 {
		t.Fatalf("status error = %d", code)
	}
	badPaths := config.Paths{LogsDir: fileAsDir}
	if code := RunGC(badPaths, fileAsDir, nil, &out, &errBuf); code != 1 {
		t.Fatalf("gc error = %d", code)
	}
	if code := RunLogs(badPaths, []string{"--list"}, &out, &errBuf); code != 1 {
		t.Fatalf("logs list error = %d", code)
	}
}
