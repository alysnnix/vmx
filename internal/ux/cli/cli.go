package cli

import (
	"flag"
	"fmt"
	"io"
	"os"
	"time"

	"github.com/alysnnix/vmx/internal/config"
	"github.com/alysnnix/vmx/internal/ux"
)

// RunGC parses flags and runs garbage collection.
func RunGC(paths config.Paths, tmpDir string, args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("gc", flag.ContinueOnError)
	fs.SetOutput(stderr)
	all := fs.Bool("all", false, "also remove all logs, temp dirs, baked repo images, and dependency caches")
	dryRun := fs.Bool("dry-run", false, "show what would be removed without deleting")
	maxAge := fs.Duration("max-age", 7*24*time.Hour, "delete logs older than this duration")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	res, err := ux.RunGC(ux.GCOptions{
		TmpDir: tmpDir, LogsDir: paths.LogsDir, ImagesDir: paths.ImagesDir, CacheDir: paths.CacheDir,
		MaxAge: *maxAge, All: *all, DryRun: *dryRun,
	})
	if err != nil {
		fmt.Fprintf(stderr, "vmx gc: %v\n", err)
		return 1
	}
	verb := "Removed"
	if *dryRun {
		verb = "Would remove"
	}
	fmt.Fprintf(stdout, "%s %d item(s) (%.2f MiB).\n", verb, len(res.Removed), float64(res.Bytes)/(1024*1024))
	return 0
}

// RunLogs parses flags and lists or prints saved job logs.
func RunLogs(paths config.Paths, args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("logs", flag.ContinueOnError)
	fs.SetOutput(stderr)
	tail := fs.Int("tail", 80, "number of trailing lines to display (0 for all)")
	list := fs.Bool("list", false, "list saved log files")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if *list {
		entries, err := ux.ListLogs(paths.LogsDir)
		if err != nil {
			fmt.Fprintf(stderr, "vmx logs: %v\n", err)
			return 1
		}
		for _, e := range entries {
			fmt.Fprintf(stdout, "%-36s %8d B  %s\n", e.Name, e.Size, e.ModTime.Format(time.RFC3339))
		}
		return 0
	}
	name, body, err := ux.ReadLog(paths.LogsDir, fs.Arg(0), *tail)
	if err != nil {
		fmt.Fprintf(stderr, "vmx logs: %v\n", err)
		return 1
	}
	fmt.Fprintf(stdout, "==> %s <==\n%s", name, body)
	return 0
}

// RunService executes install, uninstall, or status for systemd --user units.
func RunService(unitDir, bin string, run ux.CmdRunner, args []string, stdout, stderr io.Writer) int {
	if len(args) < 1 {
		fmt.Fprintln(stderr, "usage: vmx service <install|uninstall|status> [repo] [watch flags...]")
		return 2
	}
	switch args[0] {
	case "install":
		if len(args) < 2 {
			fmt.Fprintln(stderr, "usage: vmx service install <repo> [watch flags...]")
			return 2
		}
		p, err := ux.InstallService(ux.ServiceOptions{UnitDir: unitDir, Binary: bin, Repo: args[1], ExtraArgs: args[2:], Run: run})
		if err != nil {
			fmt.Fprintf(stderr, "vmx service install: %v\n", err)
			return 1
		}
		fmt.Fprintf(stdout, "Installed and started %s\n", p)
	case "uninstall":
		if len(args) < 2 {
			fmt.Fprintln(stderr, "usage: vmx service uninstall <repo>")
			return 2
		}
		p, err := ux.UninstallService(ux.ServiceOptions{UnitDir: unitDir, Repo: args[1], Run: run})
		if err != nil {
			fmt.Fprintf(stderr, "vmx service uninstall: %v\n", err)
			return 1
		}
		fmt.Fprintf(stdout, "Removed %s\n", p)
	case "status":
		units, err := ux.ListServices(unitDir)
		if err != nil {
			fmt.Fprintf(stderr, "vmx service status: %v\n", err)
			return 1
		}
		for _, u := range units {
			fmt.Fprintln(stdout, u)
		}
	default:
		fmt.Fprintf(stderr, "vmx service: unknown action %q\n", args[0])
		return 2
	}
	return 0
}

var _ = os.Stdout
