package ux

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// LogEntry describes a saved microVM job log.
type LogEntry struct {
	Name    string
	Path    string
	Size    int64
	ModTime time.Time
}

// SaveLog writes a job's serial output into logsDir with a timestamped name.
func SaveLog(logsDir, label, content string, now time.Time) (string, error) {
	if err := os.MkdirAll(logsDir, 0o755); err != nil {
		return "", err
	}
	if now.IsZero() {
		now = time.Now().UTC()
	}
	safe := sanitizeSlug(label)
	if safe == "" {
		safe = "run"
	}
	name := fmt.Sprintf("%s-%s.log", now.UTC().Format("20060102-150405"), safe)
	full := filepath.Join(logsDir, name)
	if err := os.WriteFile(full, []byte(content), 0o600); err != nil {
		return "", err
	}
	return full, nil
}

// ListLogs returns saved job logs sorted newest first.
func ListLogs(logsDir string) ([]LogEntry, error) {
	entries, err := os.ReadDir(logsDir)
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var out []LogEntry
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".log") {
			continue
		}
		info, err := e.Info()
		if err != nil {
			continue
		}
		out = append(out, LogEntry{
			Name:    e.Name(),
			Path:    filepath.Join(logsDir, e.Name()),
			Size:    info.Size(),
			ModTime: info.ModTime(),
		})
	}
	sort.Slice(out, func(i, j int) bool {
		if !out[i].ModTime.Equal(out[j].ModTime) {
			return out[i].ModTime.After(out[j].ModTime)
		}
		return out[i].Name > out[j].Name
	})
	return out, nil
}

// ReadLog reads the named log (or latest if name is empty) from logsDir,
// optionally returning only the last tailLines lines.
func ReadLog(logsDir, name string, tailLines int) (string, string, error) {
	var target string
	if strings.TrimSpace(name) == "" {
		list, err := ListLogs(logsDir)
		if err != nil {
			return "", "", err
		}
		if len(list) == 0 {
			return "", "", fmt.Errorf("no logs found in %s", logsDir)
		}
		target = list[0].Path
	} else {
		clean := filepath.Base(strings.TrimSpace(name))
		if !strings.HasSuffix(clean, ".log") {
			clean += ".log"
		}
		target = filepath.Join(logsDir, clean)
	}
	raw, err := os.ReadFile(target)
	if err != nil {
		return "", "", err
	}
	text := string(raw)
	if tailLines > 0 {
		lines := strings.Split(strings.TrimRight(text, "\n"), "\n")
		if len(lines) > tailLines {
			lines = lines[len(lines)-tailLines:]
		}
		text = strings.Join(lines, "\n") + "\n"
	}
	return filepath.Base(target), text, nil
}

func pathSize(root string) int64 {
	var total int64
	_ = filepath.Walk(root, func(_ string, info os.FileInfo, err error) error {
		if err == nil && !info.IsDir() {
			total += info.Size()
		}
		return nil
	})
	return total
}
