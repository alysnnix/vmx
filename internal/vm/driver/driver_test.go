package driver

import (
	"bytes"
	"context"
	"testing"

	"github.com/alysnnix/vmx/internal/config"
	"github.com/alysnnix/vmx/internal/doctor"
	"github.com/alysnnix/vmx/internal/vm"
)

func TestDefaultDriver(t *testing.T) {
	d := Default()
	if d.Name() != "linux-kvm-cloud-hypervisor" {
		t.Fatalf("Name() = %q", d.Name())
	}
	var buf bytes.Buffer
	if _, err := d.Run(context.Background(), config.Paths{}, doctor.ToolPaths{}, vm.Options{}, &buf); err == nil {
		t.Fatal("expected error with empty paths")
	}
}
