package ux

import (
	"os"
	"path/filepath"
	"strconv"
	"testing"
	"time"
)

func TestRunGCPrunesStaleAndRespectsDryRun(t *testing.T) {
	tmp := t.TempDir()
	logs := t.TempDir()
	imgs := t.TempDir()
	now := time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC)

	oldRun := filepath.Join(tmp, "vmx-run-old")
	newRun := filepath.Join(tmp, "vmx-run-new")
	otherDir := filepath.Join(tmp, "other-dir")
	for _, d := range []string{oldRun, newRun, otherDir} {
		_ = os.MkdirAll(d, 0o755)
		_ = os.WriteFile(filepath.Join(d, "f"), []byte("1234"), 0o644)
	}
	_ = os.Chtimes(oldRun, now.Add(-2*time.Hour), now.Add(-2*time.Hour))
	_ = os.Chtimes(newRun, now.Add(-5*time.Minute), now.Add(-5*time.Minute))

	oldLog := filepath.Join(logs, "old.log")
	newLog := filepath.Join(logs, "new.log")
	_ = os.WriteFile(oldLog, []byte("log1"), 0o644)
	_ = os.WriteFile(newLog, []byte("log2"), 0o644)
	_ = os.Chtimes(oldLog, now.Add(-10*24*time.Hour), now.Add(-10*24*time.Hour))
	_ = os.Chtimes(newLog, now.Add(-1*time.Hour), now.Add(-1*time.Hour))

	repoImg := filepath.Join(imgs, "repo-a-b.raw")
	baseImg := filepath.Join(imgs, "ubuntu-24.04-base.raw")
	_ = os.WriteFile(repoImg, []byte("123456"), 0o644)
	_ = os.WriteFile(baseImg, []byte("base"), 0o644)

	dry, err := RunGC(GCOptions{TmpDir: tmp, LogsDir: logs, ImagesDir: imgs, DryRun: true, Now: now})
	if err != nil || len(dry.Removed) != 2 || dry.Bytes != 8 {
		t.Fatalf("dry run = %+v, err=%v", dry, err)
	}
	if _, err := os.Stat(oldRun); err != nil {
		t.Fatal("dry run should not delete files")
	}

	res, err := RunGC(GCOptions{TmpDir: tmp, LogsDir: logs, ImagesDir: imgs, Now: now})
	if err != nil || len(res.Removed) != 2 {
		t.Fatalf("normal gc = %+v, err=%v", res, err)
	}
	if _, err := os.Stat(oldRun); !os.IsNotExist(err) {
		t.Fatal("expected oldRun deleted")
	}
	if _, err := os.Stat(newRun); err != nil {
		t.Fatal("expected newRun kept")
	}
	if _, err := os.Stat(repoImg); err != nil {
		t.Fatal("expected repoImg kept without --all")
	}

	allRes, err := RunGC(GCOptions{TmpDir: tmp, LogsDir: logs, ImagesDir: imgs, All: true, Now: now})
	if err != nil || len(allRes.Removed) != 3 {
		t.Fatalf("all gc = %+v, err=%v", allRes, err)
	}
	if _, err := os.Stat(baseImg); err != nil {
		t.Fatal("base image must never be pruned by gc")
	}
}

func TestRunGCMissingAndUnreadableDirs(t *testing.T) {
	res, err := RunGC(GCOptions{TmpDir: "/nonexistent-vmx-gc-dir"})
	if err != nil || len(res.Removed) != 0 {
		t.Fatalf("missing dir = %+v, err=%v", res, err)
	}
	fileAsDir := filepath.Join(t.TempDir(), "not-a-dir")
	_ = os.WriteFile(fileAsDir, []byte("x"), 0o644)
	if _, err := RunGC(GCOptions{TmpDir: fileAsDir}); err == nil {
		t.Fatal("expected error reading file as dir")
	}
	if _, err := RunGC(GCOptions{LogsDir: fileAsDir}); err == nil {
		t.Fatal("expected error reading logs file as dir")
	}
	if _, err := RunGC(GCOptions{ImagesDir: fileAsDir, All: true}); err == nil {
		t.Fatal("expected error reading images file as dir")
	}
}

func TestPruneOrphanRunsKeepsLiveAndDeletesDead(t *testing.T) {
	tmp := t.TempDir()
	live := filepath.Join(tmp, "vmx-run-live")
	dead := filepath.Join(tmp, "vmx-run-dead")
	_ = os.MkdirAll(live, 0o755)
	_ = os.MkdirAll(dead, 0o755)
	_ = os.WriteFile(filepath.Join(live, "vmx.pid"), []byte(strconv.Itoa(os.Getpid())+"\n"), 0o644)
	_ = os.WriteFile(filepath.Join(dead, "vmx.pid"), []byte("99999999\n"), 0o644)
	_ = os.WriteFile(filepath.Join(dead, "ephemeral.qcow2"), []byte("12345"), 0o644)

	res := PruneOrphanRuns(tmp)
	if len(res.Removed) != 1 || res.Removed[0] != dead {
		t.Fatalf("PruneOrphanRuns = %+v, want only %s", res, dead)
	}
	if _, err := os.Stat(live); err != nil {
		t.Fatal("live PID run dir must not be deleted")
	}
	if _, err := os.Stat(dead); !os.IsNotExist(err) {
		t.Fatal("dead PID run dir must be deleted")
	}
}
