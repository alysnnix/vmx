package store

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"syscall"

	"github.com/alysnnix/vmx/internal/config"
)

// Remove deletes a local image by name (with or without .raw) or by owner/repo.
func Remove(paths config.Paths, target string) (string, error) {
	entries, err := List(paths)
	if err != nil {
		return "", err
	}
	needle := strings.TrimSuffix(strings.TrimSpace(target), ".raw")
	for _, e := range entries {
		if e.Name == needle || (e.Repo != "" && strings.EqualFold(e.Repo, needle)) {
			if err := os.Remove(e.Path); err != nil {
				return "", fmt.Errorf("remove %s: %w", e.Path, err)
			}
			_ = os.Remove(strings.TrimSuffix(e.Path, ".raw") + ".json")
			return e.Name, nil
		}
	}
	return "", fmt.Errorf("image %q not found (run 'vmx list' to see available images)", target)
}

// RemoveAll deletes all local VM images (including repo, runner, and base images).
func RemoveAll(paths config.Paths) ([]string, error) {
	entries, err := List(paths)
	if err != nil {
		return nil, err
	}
	var removed []string
	for _, e := range entries {
		if err := os.Remove(e.Path); err != nil && !os.IsNotExist(err) {
			return removed, fmt.Errorf("remove %s: %w", e.Path, err)
		}
		_ = os.Remove(strings.TrimSuffix(e.Path, ".raw") + ".json")
		removed = append(removed, e.Name)
	}
	return removed, nil
}

func buildEntry(paths config.Paths, de os.DirEntry) (Entry, bool) {
	fullPath := filepath.Join(paths.ImagesDir, de.Name())
	info, err := de.Info()
	if err != nil {
		return Entry{}, false
	}
	name := strings.TrimSuffix(de.Name(), ".raw")
	kind := classifyKind(paths, fullPath)
	e := Entry{
		Name: name, Kind: kind, Path: fullPath,
		ApparentMB: info.Size() / (1024 * 1024),
		OnDiskMB:   allocatedBytes(info) / (1024 * 1024),
		ModTime:    info.ModTime(),
	}
	if kind == "repo" {
		if raw, err := os.ReadFile(filepath.Join(paths.ImagesDir, name+".json")); err == nil {
			var meta RepoMeta
			if json.Unmarshal(raw, &meta) == nil {
				e.Repo, e.Stacks = meta.Repo, meta.Stacks
			}
		}
	}
	return e, true
}

func allocatedBytes(info os.FileInfo) int64 {
	if st, ok := info.Sys().(*syscall.Stat_t); ok {
		return st.Blocks * 512
	}
	return info.Size()
}

func classifyKind(paths config.Paths, fullPath string) string {
	switch fullPath {
	case paths.BaseImage:
		return "base"
	case paths.RunnerImage:
		return "runner"
	default:
		return "repo"
	}
}

func kindOrder(k string) int {
	switch k {
	case "repo":
		return 0
	case "runner":
		return 1
	case "base":
		return 2
	default:
		return 3
	}
}
