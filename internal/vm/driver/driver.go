package driver

import (
	"context"
	"io"
	"runtime"

	"github.com/alysnnix/vmx/internal/config"
	"github.com/alysnnix/vmx/internal/doctor"
	"github.com/alysnnix/vmx/internal/vm"
)

// Driver abstracts host-OS microVM execution (Linux KVM, macOS Virtualization.framework, Windows WSL2).
type Driver interface {
	Name() string
	Run(ctx context.Context, paths config.Paths, tools doctor.ToolPaths, opts vm.Options, out io.Writer) (vm.Result, error)
}

// HostDriverName returns the native microVM backend for the current OS.
func HostDriverName() string {
	switch runtime.GOOS {
	case "linux":
		return "linux-kvm-cloud-hypervisor"
	case "darwin":
		return "darwin-virtualization-framework"
	case "windows":
		return "windows-wsl2-bridge"
	default:
		return "unsupported-" + runtime.GOOS
	}
}
