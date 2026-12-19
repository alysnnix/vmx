package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"time"

	"github.com/alysnnix/vmx/internal/config"
	"github.com/alysnnix/vmx/internal/daemon"
	"github.com/alysnnix/vmx/internal/doctor"
	"github.com/alysnnix/vmx/internal/vm"
)

func cmdRun(ctx context.Context, args []string) int {
	fs := flag.NewFlagSet("run", flag.ExitOnError)
	vcpus := fs.Int("cpus", config.DefaultVCPUs, "number of vCPUs")
	memMB := fs.Int("mem", config.DefaultMemMB, "memory in MiB")
	diskGB := fs.Int("disk", config.DefaultDiskGB, "ephemeral disk size in GiB")
	timeout := fs.Duration("timeout", config.DefaultTimeout, "hard timeout")
	repo := fs.String("repo", "", "optional owner/repo for dedicated setup image")
	cmdStr := fs.String("cmd", "", "shell command to execute inside the microVM")
	jitCfg := fs.String("jit-config", "", "base64-encoded JIT runner config")
	actor := fs.String("expected-actor", "", "required GitHub login for JIT job")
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
		VCPUs: *vcpus, MemMB: *memMB, DiskGB: *diskGB, Timeout: *timeout,
		Repo: *repo, Command: *cmdStr, JITConfig: *jitCfg, ExpectedActor: *actor,
	}, os.Stdout)
	printRunLogs(res.SerialLog, *verbose)
	if err != nil {
		fmt.Fprintf(os.Stderr, "vmx run: %v (duration=%s)\n", err, res.Duration.Round(time.Millisecond))
		return 1
	}
	fmt.Printf("[vmx] done exit=%d duration=%s\n", res.ExitCode, res.Duration.Round(time.Millisecond))
	return res.ExitCode
}

func printRunLogs(serial string, verbose bool) {
	if verbose {
		fmt.Print(serial)
		return
	}
	for _, line := range strings.Split(serial, "\n") {
		if strings.Contains(line, "cloud-init") && (strings.Contains(line, "VMX_") || strings.Contains(line, "vmx")) {
			fmt.Println(strings.TrimRight(line, "\r"))
		}
	}
}

func cmdUp(ctx context.Context, args []string) int {
	fs := flag.NewFlagSet("up", flag.ExitOnError)
	serverURL := fs.String("server", os.Getenv("VMX_SERVER_URL"), "control plane URL")
	authToken := fs.String("token", os.Getenv("VMX_AUTH_TOKEN"), "control plane auth token")
	login := fs.String("login", os.Getenv("VMX_LOGIN"), "your GitHub username")
	maxJobs := fs.Int("max-jobs", 1, "maximum concurrent microVMs")
	vcpus := fs.Int("cpus", config.DefaultVCPUs, "vCPUs per microVM")
	memMB := fs.Int("mem", config.DefaultMemMB, "memory in MiB per microVM")
	diskGB := fs.Int("disk", config.DefaultDiskGB, "ephemeral disk size in GiB")
	_ = fs.Parse(args)

	ghLogin := *login
	if ghLogin == "" {
		if out, err := exec.CommandContext(ctx, "gh", "api", "user", "--jq", ".login").Output(); err == nil {
			ghLogin = strings.TrimSpace(string(out))
		}
	}
	_, tools, err := doctor.Run()
	if err != nil {
		fmt.Fprintf(os.Stderr, "vmx up: host prerequisites missing (run 'vmx doctor'): %v\n", err)
		return 1
	}
	paths, err := config.DefaultPaths()
	if err != nil {
		fmt.Fprintf(os.Stderr, "vmx up: %v\n", err)
		return 1
	}
	err = daemon.Run(ctx, paths, tools, daemon.Config{
		ServerURL: *serverURL, AuthToken: *authToken, Login: ghLogin,
		MaxJobs: *maxJobs, VCPUs: *vcpus, MemMB: *memMB, DiskGB: *diskGB,
	}, os.Stdout)
	if err != nil {
		fmt.Fprintf(os.Stderr, "vmx up: %v\n", err)
		return 1
	}
	return 0
}
