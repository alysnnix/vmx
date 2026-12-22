package ux

import (
	"cmp"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/alysnnix/vmx/internal/config"
)

// CmdRunner executes systemctl commands (overridable in tests).
type CmdRunner func(name string, args ...string) ([]byte, error)

// ServiceOptions configures systemd --user unit generation.
type ServiceOptions struct {
	UnitDir   string
	Binary    string
	Repo      string
	ExtraArgs []string
	Run       CmdRunner
}

func defaultRunner(name string, args ...string) ([]byte, error) {
	return exec.Command(name, args...).CombinedOutput()
}

// UnitName returns the deterministic systemd unit name for a repository.
func UnitName(repo string) (string, error) {
	slug := sanitizeSlug(repo)
	if slug == "" {
		return "", fmt.Errorf("invalid repository %q", repo)
	}
	return "vmx-watch-" + slug + ".service", nil
}

// RenderUnit builds the systemd --user unit file content for vmx watch.
func RenderUnit(binary, repo string, extraArgs []string) string {
	args := append(append([]string{binary, "watch"}, extraArgs...), repo)
	return fmt.Sprintf("[Unit]\nDescription=vmx local microVM runner for %s\nAfter=network-online.target\n\n[Service]\nType=simple\nExecStart=%s\nRestart=on-failure\nRestartSec=5s\n%s\n[Install]\nWantedBy=default.target\n", repo, strings.Join(args, " "), config.UnitEnvironment())
}

// InstallService writes the systemd --user unit and enables it.
func InstallService(opts ServiceOptions) (string, error) {
	unit, err := UnitName(opts.Repo)
	if err != nil {
		return "", err
	}
	if err := os.MkdirAll(opts.UnitDir, 0o755); err != nil {
		return "", err
	}
	path := filepath.Join(opts.UnitDir, unit)
	if err := os.WriteFile(path, []byte(RenderUnit(cmp.Or(opts.Binary, "vmx"), opts.Repo, opts.ExtraArgs)), 0o644); err != nil {
		return "", err
	}
	run := opts.Run
	if run == nil {
		run = defaultRunner
	}
	if out, err := run("systemctl", "--user", "daemon-reload"); err != nil {
		return path, fmt.Errorf("daemon-reload: %v (%s)", err, strings.TrimSpace(string(out)))
	}
	if out, err := run("systemctl", "--user", "enable", "--now", unit); err != nil {
		return path, fmt.Errorf("enable %s: %v (%s)", unit, err, strings.TrimSpace(string(out)))
	}
	return path, nil
}

// UninstallService stops, disables, and removes the systemd --user unit.
func UninstallService(opts ServiceOptions) (string, error) {
	unit, err := UnitName(opts.Repo)
	if err != nil {
		return "", err
	}
	run := opts.Run
	if run == nil {
		run = defaultRunner
	}
	_, _ = run("systemctl", "--user", "disable", "--now", unit)
	path := filepath.Join(opts.UnitDir, unit)
	if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
		return path, err
	}
	_, _ = run("systemctl", "--user", "daemon-reload")
	return path, nil
}

// ListServices lists installed vmx-watch-*.service units in unitDir.
func ListServices(unitDir string) ([]string, error) {
	entries, err := os.ReadDir(unitDir)
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var out []string
	for _, e := range entries {
		if !e.IsDir() && strings.HasPrefix(e.Name(), "vmx-watch-") && strings.HasSuffix(e.Name(), ".service") {
			out = append(out, e.Name())
		}
	}
	return out, nil
}

func sanitizeSlug(raw string) string {
	raw = strings.TrimSuffix(strings.TrimPrefix(strings.TrimPrefix(strings.TrimSpace(strings.ToLower(raw)), "https://github.com/"), "http://github.com/"), ".git")
	var b strings.Builder
	for _, r := range raw {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
		} else if r == '/' || r == '-' || r == '_' || r == '.' {
			b.WriteByte('-')
		}
	}
	return strings.Trim(b.String(), "-")
}
