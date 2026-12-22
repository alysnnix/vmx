package cidata

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// BuildISO creates an ISO9660 NoCloud cidata image at isoPath using xorriso.
func BuildISO(ctx context.Context, xorrisoBin, isoPath string, spec Spec) error {
	userData, err := RenderUserData(spec)
	if err != nil {
		return err
	}

	tmpDir, err := os.MkdirTemp(filepath.Dir(isoPath), "vmx-cidata-*")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmpDir)

	files := map[string]string{
		"meta-data":      RenderMetaData(spec),
		"network-config": RenderNetworkConfig(),
		"user-data":      userData,
	}
	for name, content := range files {
		if err := os.WriteFile(filepath.Join(tmpDir, name), []byte(content), 0o600); err != nil {
			return fmt.Errorf("write %s: %w", name, err)
		}
	}

	cmd := exec.CommandContext(ctx, xorrisoBin, "-as", "mkisofs", "-o", isoPath, "-V", "cidata", "-J", "-R", tmpDir)
	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("xorriso failed: %w: %s", err, strings.TrimSpace(string(out)))
	}
	return nil
}
