package vm

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/alysnnix/vmx/internal/cidata"
	"github.com/alysnnix/vmx/internal/config"
	"github.com/alysnnix/vmx/internal/doctor"
	"github.com/alysnnix/vmx/internal/hooks"
	"github.com/alysnnix/vmx/internal/netns"
	"github.com/alysnnix/vmx/internal/store"
)

// Options configures a single disposable microVM execution.
type Options struct {
	VCPUs         int
	MemMB         int
	DiskGB        int
	Timeout       time.Duration
	Repo          string
	Command       string
	JITConfig     string
	ExpectedActor string
	HookScript    string
	StreamSerial  bool

	// DiskPathOverride, when set, boots directly on the specified raw disk image
	// without cloning or deleting it. Used by `vmx image build`.
	DiskPathOverride string
}

// Result reports the outcome of a microVM execution.
type Result struct {
	ExitCode   int
	Duration   time.Duration
	BootMarker string
	SerialLog  string
}

var exitCodeRe = regexp.MustCompile(`=== VMX_GUEST_EXIT code=(\d+)`)

// Run boots a microVM inside a rootless pasta + nftables network namespace,
// executes the requested payload, and cleans up all ephemeral state.
func Run(ctx context.Context, paths config.Paths, tools doctor.ToolPaths, opts Options, out io.Writer) (Result, error) {
	if opts.VCPUs <= 0 {
		opts.VCPUs = config.DefaultVCPUs
	}
	if opts.MemMB <= 0 {
		opts.MemMB = config.DefaultMemMB
	}
	if opts.DiskGB <= 0 {
		opts.DiskGB = config.DefaultDiskGB
	}
	if opts.Timeout <= 0 {
		opts.Timeout = config.DefaultTimeout
	}

	if _, err := os.Stat(paths.FirmwarePath); err != nil {
		return Result{}, fmt.Errorf("firmware missing at %s (run 'vmx image pull' first)", paths.FirmwarePath)
	}

	runDir, err := os.MkdirTemp("", "vmx-run-*")
	if err != nil {
		return Result{}, fmt.Errorf("create temp run dir: %w", err)
	}
	defer os.RemoveAll(runDir)

	diskPath := opts.DiskPathOverride
	if diskPath == "" {
		srcImage := ""
		if opts.Repo != "" {
			srcImage = store.LookupRepoImage(paths, opts.Repo)
		}
		if srcImage == "" {
			srcImage = paths.EffectiveImage()
		}
		if _, err := os.Stat(srcImage); err != nil {
			return Result{}, fmt.Errorf("base image missing at %s (run 'vmx image pull' first)", srcImage)
		}
		diskPath = filepath.Join(runDir, "ephemeral.raw")
		cpCmd := exec.CommandContext(ctx, "cp", "--sparse=always", srcImage, diskPath)
		if outBytes, err := cpCmd.CombinedOutput(); err != nil {
			return Result{}, fmt.Errorf("clone base image: %w: %s", err, strings.TrimSpace(string(outBytes)))
		}
		info, err := os.Stat(diskPath)
		if err != nil {
			return Result{}, fmt.Errorf("stat cloned disk: %w", err)
		}
		wantBytes := int64(opts.DiskGB) * 1024 * 1024 * 1024
		if wantBytes > info.Size() {
			if err := os.Truncate(diskPath, wantBytes); err != nil {
				return Result{}, fmt.Errorf("resize ephemeral disk: %w", err)
			}
		}
	}

	isoPath := filepath.Join(runDir, "cidata.iso")
	serialPath := filepath.Join(runDir, "serial.log")
	innerScript := filepath.Join(runDir, "netns-launch.sh")

	hookScript := opts.HookScript
	if hookScript == "" && opts.JITConfig != "" {
		hookScript = hooks.JobStartedScript
	}

	spec := cidata.Spec{
		InstanceID:    fmt.Sprintf("vmx-%d", time.Now().UnixNano()),
		Hostname:      "vmx-guest",
		Command:       opts.Command,
		JITConfig:     opts.JITConfig,
		ExpectedActor: opts.ExpectedActor,
		HookScript:    hookScript,
	}
	if err := cidata.BuildISO(ctx, tools.Xorriso, isoPath, spec); err != nil {
		return Result{}, fmt.Errorf("build cidata iso: %w", err)
	}

	scriptBody := buildInnerScript(tools, paths.FirmwarePath, diskPath, isoPath, serialPath, opts)
	if err := os.WriteFile(innerScript, []byte(scriptBody), 0o700); err != nil {
		return Result{}, fmt.Errorf("write netns launch script: %w", err)
	}

	runCtx, cancel := context.WithTimeout(ctx, opts.Timeout)
	defer cancel()

	start := time.Now()
	cmd := exec.CommandContext(runCtx, tools.Pasta, "--config-net", "--no-map-gw", "--", innerScript)
	if opts.StreamSerial {
		cmd.Stdout = out
		cmd.Stderr = out
	}

	runErr := cmd.Run()
	elapsed := time.Since(start)

	serialBytes, _ := os.ReadFile(serialPath)
	serialText := string(serialBytes)

	res := Result{
		ExitCode:  -1,
		Duration:  elapsed,
		SerialLog: serialText,
	}

	scanner := bufio.NewScanner(strings.NewReader(serialText))
	for scanner.Scan() {
		line := scanner.Text()
		if strings.Contains(line, "=== VMX_GUEST_READY") {
			res.BootMarker = strings.TrimSpace(line)
		}
		if m := exitCodeRe.FindStringSubmatch(line); len(m) == 2 {
			if code, err := strconv.Atoi(m[1]); err == nil {
				res.ExitCode = code
			}
		}
	}

	if runCtx.Err() == context.DeadlineExceeded {
		return res, fmt.Errorf("microVM timed out after %s", opts.Timeout)
	}
	if runErr != nil && res.ExitCode == -1 {
		return res, fmt.Errorf("microVM execution failed: %w", runErr)
	}
	return res, nil
}

func buildInnerScript(tools doctor.ToolPaths, fwPath, diskPath, isoPath, serialPath string, opts Options) string {
	nftTemplate := netns.Ruleset(config.TapInterface, config.GuestIP, "__UPLINK__")
	return fmt.Sprintf(`#!/usr/bin/env bash
set -euo pipefail
UPLINK="$(ip route show default | awk '{print $5; exit}')"
ip tuntap add dev %s mode tap
ip addr add %s dev %s
ip link set %s up
echo 1 > /proc/sys/net/ipv4/ip_forward

%q -f - <<NFT_EOF
%sNFT_EOF

exec %q \
  --kernel %q \
  --disk "path=%s,image_type=raw" "path=%s,image_type=raw,readonly=on" \
  --net "tap=%s,mac=%s" \
  --cpus "boot=%d" \
  --memory "size=%dM" \
  --serial "file=%s" \
  --console off
`,
		config.TapInterface,
		config.HostTapIP, config.TapInterface,
		config.TapInterface,
		tools.Nft,
		strings.ReplaceAll(nftTemplate, `"__UPLINK__"`, `"${UPLINK}"`),
		tools.CloudHypervisor,
		fwPath,
		diskPath, isoPath,
		config.TapInterface, config.GuestMAC,
		opts.VCPUs,
		opts.MemMB,
		serialPath,
	)
}
