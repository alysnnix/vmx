package doctor

import (
	"fmt"
	"os"
	"os/exec"
)

// Check represents the outcome of a single host prerequisite check.
type Check struct {
	Name   string
	OK     bool
	Detail string
}

// ToolPaths stores resolved absolute paths for host binaries needed by vmx.
type ToolPaths struct {
	CloudHypervisor string
	Pasta           string
	Nft             string
	Xorriso         string
	QemuImg         string
}

// Run checks /dev/kvm access and all required host binaries.
func Run() ([]Check, ToolPaths, error) {
	var checks []Check
	var tools ToolPaths

	// Check /dev/kvm read/write access.
	f, err := os.OpenFile("/dev/kvm", os.O_RDWR, 0)
	if err != nil {
		checks = append(checks, Check{
			Name:   "/dev/kvm",
			OK:     false,
			Detail: fmt.Sprintf("cannot open read-write: %v (add user to kvm group)", err),
		})
	} else {
		_ = f.Close()
		checks = append(checks, Check{
			Name:   "/dev/kvm",
			OK:     true,
			Detail: "accessible read-write",
		})
	}

	lookups := []struct {
		name   string
		envKey string
		dest   *string
	}{
		{"cloud-hypervisor", "VMX_CH_BIN", &tools.CloudHypervisor},
		{"pasta", "VMX_PASTA_BIN", &tools.Pasta},
		{"nft", "VMX_NFT_BIN", &tools.Nft},
		{"xorriso", "VMX_XORRISO_BIN", &tools.Xorriso},
		{"qemu-img", "VMX_QEMU_IMG_BIN", &tools.QemuImg},
	}

	allOK := checks[0].OK
	for _, l := range lookups {
		p, err := resolveTool(l.name, l.envKey)
		if err != nil {
			allOK = false
			checks = append(checks, Check{
				Name:   l.name,
				OK:     false,
				Detail: fmt.Sprintf("not found in PATH (or set %s)", l.envKey),
			})
			continue
		}
		*l.dest = p
		checks = append(checks, Check{
			Name:   l.name,
			OK:     true,
			Detail: p,
		})
	}

	if !allOK {
		return checks, tools, fmt.Errorf("one or more host prerequisites are missing")
	}
	return checks, tools, nil
}

func resolveTool(name, envKey string) (string, error) {
	if override := os.Getenv(envKey); override != "" {
		if _, err := os.Stat(override); err != nil {
			return "", err
		}
		return override, nil
	}
	return exec.LookPath(name)
}
