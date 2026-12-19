package setup

import (
	"fmt"
	"strings"
)

// ProvisionScript generates bash commands to pre-bake the detected stack
// on top of the vmx-runner Ubuntu 24.04 image.
func ProvisionScript(fullRepo string, st Stack) string {
	var b strings.Builder
	b.WriteString("set -euo pipefail\nexport DEBIAN_FRONTEND=noninteractive\n")
	fmt.Fprintf(&b, "echo \"[vmx-setup] provisioning image for %s (stacks: %s)\"\n", fullRepo, strings.Join(st.Names(), ", "))

	needsApt := st.Go || st.Node || st.Python
	if needsApt {
		b.WriteString("apt-get update -qq\n")
	}
	if st.Go {
		b.WriteString("curl -fsSL https://go.dev/dl/go1.24.2.linux-amd64.tar.gz | tar -C /usr/local -xz\n")
		b.WriteString("ln -sf /usr/local/go/bin/go /usr/local/bin/go\nln -sf /usr/local/go/bin/gofmt /usr/local/bin/gofmt\n")
	}
	if st.Node {
		b.WriteString("curl -fsSL https://deb.nodesource.com/setup_22.x | bash - >/dev/null 2>&1\n")
		b.WriteString("apt-get install -y -qq nodejs >/dev/null\n")
	}
	if st.Pnpm {
		b.WriteString("corepack enable && corepack prepare pnpm@latest --activate >/dev/null 2>&1 || npm install -g pnpm >/dev/null\n")
	}
	if st.Yarn {
		b.WriteString("corepack enable && corepack prepare yarn@stable --activate >/dev/null 2>&1 || npm install -g yarn >/dev/null\n")
	}
	if st.Bun {
		b.WriteString("curl -fsSL https://bun.sh/install | BUN_INSTALL=/usr/local bash >/dev/null 2>&1\n")
	}
	if st.Python {
		b.WriteString("apt-get install -y -qq python3 python3-pip python3-venv >/dev/null\n")
	}
	if st.Rust {
		b.WriteString("curl --proto '=https' --tlsv1.2 -sSf https://sh.rustup.rs | RUSTUP_HOME=/usr/local/rustup CARGO_HOME=/usr/local/cargo sh -s -- -y --profile minimal >/dev/null 2>&1\n")
		b.WriteString("ln -sf /usr/local/cargo/bin/* /usr/local/bin/\n")
	}
	if needsApt {
		b.WriteString("apt-get clean && rm -rf /var/lib/apt/lists/*\n")
	}
	b.WriteString("cloud-init clean --logs --machine-id\nsync\n")
	fmt.Fprintf(&b, "echo \"=== VMX_SETUP_OK repo=%s ===\"\n", fullRepo)
	return b.String()
}
