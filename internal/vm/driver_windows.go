//go:build windows

package vm

import (
	"context"
	"fmt"
	"io"
	"os/exec"

	"github.com/alysnnix/vmx/internal/config"
	"github.com/alysnnix/vmx/internal/doctor"
)

// WindowsDriver delegates Linux microVM execution to WSL2 (nested KVM).
type WindowsDriver struct{}

func (WindowsDriver) Name() string { return "windows-wsl2-bridge" }

func (WindowsDriver) Run(ctx context.Context, _ config.Paths, _ doctor.ToolPaths, _ Options, _ io.Writer) (Result, error) {
	if _, err := exec.LookPath("wsl.exe"); err != nil {
		return Result{}, fmt.Errorf("Windows microVM driver requires WSL2 ('wsl --install'): %w", err)
	}
	return Result{}, fmt.Errorf("Windows WSL2 bridge execution is planned for v0.4.0; run vmx directly inside WSL2 Linux today")
}
