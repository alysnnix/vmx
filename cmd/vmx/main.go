package main

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"syscall"

	"github.com/alysnnix/vmx/internal/doctor"
)

var version = "0.5.0"

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	os.Exit(runCLI(ctx, os.Args[1:]))
}

func runCLI(ctx context.Context, args []string) int {
	if len(args) == 0 {
		printUsage()
		return 2
	}
	handlers := map[string]func() int{
		"version":   func() int { fmt.Printf("vmx %s\n", version); return 0 },
		"-v":        func() int { fmt.Printf("vmx %s\n", version); return 0 },
		"--version": func() int { fmt.Printf("vmx %s\n", version); return 0 },
		"doctor":    cmdDoctor,
		"image":     func() int { return cmdImage(ctx, args[1:]) },
		"setup":     func() int { return cmdSetup(ctx, args[1:]) },
		"init":      func() int { return cmdInit(args[1:]) },
		"list":      cmdList,
		"ls":        cmdList,
		"rm":        func() int { return cmdRM(args[1:]) },
		"delete":    func() int { return cmdRM(args[1:]) },
		"run":       func() int { return cmdRun(ctx, args[1:]) },
		"up":        func() int { return cmdUp(ctx, args[1:]) },
		"watch":     func() int { return cmdWatch(ctx, args[1:]) },
		"gc":        func() int { return cmdGC(args[1:]) },
		"logs":      func() int { return cmdLogs(args[1:]) },
		"service":   func() int { return cmdService(args[1:]) },
		"help":      func() int { printUsage(); return 0 },
		"-h":        func() int { printUsage(); return 0 },
		"--help":    func() int { printUsage(); return 0 },
	}
	if fn, ok := handlers[args[0]]; ok {
		return fn()
	}
	fmt.Fprintf(os.Stderr, "vmx: unknown command %q\n\n", args[0])
	printUsage()
	return 2
}

func printUsage() {
	fmt.Print(` __   ___ __ ___ __  __
 \ \ / / '_ ` + "`" + ` _ \ \ \/ /
  \ V /| | | | | |>  <
   \_/ |_| |_| |_/_/\_\

vmx - ephemeral local GitHub Actions runners in isolated microVMs

Usage:
  vmx doctor                   Check /dev/kvm and required host binaries
  vmx image pull [--force]     Download firmware and Ubuntu 24.04 base image
  vmx image build [--force]    Build runner image (Docker + Actions Runner + actor hook)
  vmx setup <repo-url>         Inspect repo and bake a dedicated microVM image for its CI
  vmx init [--solo] [--dry-run] Rewrite .github/workflows/*.yml runs-on lines to use vmx
  vmx list                     List all local VM images (base, runner, and repo images)
  vmx rm <name|--all>          Delete a local VM image by name or owner/repo
  vmx run [flags]              Boot a single disposable microVM for a command or JIT job
  vmx up [flags]               Start the local daemon connected to a vmx control plane
  vmx watch <repo> [flags]     Watch a GitHub repo directly (no server needed) and run jobs locally
  vmx gc [--all] [--dry-run]   Prune stale temp runs, old logs, and optionally repo images
  vmx logs [name] [--tail N]   List or print saved microVM job logs
  vmx service <action> [repo]  Manage systemd --user service (install|uninstall|status)
  vmx version                  Print vmx version
`)
}

func cmdDoctor() int {
	checks, _, err := doctor.Run()
	for _, c := range checks {
		status := "OK"
		if !c.OK {
			status = "MISSING"
		}
		fmt.Printf("[%-7s] %-18s %s\n", status, c.Name, c.Detail)
	}
	if err != nil {
		return 1
	}
	return 0
}
