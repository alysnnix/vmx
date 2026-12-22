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

// Build provisions a ready-to-run Ubuntu 24.04 runner microVM image rootlessly.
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
	if err := cloneBuildDisk(ctx, paths.BaseImage, tmpRaw, opts.DiskGB); err != nil {
		return err
	}

	fmt.Fprintf(log, "[vmx] provisioning runner image inside rootless microVM (Docker + actions-runner v%s)...\n", opts.RunnerVersion)
	res, err := vm.Run(ctx, paths, tools, vm.Options{
		VCPUs: config.DefaultVCPUs, MemMB: 3072, DiskGB: opts.DiskGB, Timeout: 10 * time.Minute,
		Command: runnerProvisionScript(opts.RunnerVersion), HookScript: hooks.JobStartedScript, DiskPathOverride: tmpRaw,
	}, log)
	if err != nil {
		return fmt.Errorf("provisioning microVM failed: %w\n%s", err, tailLines(res.SerialLog, 30))
	}
	if res.ExitCode != 0 || !strings.Contains(res.SerialLog, "=== VMX_IMAGE_BUILD_OK") {
		return fmt.Errorf("provisioning did not complete cleanly (exit=%d)\n%s", res.ExitCode, tailLines(res.SerialLog, 30))
	}
	if err := os.Rename(tmpRaw, paths.RunnerImage); err != nil {
		return fmt.Errorf("install runner image: %w", err)
	}
	fmt.Fprintf(log, "[vmx] runner image built in %s -> %s\n", res.Duration.Round(time.Millisecond), paths.RunnerImage)
	return nil
}

func cloneBuildDisk(ctx context.Context, src, dst string, diskGB int) error {
	cpCmd := exec.CommandContext(ctx, "cp", "--sparse=always", src, dst)
	if out, err := cpCmd.CombinedOutput(); err != nil {
		return fmt.Errorf("clone base image: %w: %s", err, strings.TrimSpace(string(out)))
	}
	return os.Truncate(dst, int64(diskGB)*1024*1024*1024)
}

func runnerProvisionScript(ver string) string {
	return fmt.Sprintf(`set -euo pipefail
export DEBIAN_FRONTEND=noninteractive
apt-get update -qq
apt-get install -y -qq docker.io docker-buildx git gh curl jq unzip tar zstd ca-certificates build-essential libicu-dev >/dev/null
systemctl enable docker
systemctl mask systemd-networkd-wait-online.service
mkdir -p /opt/actions-runner /opt/vmx
curl -fsSL -o /tmp/runner.tar.gz "https://github.com/actions/runner/releases/download/v%s/actions-runner-linux-x64-%s.tar.gz"
tar -xzf /tmp/runner.tar.gz -C /opt/actions-runner
rm -f /tmp/runner.tar.gz
apt-get clean && rm -rf /var/lib/apt/lists/*
cloud-init clean --logs --machine-id
sync
echo "=== VMX_IMAGE_BUILD_OK runner=v%s ==="
`, ver, ver, ver)
}

func tailLines(s string, n int) string {
	lines := strings.Split(s, "\n")
	if len(lines) <= n {
		return s
	}
	return strings.Join(lines[len(lines)-n:], "\n")
}
