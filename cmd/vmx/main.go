package main

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"syscall"

	"github.com/alysnnix/vmx/internal/doctor"
)

var version = "0.4.1"

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	if len(os.Args) < 2 {
		printUsage()
		os.Exit(2)
	}

	switch os.Args[1] {
	case "version", "-v", "--version":
		fmt.Printf("vmx %s\n", version)
	case "doctor":
		os.Exit(cmdDoctor())
	case "image":
		os.Exit(cmdImage(ctx, os.Args[2:]))
	case "setup":
		os.Exit(cmdSetup(ctx, os.Args[2:]))
	case "init":
		os.Exit(cmdInit(os.Args[2:]))
	case "list", "ls":
		os.Exit(cmdList())
	case "rm", "delete":
		os.Exit(cmdRM(os.Args[2:]))
	case "run":
		os.Exit(cmdRun(ctx, os.Args[2:]))
	case "up":
		os.Exit(cmdUp(ctx, os.Args[2:]))
	case "watch":
		os.Exit(cmdWatch(ctx, os.Args[2:]))
	case "help", "-h", "--help":
		printUsage()
	default:
		fmt.Fprintf(os.Stderr, "vmx: unknown command %q\n\n", os.Args[1])
		printUsage()
		os.Exit(2)
	}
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
