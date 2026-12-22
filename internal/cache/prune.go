package cache

import (
	"os"
	"path/filepath"
	"strconv"
	"syscall"
)

// PruneDrafts deletes drafts left behind by processes that no longer run.
func PruneDrafts(dir string) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	for _, e := range entries {
		m := draftRe.FindStringSubmatch(e.Name())
		if len(m) != 2 {
			continue
		}
		pid, err := strconv.Atoi(m[1])
		if err == nil && syscall.Kill(pid, 0) == syscall.ESRCH {
			_ = os.Remove(filepath.Join(dir, e.Name()))
		}
	}
}
