package cidata

import (
	"context"
	"encoding/base64"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/alysnnix/vmx/internal/config"
)

// Spec defines the cloud-init payload injected into a disposable microVM.
type Spec struct {
	InstanceID    string
	Hostname      string
	Command       string
	JITConfig     string
	ExpectedActor string
	HookScript    string
}

// RenderMetaData builds the NoCloud meta-data YAML.
func RenderMetaData(spec Spec) string {
	id := spec.InstanceID
	if id == "" {
		id = "vmx-job"
	}
	host := spec.Hostname
	if host == "" {
		host = "vmx-guest"
	}
	return fmt.Sprintf("instance-id: %s\nlocal-hostname: %s\n", id, host)
}

// RenderNetworkConfig builds the static netplan v2 config matching GuestMAC.
func RenderNetworkConfig() string {
	return fmt.Sprintf(`version: 2
ethernets:
  vmnet:
    match:
      macaddress: %q
    addresses:
      - %s
    routes:
      - to: default
        via: %s
    nameservers:
      addresses: [1.1.1.1, 8.8.8.8]
`, config.GuestMAC, config.GuestCIDR, config.HostTapGW)
}

// RenderUserData builds the cloud-config YAML that executes either a custom
// command or an ephemeral GitHub Actions JIT runner protected by the actor hook.
func RenderUserData(spec Spec) (string, error) {
	if spec.Command == "" && spec.JITConfig == "" {
		return "", fmt.Errorf("either Command or JITConfig must be set")
	}

	var b strings.Builder
	b.WriteString("#cloud-config\n")

	if spec.HookScript != "" {
		encodedHook := base64.StdEncoding.EncodeToString([]byte(spec.HookScript))
		b.WriteString("write_files:\n")
		b.WriteString("  - path: /opt/vmx/job-started.sh\n")
		b.WriteString("    permissions: '0755'\n")
		b.WriteString("    encoding: b64\n")
		fmt.Fprintf(&b, "    content: %s\n", encodedHook)
	}

	b.WriteString("runcmd:\n")
	b.WriteString("  - |\n")
	b.WriteString("    set -eu\n")
	b.WriteString("    trap 'poweroff -f' EXIT\n")
	b.WriteString("    echo \"=== VMX_GUEST_READY uptime=$(cut -d' ' -f1 /proc/uptime)s ===\"\n")

	if spec.Command != "" {
		encodedCmd := base64.StdEncoding.EncodeToString([]byte(spec.Command))
		fmt.Fprintf(&b, "    echo %q | base64 -d > /tmp/vmx-cmd.sh\n", encodedCmd)
		b.WriteString("    chmod +x /tmp/vmx-cmd.sh\n")
		b.WriteString("    RC=0\n")
		b.WriteString("    bash /tmp/vmx-cmd.sh || RC=$?\n")
		b.WriteString("    echo \"=== VMX_GUEST_EXIT code=${RC} uptime=$(cut -d' ' -f1 /proc/uptime)s ===\"\n")
		return b.String(), nil
	}

	if spec.ExpectedActor == "" {
		return "", fmt.Errorf("ExpectedActor is required when JITConfig is set")
	}
	fmt.Fprintf(&b, "    export VMX_EXPECTED_ACTOR=%q\n", spec.ExpectedActor)
	b.WriteString("    export ACTIONS_RUNNER_HOOK_JOB_STARTED=/opt/vmx/job-started.sh\n")
	b.WriteString("    export RUNNER_ALLOW_RUNASROOT=1\n")
	fmt.Fprintf(&b, "    JIT_CFG=%q\n", spec.JITConfig)
	b.WriteString("    RC=0\n")
	b.WriteString("    /opt/actions-runner/run.sh --jitconfig \"${JIT_CFG}\" || RC=$?\n")
	b.WriteString("    echo \"=== VMX_GUEST_EXIT code=${RC} uptime=$(cut -d' ' -f1 /proc/uptime)s ===\"\n")
	return b.String(), nil
}

// BuildISO creates an ISO9660 NoCloud cidata image at isoPath using xorriso.
func BuildISO(ctx context.Context, xorrisoBin, isoPath string, spec Spec) error {
	userData, err := RenderUserData(spec)
	if err != nil {
		return err
	}

	tmpDir, err := os.MkdirTemp("", "vmx-cidata-*")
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
