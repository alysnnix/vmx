package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestDefaultPathsAndEffectiveImage(t *testing.T) {
	tmp := t.TempDir()
	t.Setenv("XDG_DATA_HOME", tmp)

	p, err := DefaultPaths()
	if err != nil {
		t.Fatalf("DefaultPaths: %v", err)
	}
	if !strings.HasPrefix(p.DataDir, tmp) || !strings.HasSuffix(p.LogsDir, "logs") {
		t.Fatalf("unexpected paths: %+v", p)
	}
	if got := p.EffectiveImage(); got != p.BaseImage {
		t.Fatalf("EffectiveImage without runner = %q, want %q", got, p.BaseImage)
	}

	_ = os.MkdirAll(p.ImagesDir, 0o755)
	_ = os.WriteFile(p.RunnerImage, []byte("img"), 0o644)
	if got := p.EffectiveImage(); got != p.RunnerImage {
		t.Fatalf("EffectiveImage with runner = %q, want %q", got, p.RunnerImage)
	}

	t.Setenv("XDG_DATA_HOME", "")
	t.Setenv("HOME", tmp)
	p2, err := DefaultPaths()
	if err != nil {
		t.Fatalf("DefaultPaths fallback HOME: %v", err)
	}
	wantDir := filepath.Join(tmp, ".local", "share", "vmx")
	if p2.DataDir != wantDir {
		t.Fatalf("DataDir = %q, want %q", p2.DataDir, wantDir)
	}
}
