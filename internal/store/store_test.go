package store

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/alysnnix/vmx/internal/config"
)

func TestRepoImageNameSanitizesTraversal(t *testing.T) {
	got := RepoImageName("../etc", "passwd/../../shadow")
	if strings.Contains(got, "/") || strings.Contains(got, "..") {
		t.Fatalf("unsanitized image name: %q", got)
	}
}

func TestListAndRemove(t *testing.T) {
	dir := t.TempDir()
	paths := config.Paths{
		ImagesDir:   dir,
		BaseImage:   filepath.Join(dir, "ubuntu-24.04-base.raw"),
		RunnerImage: filepath.Join(dir, "vmx-runner-ubuntu-24.04.raw"),
	}
	raw, meta := RepoImagePath(paths, "alysnnix", "vmx")
	_ = os.WriteFile(raw, []byte("disk"), 0o644)
	_ = SaveRepoMeta(meta, RepoMeta{Repo: "alysnnix/vmx", Stacks: []string{"go"}})

	entries, err := List(paths)
	if err != nil || len(entries) != 1 || entries[0].Repo != "alysnnix/vmx" {
		t.Fatalf("unexpected entries: %+v err=%v", entries, err)
	}
	if _, err := Remove(paths, "alysnnix/vmx"); err != nil {
		t.Fatalf("remove by repo failed: %v", err)
	}
	if entries, _ := List(paths); len(entries) != 0 {
		t.Fatalf("expected 0 entries after remove, got %d", len(entries))
	}
}
