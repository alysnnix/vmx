//go:build darwin

package vm

import (
	"context"
	"fmt"
	"io"
	"os/exec"

	"github.com/alysnnix/vmx/internal/config"
	"github.com/alysnnix/vmx/internal/doctor"
)

// DarwinDriver runs Linux microVMs on macOS via Apple Virtualization.framework (vfkit).
type DarwinDriver struct{}

func (DarwinDriver) Name() string { return "darwin-virtualization-framework" }

func (DarwinDriver) Run(ctx context.Context, _ config.Paths, _ doctor.ToolPaths, _ Options, _ io.Writer) (Result, error) {
	if _, err := exec.LookPath("vfkit"); err != nil {
		return Result{}, fmt.Errorf("macOS microVM driver requires vfkit (install via 'brew install vfkit'): %w", err)
	}
	return Result{}, fmt.Errorf("macOS Virtualization.framework (vfkit) runner execution is planned for v0.4.0; Linux KVM is production-ready today")
}
