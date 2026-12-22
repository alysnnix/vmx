package main

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"

	"github.com/alysnnix/vmx/internal/config"
	"github.com/alysnnix/vmx/internal/initwf"
	uxcli "github.com/alysnnix/vmx/internal/ux/cli"
)

func cmdInit(args []string) int {
	fs := flag.NewFlagSet("init", flag.ExitOnError)
	solo := fs.Bool("solo", false, "use the shorter solo-repo expression (vars.VMX_RUNNER)")
	dryRun := fs.Bool("dry-run", false, "show which workflow files would change without writing")
	dir := fs.String("dir", ".", "repository root directory containing .github/workflows")
	_ = fs.Parse(args)

	results, err := initwf.Run(*dir, *solo, *dryRun)
	if err != nil {
		fmt.Fprintf(os.Stderr, "vmx init: %v\n", err)
		return 1
	}
	if len(results) == 0 {
		fmt.Println("No workflow files found in .github/workflows.")
		return 0
	}

	updated := 0
	for _, r := range results {
		if r.Changed {
			updated++
			verb := "updated"
			if *dryRun {
				verb = "would update"
			}
			fmt.Printf("  %-12s %s (%d runs-on line(s))\n", verb, r.Path, r.Lines)
		} else {
			fmt.Printf("  %-12s %s\n", "unchanged", r.Path)
		}
	}
	fmt.Printf("\nExpression: runs-on: %s\n", initwf.TargetExpr(*solo))
	if updated > 0 && !*dryRun {
		fmt.Println("Commit the updated workflow(s) and run 'vmx watch <owner/repo>'.")
	}
	return 0
}

func cmdGC(args []string) int {
	paths, err := config.DefaultPaths()
	if err != nil {
		fmt.Fprintf(os.Stderr, "vmx gc: %v\n", err)
		return 1
	}
	return uxcli.RunGC(paths, paths.RunsDir, args, os.Stdout, os.Stderr)
}

func cmdLogs(args []string) int {
	paths, err := config.DefaultPaths()
	if err != nil {
		fmt.Fprintf(os.Stderr, "vmx logs: %v\n", err)
		return 1
	}
	return uxcli.RunLogs(paths, args, os.Stdout, os.Stderr)
}

func cmdService(args []string) int {
	home, _ := os.UserHomeDir()
	bin, _ := os.Executable()
	return uxcli.RunService(filepath.Join(home, ".config", "systemd", "user"), bin, nil, args, os.Stdout, os.Stderr)
}
