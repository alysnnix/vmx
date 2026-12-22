package vm

import (
	"bufio"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/alysnnix/vmx/internal/cidata"
	"github.com/alysnnix/vmx/internal/config"
	"github.com/alysnnix/vmx/internal/doctor"
	"github.com/alysnnix/vmx/internal/netns"
	"github.com/alysnnix/vmx/internal/store"
)

var exitCodeRe = regexp.MustCompile(`=== VMX_GUEST_EXIT code=(\d+)`)

func normalizeOptions(opts Options) Options {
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
	return opts
}

func prepareDisk(ctx context.Context, paths config.Paths, opts Options, runDir string, nice int) (string, error) {
	if opts.DiskPathOverride != "" {
		return opts.DiskPathOverride, nil
	}
	srcImage := ""
	if opts.Repo != "" {
		srcImage = store.LookupRepoImage(paths, opts.Repo)
	}
	if srcImage == "" {
		srcImage = paths.EffectiveImage()
	}
	if _, err := os.Stat(srcImage); err != nil {
		return "", fmt.Errorf("base image missing at %s (run 'vmx image pull' first)", srcImage)
	}
	diskPath := filepath.Join(runDir, "ephemeral.raw")
	cpCmd := niced(ctx, nice, "cp", "--sparse=always", srcImage, diskPath)
	if outBytes, err := cpCmd.CombinedOutput(); err != nil {
		return "", fmt.Errorf("clone base image: %w: %s", err, strings.TrimSpace(string(outBytes)))
	}
	info, err := os.Stat(diskPath)
	if err != nil {
		return "", fmt.Errorf("stat cloned disk: %w", err)
	}
	wantBytes := int64(opts.DiskGB) * 1024 * 1024 * 1024
	if wantBytes > info.Size() {
		if err := os.Truncate(diskPath, wantBytes); err != nil {
			return "", fmt.Errorf("resize ephemeral disk: %w", err)
		}
	}
	return diskPath, nil
}

func parseSerialResult(serialPath string, elapsed time.Duration) Result {
	serialText := string(readBoundedTail(serialPath, maxSerialReadBytes))
	res := Result{ExitCode: -1, Duration: elapsed, SerialLog: serialText}
	scanner := bufio.NewScanner(strings.NewReader(serialText))
	for scanner.Scan() {
		line := scanner.Text()
		if strings.Contains(line, "=== VMX_GUEST_READY") {
			res.BootMarker = strings.TrimSpace(line)
		}
		res.CacheClean = res.CacheClean || strings.Contains(line, cidata.CacheCleanMarker)
		if m := exitCodeRe.FindStringSubmatch(line); len(m) == 2 {
			if code, err := strconv.Atoi(m[1]); err == nil {
				res.ExitCode = code
			}
		}
	}
	return res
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
  --disk "path=%s,image_type=raw" "path=%s,image_type=raw,readonly=on"%s \
  --net "tap=%s,mac=%s" \
  --cpus "boot=%d" \
  --memory "size=%dM" \
  --serial "file=%s" \
  --console off
`,
		config.TapInterface, config.HostTapIP, config.TapInterface, config.TapInterface,
		tools.Nft, strings.ReplaceAll(nftTemplate, `"__UPLINK__"`, `"${UPLINK}"`),
		tools.CloudHypervisor, fwPath, diskPath, isoPath, cacheDiskArg(opts.Cache),
		config.TapInterface, config.GuestMAC, opts.VCPUs, opts.MemMB, serialPath,
	)
}
