package config

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
)

const (
	// StateDirEnv names the folder that holds everything vmx writes.
	StateDirEnv = "VMX_STATE_DIR"
	// NiceEnv names the CPU niceness (0-19) of every microVM.
	NiceEnv = "VMX_NICE"

	// DefaultNice makes CI yield to interactive work. Linux also derives the
	// disk priority from it when the caller has not set one explicitly.
	DefaultNice = 10

	tmpfsMagic = 0x01021994
	ramfsMagic = 0x858458f6
)

// stateDir validates VMX_STATE_DIR, returning "" when it is unset. vmx never
// creates the folder: when it sits on a disk that is not mounted, creating it
// would silently fill the disk below the mount point instead.
func stateDir() (string, error) {
	dir := os.Getenv(StateDirEnv)
	if dir == "" {
		return "", nil
	}
	if !filepath.IsAbs(dir) {
		return "", fmt.Errorf("%s must be an absolute path, got %q", StateDirEnv, dir)
	}
	info, err := os.Stat(dir)
	if err != nil {
		return "", fmt.Errorf("%s is not usable (is its disk mounted? vmx does not create it): %w", StateDirEnv, err)
	}
	if !info.IsDir() {
		return "", fmt.Errorf("%s is not a directory: %s", StateDirEnv, dir)
	}
	return filepath.Clean(dir), nil
}

// Nice returns the niceness microVMs run at.
func Nice() (int, error) {
	raw := os.Getenv(NiceEnv)
	if raw == "" {
		return DefaultNice, nil
	}
	n, err := strconv.Atoi(raw)
	if err != nil || n < 0 || n > 19 {
		return 0, fmt.Errorf("%s must be a number from 0 to 19, got %q", NiceEnv, raw)
	}
	return n, nil
}

// IsRAMBacked reports whether dir lives on a filesystem kept in memory.
func IsRAMBacked(dir string) bool {
	var st syscall.Statfs_t
	if err := syscall.Statfs(dir, &st); err != nil {
		return false
	}
	magic := uint32(st.Type)
	return magic == tmpfsMagic || magic == ramfsMagic
}

// UnitEnvironment renders the vmx settings of this process as systemd
// Environment= lines, so an installed service writes where the CLI does.
func UnitEnvironment() string {
	var b strings.Builder
	for _, name := range []string{StateDirEnv, NiceEnv} {
		if v := os.Getenv(name); v != "" {
			fmt.Fprintf(&b, "Environment=%s\n", strings.ReplaceAll(strconv.Quote(name+"="+v), "%", "%%"))
		}
	}
	return b.String()
}
