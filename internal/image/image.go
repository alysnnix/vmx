package image

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"

	"github.com/alysnnix/vmx/internal/config"
)

// Pull downloads the Cloud Hypervisor firmware and Ubuntu 24.04 base image
// into paths.ImagesDir if they are not already present (or if force is true).
func Pull(ctx context.Context, paths config.Paths, qemuImgBin string, force bool, log io.Writer) error {
	if err := os.MkdirAll(paths.ImagesDir, 0o755); err != nil {
		return fmt.Errorf("create images dir: %w", err)
	}

	if force || !fileExists(paths.FirmwarePath) {
		fmt.Fprintf(log, "[vmx] downloading firmware -> %s\n", paths.FirmwarePath)
		if err := downloadFile(ctx, config.DefaultFirmwareURL, paths.FirmwarePath); err != nil {
			return fmt.Errorf("download firmware: %w", err)
		}
	} else {
		fmt.Fprintf(log, "[vmx] firmware already present: %s\n", paths.FirmwarePath)
	}

	if force || !fileExists(paths.BaseImage) {
		qcowPath := filepath.Join(paths.ImagesDir, "ubuntu-24.04.qcow2.tmp")
		rawTmp := paths.BaseImage + ".tmp"
		defer os.Remove(qcowPath)
		defer os.Remove(rawTmp)

		fmt.Fprintf(log, "[vmx] downloading Ubuntu 24.04 minimal cloud image...\n")
		if err := downloadFile(ctx, config.DefaultImageURL, qcowPath); err != nil {
			return fmt.Errorf("download base image: %w", err)
		}

		fmt.Fprintf(log, "[vmx] converting qcow2 -> raw...\n")
		cmd := exec.CommandContext(ctx, qemuImgBin, "convert", "-f", "qcow2", "-O", "raw", qcowPath, rawTmp)
		cmd.Stderr = log
		if err := cmd.Run(); err != nil {
			return fmt.Errorf("qemu-img convert: %w", err)
		}

		if err := os.Rename(rawTmp, paths.BaseImage); err != nil {
			return fmt.Errorf("install base image: %w", err)
		}
		fmt.Fprintf(log, "[vmx] base image ready: %s\n", paths.BaseImage)
	} else {
		fmt.Fprintf(log, "[vmx] base image already present: %s\n", paths.BaseImage)
	}

	return nil
}

func downloadFile(ctx context.Context, url, dst string) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return err
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("unexpected HTTP status %d for %s", resp.StatusCode, url)
	}

	tmp := dst + ".part"
	f, err := os.Create(tmp)
	if err != nil {
		return err
	}
	if _, err := io.Copy(f, resp.Body); err != nil {
		_ = f.Close()
		_ = os.Remove(tmp)
		return err
	}
	if err := f.Close(); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	return os.Rename(tmp, dst)
}

func fileExists(path string) bool {
	info, err := os.Stat(path)
	return err == nil && !info.IsDir() && info.Size() > 0
}
