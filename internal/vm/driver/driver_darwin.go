//go:build darwin

package driver

import (
	"context"
	"fmt"
	"io"
	"os/exec"

	"github.com/alysnnix/vmx/internal/config"
	"github.com/alysnnix/vmx/internal/doctor"
	"github.com/alysnnix/vmx/internal/vm"
)

// DarwinDriver runs Linux microVMs on macOS via Apple Virtualization.framework (vfkit).
type DarwinDriver struct{}

func (DarwinDriver) Name() string { return "darwin-virtualization-framework" }

func (DarwinDriver) Run(ctx context.Context, _ config.Paths, _ doctor.ToolPaths, _ vm.Options, _ io.Writer) (vm.Result, error) {
	if _, err := exec.LookPath("vfkit"); err != nil {
		return vm.Result{}, fmt.Errorf("macOS microVM driver requires vfkit (install via 'brew install vfkit'): %w", err)
	}
	return vm.Result{}, fmt.Errorf("macOS Virtualization.framework (vfkit) runner execution is planned; Linux KVM is production-ready today")
}
