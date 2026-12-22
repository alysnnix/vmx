package vm

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/alysnnix/vmx/internal/config"
)

func TestPrepareDiskOverlaysTheImage(t *testing.T) {
	qemuImg, err := exec.LookPath("qemu-img")
	if err != nil {
		t.Skip("qemu-img is not installed")
	}
	dir := t.TempDir()
	image := filepath.Join(dir, "base.raw")
	content := bytes.Repeat([]byte("vmx"), 1<<20)
	if err := os.WriteFile(image, content, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Truncate(image, 2<<30); err != nil {
		t.Fatal(err)
	}
	paths := config.Paths{BaseImage: image, RunnerImage: image}
	// A disk smaller than the image must not cut it.
	for gb, want := range map[int]string{1: "2147483648", 5: "5368709120"} {
		runDir := t.TempDir()
		disk, err := prepareDisk(context.Background(), paths, qemuImg, Options{DiskGB: gb}, runDir, 0)
		if err != nil {
			t.Fatal(err)
		}
		if st, err := os.Stat(disk); err != nil || st.Size() > 1<<20 {
			t.Fatalf("the overlay is not empty: %v %v", st, err)
		}
		info, err := exec.Command(qemuImg, "info", "--output=json", disk).Output()
		if err != nil || !strings.Contains(string(info), `"virtual-size": `+want) || !strings.Contains(string(info), `"full-backing-filename": "`+image+`"`) {
			t.Fatalf("overlay of %d GiB: %v\n%s", gb, err, info)
		}
	}
}

func TestPrepareDiskErrors(t *testing.T) {
	ctx, dir := context.Background(), t.TempDir()
	missing := config.Paths{BaseImage: filepath.Join(dir, "none.raw"), RunnerImage: filepath.Join(dir, "none.raw")}
	if _, err := prepareDisk(ctx, missing, "true", Options{DiskGB: 1}, dir, 0); err == nil || !strings.Contains(err.Error(), "base image missing") {
		t.Fatalf("missing image: %v", err)
	}
	present := filepath.Join(dir, "some.raw")
	if err := os.WriteFile(present, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := prepareDisk(ctx, config.Paths{BaseImage: present, RunnerImage: present}, "false", Options{DiskGB: 1}, dir, 0); err == nil {
		t.Fatal("a failing qemu-img was ignored")
	}
}

func TestRootDiskArg(t *testing.T) {
	for path, want := range map[string]string{
		"/r/ephemeral.qcow2":  "path=/r/ephemeral.qcow2,image_type=qcow2,backing_files=on",
		"/i/img.raw.building": "path=/i/img.raw.building,image_type=raw",
	} {
		if got := rootDiskArg(path); got != want {
			t.Errorf("rootDiskArg(%s) = %s, want %s", path, got, want)
		}
	}
}
