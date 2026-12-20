package driver

import (
	"context"
	"io"

	"github.com/alysnnix/vmx/internal/config"
	"github.com/alysnnix/vmx/internal/doctor"
	"github.com/alysnnix/vmx/internal/vm"
)

// Driver abstracts microVM execution (Linux KVM via Cloud Hypervisor).
type Driver interface {
	Name() string
	Run(ctx context.Context, paths config.Paths, tools doctor.ToolPaths, opts vm.Options, out io.Writer) (vm.Result, error)
}

// LinuxKVMDriver runs disposable Linux microVMs using KVM and Cloud Hypervisor.
type LinuxKVMDriver struct{}

// Name returns the canonical identifier of the Linux KVM driver.
func (LinuxKVMDriver) Name() string { return "linux-kvm-cloud-hypervisor" }

// Run delegates execution to the Linux Cloud Hypervisor runner.
func (LinuxKVMDriver) Run(ctx context.Context, paths config.Paths, tools doctor.ToolPaths, opts vm.Options, out io.Writer) (vm.Result, error) {
	return vm.Run(ctx, paths, tools, opts, out)
}

// Default returns the active Linux KVM microVM driver.
func Default() Driver { return LinuxKVMDriver{} }
