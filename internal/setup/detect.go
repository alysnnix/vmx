package setup

import (
	"fmt"
	"net/url"
	"strings"
)

// Stack describes the toolchains detected in a GitHub repository.
type Stack struct {
	Go, Node, Pnpm, Bun, Yarn, Rust, Python, Docker bool
}

// Names returns a human-readable list of detected stack tags.
func (s Stack) Names() []string {
	pairs := []struct {
		on   bool
		name string
	}{
		{s.Go, "go"}, {s.Node, "node"}, {s.Pnpm, "pnpm"}, {s.Bun, "bun"},
		{s.Yarn, "yarn"}, {s.Rust, "rust"}, {s.Python, "python"}, {s.Docker, "docker"},
	}
	var out []string
	for _, p := range pairs {
		if p.on {
			out = append(out, p.name)
		}
	}
	if len(out) == 0 {
		return []string{"base"}
	}
	return out
}

// ParseRepoURL parses "https://github.com/owner/repo", "git@github.com:owner/repo.git", or "owner/repo".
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
	s = strings.Trim(strings.TrimSuffix(s, ".git"), "/")
	parts := strings.Split(s, "/")
	if len(parts) != 2 || !isValidSegment(parts[0]) || !isValidSegment(parts[1]) {
		return "", "", fmt.Errorf("could not parse owner/repo from %q", input)
	}
	return parts[0], parts[1], nil
}

func isValidSegment(s string) bool {
	if s == "" || s == "." || s == ".." || strings.Contains(s, "..") {
		return false
	}
	for _, r := range s {
		if !((r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '-' || r == '_' || r == '.') {
			return false
		}
	}
	return true
}

// DetectStack inspects root filenames and workflow YAML contents.
func DetectStack(rootFiles []string, workflows []string) Stack {
	var st Stack
	detectFromFiles(&st, rootFiles)
	detectFromWorkflows(&st, workflows)
	return st
}

func detectFromFiles(st *Stack, rootFiles []string) {
	for _, f := range rootFiles {
		switch strings.ToLower(f) {
		case "go.mod":
			st.Go = true
		case "package.json":
			st.Node = true
		case "pnpm-lock.yaml":
			st.Node, st.Pnpm = true, true
		case "bun.lock", "bun.lockb":
			st.Node, st.Bun = true, true
		case "yarn.lock":
			st.Node, st.Yarn = true, true
		case "cargo.toml":
			st.Rust = true
		case "pyproject.toml", "requirements.txt", "setup.py":
			st.Python = true
		case "dockerfile", "docker-compose.yml", "compose.yml":
			st.Docker = true
		}
	}
}

func detectFromWorkflows(st *Stack, workflows []string) {
	for _, wf := range workflows {
		low := strings.ToLower(wf)
		st.Go = st.Go || strings.Contains(low, "setup-go") || strings.Contains(low, "go test")
		st.Node = st.Node || strings.Contains(low, "setup-node") || strings.Contains(low, "npm ")
		if strings.Contains(low, "pnpm") {
			st.Node, st.Pnpm = true, true
		}
		if strings.Contains(low, "setup-bun") || strings.Contains(low, "bun ") {
			st.Node, st.Bun = true, true
		}
		st.Python = st.Python || strings.Contains(low, "setup-python") || strings.Contains(low, "pytest")
		st.Rust = st.Rust || strings.Contains(low, "cargo ") || strings.Contains(low, "rust-toolchain")
		st.Docker = st.Docker || strings.Contains(low, "docker build") || strings.Contains(low, "services:")
	}
}
