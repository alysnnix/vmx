package vm

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/alysnnix/vmx/internal/cache"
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

func TestNewRunDir(t *testing.T) {
	runs := filepath.Join(t.TempDir(), "runs")
	var out bytes.Buffer
	dir, err := newRunDir(runs, &out)
	if err != nil {
		t.Fatal(err)
	}
	if filepath.Dir(dir) != runs {
		t.Fatalf("run dir %s is outside %s", dir, runs)
	}
	// A second run must not reclaim the first, which is still alive.
	if _, err := newRunDir(runs, &out); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, "vmx.pid")); err != nil {
		t.Fatalf("live run dir reclaimed: %v", err)
	}
	if shm, err := os.MkdirTemp("/dev/shm", "vmx-test-*"); err == nil {
		defer os.RemoveAll(shm)
		if _, err := newRunDir(shm, &out); err != nil || !strings.Contains(out.String(), "kept in RAM") {
			t.Fatalf("no RAM warning: %q err=%v", out.String(), err)
		}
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

func TestCacheDiskAccess(t *testing.T) {
	for want, d := range map[string]cache.Disk{
		"": {}, "readonly=on": {Path: "/c/a@b.raw"}, "readonly=off": {Path: "/c/draft", Writable: true},
	} {
		script := buildInnerScript(doctor.ToolPaths{}, "/fw", "/disk", "/iso", "/serial", Options{Cache: d})
		if strings.Contains(script, "serial=vmxcache") != (want != "") || (want != "" && !strings.Contains(script, d.Path+",image_type=raw,"+want)) {
			t.Errorf("cache %+v attached wrongly:\n%s", d, script)
		}
	}
}
