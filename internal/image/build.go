package image

import (
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"
	"time"

	"github.com/alysnnix/vmx/internal/config"
	"github.com/alysnnix/vmx/internal/doctor"
	"github.com/alysnnix/vmx/internal/hooks"
	"github.com/alysnnix/vmx/internal/vm"
)

// BuildOptions configures `vmx image build`.
type BuildOptions struct {
	RunnerVersion string
	DiskGB        int
	Force         bool
}

// Build provisions a ready-to-run Ubuntu 24.04 runner microVM image containing
// Docker Engine, GitHub Actions Runner, common build tools, and the vmx actor
// verification hook. It runs completely rootless by booting a temporary
// Cloud Hypervisor microVM on top of the stock base image.
func Build(ctx context.Context, paths config.Paths, tools doctor.ToolPaths, opts BuildOptions, log io.Writer) error {
	if opts.RunnerVersion == "" {
		opts.RunnerVersion = config.DefaultRunnerVersion
	}
	if opts.DiskGB <= 0 {
		opts.DiskGB = config.DefaultDiskGB
	}

	if !opts.Force && fileExists(paths.RunnerImage) {
		fmt.Fprintf(log, "[vmx] runner image already exists: %s (use --force to rebuild)\n", paths.RunnerImage)
		return nil
	}

	if err := Pull(ctx, paths, tools.QemuImg, false, log); err != nil {
		return err
	}

	tmpRaw := paths.RunnerImage + ".building"
	_ = os.Remove(tmpRaw)
	defer os.Remove(tmpRaw)

	fmt.Fprintf(log, "[vmx] cloning base image to %s (%d GiB)...\n", tmpRaw, opts.DiskGB)
	cpCmd := exec.CommandContext(ctx, "cp", "--sparse=always", paths.BaseImage, tmpRaw)
	if out, err := cpCmd.CombinedOutput(); err != nil {
		return fmt.Errorf("clone base image: %w: %s", err, strings.TrimSpace(string(out)))
	}
	if err := os.Truncate(tmpRaw, int64(opts.DiskGB)*1024*1024*1024); err != nil {
		return fmt.Errorf("resize build image: %w", err)
	}

	provisionCmd := fmt.Sprintf(`set -euo pipefail
export DEBIAN_FRONTEND=noninteractive
echo "[vmx-build] installing Docker and base tools..."
apt-get update -qq
apt-get install -y -qq \
  docker.io docker-buildx \
  git curl jq unzip tar zstd ca-certificates \
  build-essential libicu-dev >/dev/null
systemctl enable docker
systemctl mask systemd-networkd-wait-online.service

echo "[vmx-build] installing GitHub Actions Runner v%s..."
mkdir -p /opt/actions-runner /opt/vmx
curl -fsSL -o /tmp/runner.tar.gz "https://github.com/actions/runner/releases/download/v%s/actions-runner-linux-x64-%s.tar.gz"
tar -xzf /tmp/runner.tar.gz -C /opt/actions-runner
rm -f /tmp/runner.tar.gz

echo "[vmx-build] cleaning apt cache and resetting cloud-init state..."
apt-get clean
rm -rf /var/lib/apt/lists/*
cloud-init clean --logs --machine-id
sync
echo "=== VMX_IMAGE_BUILD_OK runner=v%s ==="
`, opts.RunnerVersion, opts.RunnerVersion, opts.RunnerVersion, opts.RunnerVersion)

	fmt.Fprintf(log, "[vmx] provisioning runner image inside rootless microVM (Docker + actions-runner v%s)...\n", opts.RunnerVersion)
	res, err := vm.Run(ctx, paths, tools, vm.Options{
		VCPUs:            config.DefaultVCPUs,
		MemMB:            3072,
		DiskGB:           opts.DiskGB,
		Timeout:          10 * time.Minute,
		Command:          provisionCmd,
		HookScript:       hooks.JobStartedScript,
		DiskPathOverride: tmpRaw,
	}, log)
	if err != nil {
		return fmt.Errorf("provisioning microVM failed: %w\n--- serial tail ---\n%s", err, tailLines(res.SerialLog, 30))
	}
	if res.ExitCode != 0 || !strings.Contains(res.SerialLog, "=== VMX_IMAGE_BUILD_OK") {
		return fmt.Errorf("provisioning did not complete cleanly (exit=%d)\n--- serial tail ---\n%s", res.ExitCode, tailLines(res.SerialLog, 30))
	}

	if err := os.Rename(tmpRaw, paths.RunnerImage); err != nil {
		return fmt.Errorf("install runner image: %w", err)
	}
	fmt.Fprintf(log, "[vmx] runner image built in %s -> %s\n", res.Duration.Round(time.Millisecond), paths.RunnerImage)
	return nil
}

func tailLines(s string, n int) string {
	lines := strings.Split(s, "\n")
	if len(lines) <= n {
		return s
	}
	return strings.Join(lines[len(lines)-n:], "\n")
}
