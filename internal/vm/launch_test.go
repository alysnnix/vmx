package vm

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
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
}
