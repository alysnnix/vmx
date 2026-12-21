package doctor

import (
	"os"
	"path/filepath"
	"testing"
)

func TestResolveToolAndRun(t *testing.T) {
	tmp := t.TempDir()
	fakeBin := filepath.Join(tmp, "fake-tool")
	_ = os.WriteFile(fakeBin, []byte("#!/bin/sh\n"), 0o755)

	t.Setenv("VMX_TEST_TOOL", fakeBin)
	got, err := resolveTool("nonexistent-tool-xyz", "VMX_TEST_TOOL")
	if err != nil || got != fakeBin {
		t.Fatalf("resolveTool override = %q, err=%v", got, err)
	}

	t.Setenv("VMX_TEST_TOOL", filepath.Join(tmp, "missing"))
	if _, err := resolveTool("nonexistent-tool-xyz", "VMX_TEST_TOOL"); err == nil {
		t.Fatal("expected error for missing override binary")
	}

	t.Setenv("VMX_CH_BIN", fakeBin)
	t.Setenv("VMX_PASTA_BIN", fakeBin)
	t.Setenv("VMX_NFT_BIN", fakeBin)
	t.Setenv("VMX_XORRISO_BIN", fakeBin)
	t.Setenv("VMX_QEMU_IMG_BIN", fakeBin)
	checks, tools, _ := Run()
	if len(checks) != 6 || tools.CloudHypervisor != fakeBin || tools.QemuImg != fakeBin {
		t.Fatalf("Run overrides = %d tools=%+v", len(checks), tools)
	}

	t.Setenv("VMX_CH_BIN", filepath.Join(tmp, "nope"))
	checks2, _, err := Run()
	if err == nil || len(checks2) != 6 {
		t.Fatalf("expected missing prerequisite error, checks=%d err=%v", len(checks2), err)
	}
}
