package ux

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"
)

// GCOptions controls what garbage collection removes.
type GCOptions struct {
	TmpDir, LogsDir, ImagesDir string
	MaxAge                     time.Duration
	All, DryRun                bool
	Now                        time.Time
}

// GCResult summarizes items removed (or eligible under DryRun).
type GCResult struct {
	Removed []string
	Bytes   int64
}

// RunGC prunes stale vmx-run-* temp dirs, expired logs, and optionally repo images.
func RunGC(opts GCOptions) (GCResult, error) {
	now := opts.Now
	if now.IsZero() {
		now = time.Now()
	}
	if opts.MaxAge <= 0 {
		opts.MaxAge = 7 * 24 * time.Hour
	}
	var res GCResult
	tmpAge, logAge := time.Hour, opts.MaxAge
	if opts.All {
		tmpAge, logAge = 0, 0
	}
	if err := pruneEntries(opts.TmpDir, "vmx-run-", tmpAge, now, opts.DryRun, &res); err != nil {
		return res, err
	}
	if err := pruneEntries(opts.LogsDir, "", logAge, now, opts.DryRun, &res); err != nil {
		return res, err
	}
	if opts.All && opts.ImagesDir != "" {
		return res, pruneEntries(opts.ImagesDir, "repo-", 0, now, opts.DryRun, &res)
	}
	return res, nil
}
func PruneOrphanRuns(tmpDir string) GCResult {
	var res GCResult
	entries, err := os.ReadDir(tmpDir)
	if err != nil {
		return res
	}
	for _, e := range entries {
		full := filepath.Join(tmpDir, e.Name())
		if !strings.HasPrefix(e.Name(), "vmx-run-") || isLiveRunDir(full) {
			continue
		}
		res.Bytes += pathSize(full)
		res.Removed = append(res.Removed, full)
		_ = os.RemoveAll(full)
	}
	return res
}
func isLiveRunDir(dir string) bool {
	raw, err := os.ReadFile(filepath.Join(dir, "vmx.pid"))
	if err != nil {
		info, statErr := os.Stat(dir)
		return statErr == nil && time.Since(info.ModTime()) < 15*time.Minute
	}
	pid, err := strconv.Atoi(strings.TrimSpace(string(raw)))
	if err != nil || pid <= 0 {
		return false
	}
	kerr := syscall.Kill(pid, 0)
	return kerr == nil || kerr == syscall.EPERM
}

func pruneEntries(dir, prefix string, maxAge time.Duration, now time.Time, dryRun bool, res *GCResult) error {
	if dir == "" {
		return nil
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	for _, e := range entries {
		if prefix != "" && !strings.HasPrefix(e.Name(), prefix) {
			continue
		}
		full := filepath.Join(dir, e.Name())
		info, err := e.Info()
		if err != nil || (maxAge > 0 && now.Sub(info.ModTime()) < maxAge) {
			continue
		}
		res.Bytes += pathSize(full)
		res.Removed = append(res.Removed, full)
		if !dryRun {
			_ = os.RemoveAll(full)
		}
	}
	return nil
}

func pathSize(root string) int64 {
	var total int64
	_ = filepath.Walk(root, func(_ string, info os.FileInfo, err error) error {
		if err == nil && !info.IsDir() {
			total += info.Size()
		}
		return nil
	})
	return total
}
