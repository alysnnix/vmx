package setup

import (
	"fmt"
	"net/url"
	"strings"
)

// Stack describes the toolchains detected in a GitHub repository.
type Stack struct {
	Go     bool
	Node   bool
	Pnpm   bool
	Bun    bool
	Yarn   bool
	Rust   bool
	Python bool
	Docker bool
}

// Names returns a human-readable list of detected stack tags.
func (s Stack) Names() []string {
	var out []string
	if s.Go {
		out = append(out, "go")
	}
	if s.Node {
		out = append(out, "node")
	}
	if s.Pnpm {
		out = append(out, "pnpm")
	}
	if s.Bun {
		out = append(out, "bun")
	}
	if s.Yarn {
		out = append(out, "yarn")
	}
	if s.Rust {
		out = append(out, "rust")
	}
	if s.Python {
		out = append(out, "python")
	}
	if s.Docker {
		out = append(out, "docker")
	}
	if len(out) == 0 {
		out = append(out, "base")
	}
	return out
}

// ParseRepoURL parses inputs like "https://github.com/owner/repo",
// "git@github.com:owner/repo.git", or "owner/repo".
func ParseRepoURL(input string) (owner, repo string, err error) {
	s := strings.TrimSpace(input)
	if s == "" {
		return "", "", fmt.Errorf("repository URL or owner/repo is required")
	}

	if strings.HasPrefix(s, "git@github.com:") {
		s = strings.TrimPrefix(s, "git@github.com:")
	} else if strings.Contains(s, "://") {
		u, parseErr := url.Parse(s)
		if parseErr != nil {
			return "", "", fmt.Errorf("invalid repository URL %q: %w", input, parseErr)
		}
		if !strings.EqualFold(u.Host, "github.com") {
			return "", "", fmt.Errorf("only github.com repositories are supported (got %q)", u.Host)
		}
		s = strings.TrimPrefix(u.Path, "/")
	}

	s = strings.TrimSuffix(s, ".git")
	s = strings.Trim(s, "/")
	parts := strings.Split(s, "/")
	if len(parts) < 2 || parts[0] == "" || parts[1] == "" {
		return "", "", fmt.Errorf("could not parse owner/repo from %q", input)
	}
	return parts[0], parts[1], nil
}

// DetectStack inspects root filenames and workflow YAML contents to infer
// which runtimes should be pre-baked into the repo's microVM image.
func DetectStack(rootFiles []string, workflows []string) Stack {
	var st Stack
	fileSet := make(map[string]bool, len(rootFiles))
	for _, f := range rootFiles {
		fileSet[strings.ToLower(f)] = true
	}

	if fileSet["go.mod"] {
		st.Go = true
	}
	if fileSet["package.json"] {
		st.Node = true
	}
	if fileSet["pnpm-lock.yaml"] {
		st.Node = true
		st.Pnpm = true
	}
	if fileSet["bun.lock"] || fileSet["bun.lockb"] {
		st.Node = true
		st.Bun = true
	}
	if fileSet["yarn.lock"] {
		st.Node = true
		st.Yarn = true
	}
	if fileSet["cargo.toml"] {
		st.Rust = true
	}
	if fileSet["pyproject.toml"] || fileSet["requirements.txt"] || fileSet["setup.py"] {
		st.Python = true
	}
	if fileSet["dockerfile"] || fileSet["docker-compose.yml"] || fileSet["compose.yml"] {
		st.Docker = true
	}

	for _, wf := range workflows {
		low := strings.ToLower(wf)
		if strings.Contains(low, "setup-go") || strings.Contains(low, "go test") {
			st.Go = true
		}
		if strings.Contains(low, "setup-node") || strings.Contains(low, "npm ") {
			st.Node = true
		}
		if strings.Contains(low, "pnpm") {
			st.Node = true
			st.Pnpm = true
		}
		if strings.Contains(low, "setup-bun") || strings.Contains(low, "bun ") {
			st.Node = true
			st.Bun = true
		}
		if strings.Contains(low, "setup-python") || strings.Contains(low, "pytest") {
			st.Python = true
		}
		if strings.Contains(low, "cargo ") || strings.Contains(low, "rust-toolchain") {
			st.Rust = true
		}
		if strings.Contains(low, "docker build") || strings.Contains(low, "services:") {
			st.Docker = true
		}
	}

	return st
}

// ProvisionScript generates the bash commands to pre-bake the detected stack
// on top of the vmx-runner Ubuntu 24.04 image.
func ProvisionScript(fullRepo string, st Stack) string {
	var b strings.Builder
	b.WriteString("set -euo pipefail\n")
	b.WriteString("export DEBIAN_FRONTEND=noninteractive\n")
	fmt.Fprintf(&b, "echo \"[vmx-setup] provisioning image for %s (stacks: %s)\"\n", fullRepo, strings.Join(st.Names(), ", "))

	needsApt := st.Go || st.Node || st.Python
	if needsApt {
		b.WriteString("apt-get update -qq\n")
	}
	if st.Go {
		b.WriteString("echo \"[vmx-setup] installing Go...\"\n")
		b.WriteString("curl -fsSL https://go.dev/dl/go1.24.2.linux-amd64.tar.gz | tar -C /usr/local -xz\n")
		b.WriteString("ln -sf /usr/local/go/bin/go /usr/local/bin/go\n")
		b.WriteString("ln -sf /usr/local/go/bin/gofmt /usr/local/bin/gofmt\n")
	}
	if st.Node {
		b.WriteString("echo \"[vmx-setup] installing Node.js 22 LTS...\"\n")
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
		b.WriteString("echo \"[vmx-setup] installing Python 3 + pip + venv...\"\n")
		b.WriteString("apt-get install -y -qq python3 python3-pip python3-venv >/dev/null\n")
	}
	if st.Rust {
		b.WriteString("echo \"[vmx-setup] installing Rust toolchain...\"\n")
		b.WriteString("curl --proto '=https' --tlsv1.2 -sSf https://sh.rustup.rs | RUSTUP_HOME=/usr/local/rustup CARGO_HOME=/usr/local/cargo sh -s -- -y --profile minimal >/dev/null 2>&1\n")
		b.WriteString("ln -sf /usr/local/cargo/bin/* /usr/local/bin/\n")
	}
	if needsApt {
		b.WriteString("apt-get clean && rm -rf /var/lib/apt/lists/*\n")
	}
	b.WriteString("cloud-init clean --logs --machine-id\n")
	b.WriteString("sync\n")
	fmt.Fprintf(&b, "echo \"=== VMX_SETUP_OK repo=%s ===\"\n", fullRepo)
	return b.String()
}
