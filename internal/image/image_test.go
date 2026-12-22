package image

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/alysnnix/vmx/internal/config"
)

func TestFileExistsAndDownloadFile(t *testing.T) {
	dir := t.TempDir()
	empty := filepath.Join(dir, "empty")
	_ = os.WriteFile(empty, nil, 0o644)
	if fileExists(empty) || fileExists(dir) || fileExists(filepath.Join(dir, "missing")) {
		t.Fatal("fileExists returned true for empty/dir/missing")
	}

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/ok" {
			_, _ = w.Write([]byte("payload-bytes"))
			return
		}
		http.Error(w, "nope", http.StatusNotFound)
	}))
	defer srv.Close()

	dst := filepath.Join(dir, "out.bin")
	if err := downloadFile(context.Background(), srv.URL+"/ok", dst); err != nil {
		t.Fatalf("downloadFile ok: %v", err)
	}
	if !fileExists(dst) {
		t.Fatal("expected downloaded file to exist")
	}
	if err := downloadFile(context.Background(), srv.URL+"/404", filepath.Join(dir, "bad.bin")); err == nil {
		t.Fatal("expected error on 404")
	}
	if err := downloadFile(context.Background(), "://bad-url", dst); err == nil {
		t.Fatal("expected error on invalid URL")
	}
}

func TestPullSkipsExistingAssets(t *testing.T) {
	dir := t.TempDir()
	fw := filepath.Join(dir, "fw")
	base := filepath.Join(dir, "base.raw")
	_ = os.WriteFile(fw, []byte("fw"), 0o644)
	_ = os.WriteFile(base, []byte("base"), 0o644)

	var log bytes.Buffer
	err := Pull(context.Background(), config.Paths{
		ImagesDir: dir, FirmwarePath: fw, BaseImage: base,
	}, "qemu-img", false, &log)
	if err != nil {
		t.Fatalf("Pull skip: %v", err)
	}
	if !strings.Contains(log.String(), "already present") {
		t.Fatalf("expected skip log, got %q", log.String())
	}

	fileAsDir := filepath.Join(dir, "not-dir")
	_ = os.WriteFile(fileAsDir, []byte("x"), 0o644)
	if err := Pull(context.Background(), config.Paths{ImagesDir: fileAsDir}, "qemu-img", false, &log); err == nil {
		t.Fatal("expected error when ImagesDir is a file")
	}
}

func TestRunnerProvisionScriptInstallsGitHubCLI(t *testing.T) {
	for _, line := range strings.Split(runnerProvisionScript("1.2.3"), "\n") {
		if !strings.HasPrefix(line, "apt-get install ") {
			continue
		}
		for _, pkg := range strings.Fields(line) {
			if pkg == "gh" {
				return
			}
		}
	}
	t.Fatal("workflows expect gh to be preinstalled, as on GitHub-hosted runners")
}
