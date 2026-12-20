package initwf

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

const (
	// ExprMultiDev routes each developer's jobs to their own local machine with fallback.
	ExprMultiDev = "${{ vars[format('VMX_{0}', github.actor)] || 'ubuntu-latest' }}"
	// ExprSolo routes jobs to the active solo runner variable with fallback.
	ExprSolo = "${{ vars.VMX_RUNNER || 'ubuntu-latest' }}"
)

var runsOnRe = regexp.MustCompile(`^(\s*runs-on:\s*)(.+?)(\s*(?:#.*)?)$`)

// Result summarizes what Run did to a single workflow file.
type Result struct {
	Path    string
	Changed bool
	Lines   int
}

// TargetExpr returns the runs-on expression for solo or multi-dev mode.
func TargetExpr(solo bool) string {
	if solo {
		return ExprSolo
	}
	return ExprMultiDev
}

// RewriteWorkflow rewrites eligible runs-on lines in a GitHub Actions workflow YAML.
func RewriteWorkflow(content string, solo bool) (string, int) {
	target := TargetExpr(solo)
	lines := strings.Split(content, "\n")
	changed := 0
	for i, line := range lines {
		m := runsOnRe.FindStringSubmatch(line)
		if m == nil {
			continue
		}
		val := strings.TrimSpace(m[2])
		if !isEligibleRunsOn(val) || val == target {
			continue
		}
		lines[i] = m[1] + target + m[3]
		changed++
	}
	return strings.Join(lines, "\n"), changed
}

func isEligibleRunsOn(val string) bool {
	unquoted := strings.Trim(val, `"'`)
	switch unquoted {
	case "ubuntu-latest", "ubuntu-24.04", "ubuntu-22.04":
		return true
	}
	return strings.Contains(val, "vars.VMX_ONLINE") ||
		strings.Contains(val, "vars.VMX_RUNNER") ||
		strings.Contains(val, "format('VMX_{0}'")
}

// Run scans .github/workflows in dir and rewrites eligible runs-on lines.
func Run(dir string, solo, dryRun bool) ([]Result, error) {
	wfDir := filepath.Join(dir, ".github", "workflows")
	entries, err := os.ReadDir(wfDir)
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", wfDir, err)
	}
	var results []Result
	for _, e := range entries {
		if e.IsDir() || e.Type()&os.ModeSymlink != 0 {
			continue
		}
		ext := strings.ToLower(filepath.Ext(e.Name()))
		if ext != ".yml" && ext != ".yaml" {
			continue
		}
		p := filepath.Join(wfDir, e.Name())
		info, err := os.Lstat(p)
		if err != nil || !info.Mode().IsRegular() {
			continue
		}
		raw, err := os.ReadFile(p)
		if err != nil {
			return nil, err
		}
		updated, n := RewriteWorkflow(string(raw), solo)
		if n > 0 && !dryRun {
			if err := os.WriteFile(p, []byte(updated), info.Mode().Perm()); err != nil {
				return nil, err
			}
		}
		results = append(results, Result{Path: p, Changed: n > 0, Lines: n})
	}
	sort.Slice(results, func(i, j int) bool { return results[i].Path < results[j].Path })
	return results, nil
}
