package vm

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/alysnnix/vmx/internal/config"
	"github.com/alysnnix/vmx/internal/doctor"
)

func TestReadBoundedTailCapsMemory(t *testing.T) {
	p := filepath.Join(t.TempDir(), "serial.log")
	data := append(bytes.Repeat([]byte("A"), 4096), []byte("=== VMX_GUEST_EXIT code=0 ===\n")...)
	if err := os.WriteFile(p, data, 0o600); err != nil {
		t.Fatal(err)
	}

	got := readBoundedTail(p, 128)
	if len(got) != 128 {
		t.Fatalf("len(got) = %d, want 128", len(got))
	}
	if !bytes.Contains(got, []byte("VMX_GUEST_EXIT code=0")) {
		t.Fatalf("tail missing exit marker: %q", string(got))
	}

	res := parseSerialResult(p, 2*time.Second)
	if res.ExitCode != 0 || res.Duration != 2*time.Second {
		t.Fatalf("parseSerialResult = %+v", res)
	}
	missing := parseSerialResult(filepath.Join(t.TempDir(), "nope"), time.Second)
	if missing.ExitCode != -1 {
		t.Fatalf("missing exit = %d, want -1", missing.ExitCode)
	}
}

func TestBuildInnerScriptAndRunValidation(t *testing.T) {
	script := buildInnerScript(doctor.ToolPaths{
		CloudHypervisor: "/bin/ch", Nft: "/bin/nft",
	}, "/fw", "/disk", "/iso", "/serial", Options{VCPUs: 2, MemMB: 1024})
	for _, want := range []string{"/bin/ch", "/bin/nft", "/fw", "/disk", "/iso", "/serial", `boot=2`} {
		if !strings.Contains(script, want) {
			t.Fatalf("script missing %q", want)
		}
	}
	var out bytes.Buffer
	if _, err := Run(context.Background(), config.Paths{}, doctor.ToolPaths{}, Options{}, &out); err == nil {
		t.Fatal("expected error for missing firmware/base image")
	}
}
