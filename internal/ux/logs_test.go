package ux

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestSaveListAndReadLogs(t *testing.T) {
	dir := t.TempDir()
	t1 := time.Date(2026, 12, 20, 10, 0, 0, 0, time.UTC)
	t2 := time.Date(2026, 12, 20, 11, 0, 0, 0, time.UTC)

	p1, err := SaveLog(dir, "owner/repo", "line1\nline2\nline3\n", t1)
	if err != nil {
		t.Fatalf("SaveLog 1: %v", err)
	}
	_ = os.Chtimes(p1, t1, t1)

	p2, err := SaveLog(dir, "", "a\nb\nc\nd\n", t2)
	if err != nil {
		t.Fatalf("SaveLog 2: %v", err)
	}
	_ = os.Chtimes(p2, t2, t2)
	_ = os.MkdirAll(filepath.Join(dir, "subdir"), 0o755)
	_ = os.WriteFile(filepath.Join(dir, "ignore.txt"), []byte("x"), 0o644)

	list, err := ListLogs(dir)
	if err != nil || len(list) != 2 {
		t.Fatalf("ListLogs = %+v, err=%v", list, err)
	}
	if !strings.Contains(list[0].Name, "run.log") {
		t.Fatalf("expected newest first, got %s", list[0].Name)
	}

	name, body, err := ReadLog(dir, "", 2)
	if err != nil || name != list[0].Name || body != "c\nd\n" {
		t.Fatalf("ReadLog latest tail = %q, %q, err=%v", name, body, err)
	}

	baseNoExt := strings.TrimSuffix(list[1].Name, ".log")
	name2, body2, err := ReadLog(dir, baseNoExt, 0)
	if err != nil || name2 != list[1].Name || !strings.Contains(body2, "line1") {
		t.Fatalf("ReadLog by name = %q, %q, err=%v", name2, body2, err)
	}
}

func TestLogsEdgeCases(t *testing.T) {
	missing := filepath.Join(t.TempDir(), "does-not-exist")
	list, err := ListLogs(missing)
	if err != nil || len(list) != 0 {
		t.Fatalf("missing ListLogs = %+v, err=%v", list, err)
	}
	if _, _, err := ReadLog(missing, "", 0); err == nil {
		t.Fatal("expected error when no logs exist")
	}
	if _, _, err := ReadLog(missing, "nope.log", 0); err == nil {
		t.Fatal("expected error for missing named log")
	}
	fileAsDir := filepath.Join(t.TempDir(), "file")
	_ = os.WriteFile(fileAsDir, []byte("x"), 0o644)
	if _, err := SaveLog(fileAsDir, "x", "y", time.Time{}); err == nil {
		t.Fatal("expected error saving into file path")
	}
	if _, err := ListLogs(fileAsDir); err == nil {
		t.Fatal("expected error listing file path")
	}
	if _, _, err := ReadLog(fileAsDir, "", 0); err == nil {
		t.Fatal("expected error reading from file path")
	}
}
