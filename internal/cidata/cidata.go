package cidata

import (
	"encoding/base64"
	"fmt"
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
	id, host := spec.InstanceID, spec.Hostname
	if id == "" {
		id = "vmx-job"
	}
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

// RenderUserData builds the cloud-config YAML for a custom command or JIT runner.
func RenderUserData(spec Spec) (string, error) {
	if spec.Command == "" && spec.JITConfig == "" {
		return "", fmt.Errorf("either Command or JITConfig must be set")
	}
	var b strings.Builder
	b.WriteString("#cloud-config\n")
	if spec.HookScript != "" {
		enc := base64.StdEncoding.EncodeToString([]byte(spec.HookScript))
		fmt.Fprintf(&b, "write_files:\n  - path: /opt/vmx/job-started.sh\n    permissions: '0755'\n    encoding: b64\n    content: %s\n", enc)
	}
	b.WriteString("runcmd:\n  - |\n    set -eu\n    export HOME=/root\n    trap 'poweroff -f' EXIT\n")
	b.WriteString("    echo \"=== VMX_GUEST_READY uptime=$(cut -d' ' -f1 /proc/uptime)s ===\"\n")
	if spec.Command != "" {
		enc := base64.StdEncoding.EncodeToString([]byte(spec.Command))
		fmt.Fprintf(&b, "    echo %q | base64 -d > /tmp/vmx-cmd.sh\n    chmod +x /tmp/vmx-cmd.sh\n", enc)
		b.WriteString("    RC=0\n    bash /tmp/vmx-cmd.sh || RC=$?\n")
		b.WriteString("    echo \"=== VMX_GUEST_EXIT code=${RC} uptime=$(cut -d' ' -f1 /proc/uptime)s ===\"\n")
		return b.String(), nil
	}
	if spec.ExpectedActor == "" {
		return "", fmt.Errorf("ExpectedActor is required when JITConfig is set")
	}
	fmt.Fprintf(&b, "    export VMX_EXPECTED_ACTOR=%q\n", spec.ExpectedActor)
	b.WriteString("    export ACTIONS_RUNNER_HOOK_JOB_STARTED=/opt/vmx/job-started.sh\n")
	b.WriteString("    export RUNNER_ALLOW_RUNASROOT=1\n")
	fmt.Fprintf(&b, "    JIT_CFG=%q\n    RC=0\n", spec.JITConfig)
	b.WriteString("    /opt/actions-runner/run.sh --jitconfig \"${JIT_CFG}\" || RC=$?\n")
	b.WriteString("    echo \"=== VMX_GUEST_EXIT code=${RC} uptime=$(cut -d' ' -f1 /proc/uptime)s ===\"\n")
	return b.String(), nil
}
