package vm

import (
	"bufio"
	"fmt"
	"io"
	"os"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/alysnnix/vmx/internal/cidata"
	"github.com/alysnnix/vmx/internal/config"
	"github.com/alysnnix/vmx/internal/doctor"
	"github.com/alysnnix/vmx/internal/netns"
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

const maxSerialReadBytes = 2 << 20 // 2 MiB tail cap to prevent guest OOM DoS

func readBoundedTail(path string, maxBytes int64) []byte {
	f, err := os.Open(path)
	if err != nil {
		return nil
	}
	defer f.Close()
	if info, err := f.Stat(); err == nil && info.Size() > maxBytes {
		_, _ = f.Seek(info.Size()-maxBytes, io.SeekStart)
	}
	b, _ := io.ReadAll(io.LimitReader(f, maxBytes))
	return b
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
  --disk "%s" "path=%s,image_type=raw,readonly=on"%s \
  --net "tap=%s,mac=%s" \
  --cpus "boot=%d" \
  --memory "size=%dM" \
  --serial "file=%s" \
  --console off
`,
		config.TapInterface, config.HostTapIP, config.TapInterface, config.TapInterface,
		tools.Nft, strings.ReplaceAll(nftTemplate, `"__UPLINK__"`, `"${UPLINK}"`),
		tools.CloudHypervisor, fwPath, rootDiskArg(diskPath), isoPath, cacheDiskArg(opts.Cache),
		config.TapInterface, config.GuestMAC, opts.VCPUs, opts.MemMB, serialPath,
	)
}
