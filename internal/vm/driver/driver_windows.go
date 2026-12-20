//go:build windows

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

// WindowsDriver delegates Linux microVM execution to WSL2 (nested KVM).
type WindowsDriver struct{}

func (WindowsDriver) Name() string { return "windows-wsl2-bridge" }

func (WindowsDriver) Run(ctx context.Context, _ config.Paths, _ doctor.ToolPaths, _ vm.Options, _ io.Writer) (vm.Result, error) {
	if _, err := exec.LookPath("wsl.exe"); err != nil {
		return vm.Result{}, fmt.Errorf("Windows microVM driver requires WSL2 ('wsl --install'): %w", err)
	}
	return vm.Result{}, fmt.Errorf("Windows WSL2 bridge execution is planned; run vmx directly inside WSL2 Linux today")
}
