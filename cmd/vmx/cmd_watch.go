package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"time"

	"github.com/alysnnix/vmx/internal/config"
	"github.com/alysnnix/vmx/internal/doctor"
	"github.com/alysnnix/vmx/internal/watch"
)

func cmdWatch(ctx context.Context, args []string) int {
	fs := flag.NewFlagSet("watch", flag.ExitOnError)
	interval := fs.Duration("interval", 5*time.Second, "polling interval")
	maxJobs := fs.Int("max-jobs", 1, "maximum concurrent microVMs")
	login := fs.String("login", os.Getenv("VMX_LOGIN"), "your GitHub username")
	token := fs.String("token", "", "GitHub token")
	vcpus := fs.Int("cpus", config.DefaultVCPUs, "vCPUs per microVM")
	memMB := fs.Int("mem", config.DefaultMemMB, "memory in MiB per microVM")
	diskGB := fs.Int("disk", config.DefaultDiskGB, "ephemeral disk size in GiB")
	_ = fs.Parse(args)

	if fs.NArg() < 1 {
		fmt.Fprintln(os.Stderr, "usage: vmx watch [flags] <https://github.com/owner/repo | owner/repo>")
		return 2
	}
	_, tools, err := doctor.Run()
	if err != nil {
		fmt.Fprintf(os.Stderr, "vmx watch: host prerequisites missing (run 'vmx doctor'): %v\n", err)
		return 1
	}
	paths, err := config.DefaultPaths()
	if err != nil {
		fmt.Fprintf(os.Stderr, "vmx watch: %v\n", err)
		return 1
	}
	err = watch.Run(ctx, paths, tools, watch.Config{
		RepoInput: fs.Arg(0), Login: *login, Token: *token, Interval: *interval,
		MaxJobs: *maxJobs, VCPUs: *vcpus, MemMB: *memMB, DiskGB: *diskGB,
	}, os.Stdout)
	if err != nil {
		fmt.Fprintf(os.Stderr, "vmx watch: %v\n", err)
		return 1
	}
	return 0
}
