package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/alysnnix/vmx/internal/config"
	"github.com/alysnnix/vmx/internal/doctor"
	"github.com/alysnnix/vmx/internal/image"
	"github.com/alysnnix/vmx/internal/vm"
)

const version = "0.1.0-dev"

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
	case "run":
		os.Exit(cmdRun(ctx, os.Args[2:]))
	case "help", "-h", "--help":
		printUsage()
	default:
		fmt.Fprintf(os.Stderr, "vmx: unknown command %q\n\n", os.Args[1])
		printUsage()
		os.Exit(2)
	}
}

func printUsage() {
	fmt.Print(`vmx - ephemeral local GitHub Actions runners in isolated microVMs

Usage:
  vmx doctor                  Check /dev/kvm and required host binaries
  vmx image pull [--force]    Download firmware and Ubuntu 24.04 base image
  vmx image build [--force]   Build runner image (Docker + GitHub Actions Runner + actor hook)
  vmx run [flags]             Boot a disposable isolated microVM and run a command or JIT job
  vmx version                 Print vmx version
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

func cmdImage(ctx context.Context, args []string) int {
	if len(args) == 0 {
		fmt.Fprintln(os.Stderr, "usage: vmx image <pull|build> [flags]")
		return 2
	}

	paths, err := config.DefaultPaths()
	if err != nil {
		fmt.Fprintf(os.Stderr, "vmx: resolve data paths: %v\n", err)
		return 1
	}

	switch args[0] {
	case "pull":
		fs := flag.NewFlagSet("image pull", flag.ExitOnError)
		force := fs.Bool("force", false, "re-download firmware and base image")
		_ = fs.Parse(args[1:])

		_, tools, err := doctor.Run()
		if err != nil && tools.QemuImg == "" {
			fmt.Fprintf(os.Stderr, "vmx: qemu-img is required: %v\n", err)
			return 1
		}
		if err := image.Pull(ctx, paths, tools.QemuImg, *force, os.Stdout); err != nil {
			fmt.Fprintf(os.Stderr, "vmx: image pull failed: %v\n", err)
			return 1
		}
		return 0

	case "build":
		fs := flag.NewFlagSet("image build", flag.ExitOnError)
		force := fs.Bool("force", false, "rebuild runner image even if already present")
		runnerVer := fs.String("runner-version", config.DefaultRunnerVersion, "GitHub Actions Runner version")
		diskGB := fs.Int("disk", config.DefaultDiskGB, "runner image disk size in GiB")
		_ = fs.Parse(args[1:])

		_, tools, err := doctor.Run()
		if err != nil {
			fmt.Fprintf(os.Stderr, "vmx image build: host prerequisites missing (run 'vmx doctor'): %v\n", err)
			return 1
		}
		if err := image.Build(ctx, paths, tools, image.BuildOptions{
			RunnerVersion: *runnerVer,
			DiskGB:        *diskGB,
			Force:         *force,
		}, os.Stdout); err != nil {
			fmt.Fprintf(os.Stderr, "vmx image build failed: %v\n", err)
			return 1
		}
		return 0

	default:
		fmt.Fprintf(os.Stderr, "vmx image: unknown subcommand %q (expected pull or build)\n", args[0])
		return 2
	}
}

func cmdRun(ctx context.Context, args []string) int {
	fs := flag.NewFlagSet("run", flag.ExitOnError)
	vcpus := fs.Int("cpus", config.DefaultVCPUs, "number of vCPUs")
	memMB := fs.Int("mem", config.DefaultMemMB, "memory in MiB")
	diskGB := fs.Int("disk", config.DefaultDiskGB, "ephemeral disk size in GiB")
	timeout := fs.Duration("timeout", config.DefaultTimeout, "hard timeout for microVM execution")
	cmdStr := fs.String("cmd", "", "shell command to execute inside the microVM")
	jitCfg := fs.String("jit-config", "", "base64-encoded GitHub Actions JIT runner config")
	actor := fs.String("expected-actor", "", "required GitHub login when running a JIT job")
	verbose := fs.Bool("verbose", false, "print full serial console output")
	_ = fs.Parse(args)

	if *cmdStr == "" && *jitCfg == "" {
		fmt.Fprintln(os.Stderr, "vmx run: either --cmd or --jit-config is required")
		return 2
	}

	_, tools, err := doctor.Run()
	if err != nil {
		fmt.Fprintf(os.Stderr, "vmx run: host prerequisites missing (run 'vmx doctor'): %v\n", err)
		return 1
	}
	paths, err := config.DefaultPaths()
	if err != nil {
		fmt.Fprintf(os.Stderr, "vmx run: %v\n", err)
		return 1
	}

	res, err := vm.Run(ctx, paths, tools, vm.Options{
		VCPUs:         *vcpus,
		MemMB:         *memMB,
		DiskGB:        *diskGB,
		Timeout:       *timeout,
		Command:       *cmdStr,
		JITConfig:     *jitCfg,
		ExpectedActor: *actor,
	}, os.Stdout)

	if *verbose {
		fmt.Print(res.SerialLog)
	} else {
		for _, line := range strings.Split(res.SerialLog, "\n") {
			if strings.Contains(line, "cloud-init") && (strings.Contains(line, "VMX_") || strings.Contains(line, "vmx")) {
				fmt.Println(strings.TrimRight(line, "\r"))
			}
		}
	}

	if err != nil {
		fmt.Fprintf(os.Stderr, "vmx run: %v (duration=%s)\n", err, res.Duration.Round(time.Millisecond))
		return 1
	}
	fmt.Printf("[vmx] done exit=%d duration=%s\n", res.ExitCode, res.Duration.Round(time.Millisecond))
	if res.ExitCode != 0 {
		return res.ExitCode
	}
	return 0
}
