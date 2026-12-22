package cidata

import (
	"encoding/base64"
	"fmt"
	"regexp"
	"strings"

	"github.com/alysnnix/vmx/internal/config"
)

var (
	validActorRe    = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9-]{0,38}$`)
	validMetaCharRe = regexp.MustCompile(`[^A-Za-z0-9._-]`)
)

// Spec defines the cloud-init payload injected into a disposable microVM.
type Spec struct {
	InstanceID    string
	Hostname      string
	Command       string
	JITConfig     string
	ExpectedActor string
	AllowPRTarget bool
	HookScript    string
	CacheMode     string // "", CacheRead or CacheWrite
}

// RenderMetaData builds the NoCloud meta-data YAML safely without newline/YAML injection.
func RenderMetaData(spec Spec) string {
	id := validMetaCharRe.ReplaceAllString(spec.InstanceID, "-")
	host := validMetaCharRe.ReplaceAllString(spec.Hostname, "-")
	if id == "" {
		id = "vmx-job"
	}
	if host == "" {
		host = "vmx-guest"
	}
	return fmt.Sprintf("instance-id: %q\nlocal-hostname: %q\n", id, host)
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
	// Tools like oxlint reserve multi-GiB address ranges they barely touch; the
	// default heuristic refuses any single reservation larger than guest RAM.
	b.WriteString("    sysctl -qw vm.overcommit_memory=1 || true\n")
	b.WriteString("    echo \"=== VMX_GUEST_READY uptime=$(cut -d' ' -f1 /proc/uptime)s ===\"\n")
	cacheOpen, cacheClose := cacheScripts(spec.CacheMode)
	b.WriteString(cacheOpen)
	if spec.Command != "" {
		enc := base64.StdEncoding.EncodeToString([]byte(spec.Command))
		fmt.Fprintf(&b, "    echo %q | base64 -d > /tmp/vmx-cmd.sh\n    chmod +x /tmp/vmx-cmd.sh\n", enc)
		b.WriteString("    RC=0\n    bash /tmp/vmx-cmd.sh || RC=$?\n" + cacheClose)
		b.WriteString("    echo \"=== VMX_GUEST_EXIT code=${RC} uptime=$(cut -d' ' -f1 /proc/uptime)s ===\"\n")
		return b.String(), nil
	}
	if spec.ExpectedActor == "" {
		return "", fmt.Errorf("ExpectedActor is required when JITConfig is set")
	}
	if !validActorRe.MatchString(spec.ExpectedActor) {
		return "", fmt.Errorf("invalid ExpectedActor %q", spec.ExpectedActor)
	}
	actorB64 := base64.StdEncoding.EncodeToString([]byte(spec.ExpectedActor))
	jitB64 := base64.StdEncoding.EncodeToString([]byte(spec.JITConfig))
	fmt.Fprintf(&b, "    VMX_EXPECTED_ACTOR=\"$(printf '%%s' '%s' | base64 -d)\"\n", actorB64)
	b.WriteString("    export VMX_EXPECTED_ACTOR\n")
	if spec.AllowPRTarget {
		b.WriteString("    export VMX_ALLOW_PR_TARGET=1\n")
	}
	b.WriteString("    export ACTIONS_RUNNER_HOOK_JOB_STARTED=/opt/vmx/job-started.sh\n")
	b.WriteString("    export RUNNER_ALLOW_RUNASROOT=1\n")
	fmt.Fprintf(&b, "    JIT_CFG=\"$(printf '%%s' '%s' | base64 -d)\"\n    RC=0\n", jitB64)
	b.WriteString("    /opt/actions-runner/run.sh --jitconfig \"${JIT_CFG}\" || RC=$?\n" + cacheClose)
	b.WriteString("    echo \"=== VMX_GUEST_EXIT code=${RC} uptime=$(cut -d' ' -f1 /proc/uptime)s ===\"\n")
	return b.String(), nil
}
