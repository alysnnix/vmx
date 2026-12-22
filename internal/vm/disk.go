package vm

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/alysnnix/vmx/internal/config"
	"github.com/alysnnix/vmx/internal/store"
)

const overlayExt = ".qcow2"

// prepareDisk creates the job's disk: an empty overlay that stores only what
// the job writes and reads everything else from the image. Images are replaced
// by rename, so a running job keeps the one it started with.
func prepareDisk(ctx context.Context, paths config.Paths, qemuImg string, opts Options, runDir string, nice int) (string, error) {
	if opts.DiskPathOverride != "" {
		return opts.DiskPathOverride, nil
	}
	image := ""
	if opts.Repo != "" {
		image = store.LookupRepoImage(paths, opts.Repo)
	}
	if image == "" {
		image = paths.EffectiveImage()
	}
	info, err := os.Stat(image)
	if err != nil {
		return "", fmt.Errorf("base image missing at %s (run 'vmx image pull' first)", image)
	}
	// The overlay would look for a relative path next to itself.
	if image, err = filepath.Abs(image); err != nil {
		return "", err
	}
	size := max(int64(opts.DiskGB)*1024*1024*1024, info.Size())
	overlay := filepath.Join(runDir, "ephemeral"+overlayExt)
	cmd := niced(ctx, nice, qemuImg, "create", "-q", "-f", "qcow2", "-F", "raw", "-b", image, overlay, strconv.FormatInt(size, 10))
	if out, err := cmd.CombinedOutput(); err != nil {
		return "", fmt.Errorf("create the job's disk: %w: %s", err, strings.TrimSpace(string(out)))
	}
	return overlay, nil
}

// rootDiskArg attaches the root disk. The guest cannot reach the overlay's
// header, so it cannot point it at another host file.
func rootDiskArg(path string) string {
	if filepath.Ext(path) == overlayExt {
		return "path=" + path + ",image_type=qcow2,backing_files=on"
	}
	return "path=" + path + ",image_type=raw"
}
