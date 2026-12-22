package vm

import (
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"sync"

	"github.com/alysnnix/vmx/internal/config"
	"github.com/alysnnix/vmx/internal/ux"
)

var warnRAMOnce sync.Once

// newRunDir clears the runs of dead processes and creates the folder that
// holds one microVM's disk until it exits.
func newRunDir(runsDir string, out io.Writer) (string, error) {
	if runsDir == "" {
		runsDir = os.TempDir()
	}
	if err := os.MkdirAll(runsDir, 0o700); err != nil {
		return "", fmt.Errorf("create runs dir: %w", err)
	}
	if config.IsRAMBacked(runsDir) {
		warnRAMOnce.Do(func() {
			fmt.Fprintf(out, "[vmx] warning: %s is kept in RAM, so every job's disk uses memory; set %s to a folder on a disk\n", runsDir, config.StateDirEnv)
		})
	}
	ux.PruneOrphanRuns(runsDir)
	runDir, err := os.MkdirTemp(runsDir, "vmx-run-*")
	if err != nil {
		return "", fmt.Errorf("create run dir: %w", err)
	}
	_ = os.WriteFile(filepath.Join(runDir, "vmx.pid"), []byte(strconv.Itoa(os.Getpid())), 0o600)
	return runDir, nil
}

// niced builds a command that yields CPU and disk to interactive work.
func niced(ctx context.Context, nice int, name string, args ...string) *exec.Cmd {
	return exec.CommandContext(ctx, "nice", append([]string{"-n", strconv.Itoa(nice), name}, args...)...)
}
