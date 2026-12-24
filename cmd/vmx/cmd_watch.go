package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"strings"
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
	requireSigned := fs.Bool("require-signed", false, "only run jobs for cryptographically verified signed commits by your login")
	allowForks := fs.Bool("allow-forks", false, "allow running pull requests originating from fork repositories (disabled by default)")
	allowPRTarget := fs.Bool("allow-pr-target", false, "run pull_request_target jobs, which see repository secrets (disabled by default)")
	denyBranches := fs.String("deny-branches", "", "comma-separated branches to refuse running locally (e.g. main,release)")
	cacheJob := fs.String("cache-job", "", "keep a dependency cache, filled by this job on the default branch and read-only for every other job")
	cacheGB := fs.Int("cache-size", config.DefaultCacheGB, "maximum size of the dependency cache in GiB")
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
	var denied []string
	if *denyBranches != "" {
		denied = strings.Split(*denyBranches, ",")
	}
	err = watch.Run(ctx, paths, tools, watch.Config{
		RepoInput: fs.Arg(0), Login: *login, Token: *token, Interval: *interval,
		MaxJobs: *maxJobs, VCPUs: *vcpus, MemMB: *memMB, DiskGB: *diskGB,
		RequireSigned: *requireSigned, AllowForks: *allowForks, AllowPRTarget: *allowPRTarget, DenyBranches: denied,
		CacheJob: *cacheJob, CacheGB: *cacheGB,
	}, os.Stdout)
	if err != nil {
		fmt.Fprintf(os.Stderr, "vmx watch: %v\n", err)
		return 1
	}
	return 0
}
