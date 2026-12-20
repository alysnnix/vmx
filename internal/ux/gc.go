package ux

import (
	"os"
	"path/filepath"
	"strings"
	"time"
)

// GCOptions controls what garbage collection removes.
type GCOptions struct {
	TmpDir    string
	LogsDir   string
	ImagesDir string
	MaxAge    time.Duration
	All       bool
	DryRun    bool
	Now       time.Time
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
	tmpAge := time.Hour
	if opts.All {
		tmpAge = 0
	}
	if err := pruneEntries(opts.TmpDir, "vmx-run-", tmpAge, now, opts.DryRun, &res); err != nil {
		return res, err
	}
	logAge := opts.MaxAge
	if opts.All {
		logAge = 0
	}
	if err := pruneEntries(opts.LogsDir, "", logAge, now, opts.DryRun, &res); err != nil {
		return res, err
	}
	if opts.All && opts.ImagesDir != "" {
		if err := pruneEntries(opts.ImagesDir, "repo-", 0, now, opts.DryRun, &res); err != nil {
			return res, err
		}
	}
	return res, nil
}

func pruneEntries(dir, prefix string, maxAge time.Duration, now time.Time, dryRun bool, res *GCResult) error {
	if dir == "" {
		return nil
	}
	entries, err := os.ReadDir(dir)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return err
	}
	for _, e := range entries {
		if prefix != "" && !strings.HasPrefix(e.Name(), prefix) {
			continue
		}
		full := filepath.Join(dir, e.Name())
		info, err := e.Info()
		if err != nil {
			continue
		}
		if maxAge > 0 && now.Sub(info.ModTime()) < maxAge {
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
