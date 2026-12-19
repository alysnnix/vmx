package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"os/signal"
	"strings"
	"syscall"
	"text/tabwriter"
	"time"

	"github.com/alysnnix/vmx/internal/config"
	"github.com/alysnnix/vmx/internal/daemon"
	"github.com/alysnnix/vmx/internal/doctor"
	"github.com/alysnnix/vmx/internal/image"
	"github.com/alysnnix/vmx/internal/setup"
	"github.com/alysnnix/vmx/internal/store"
	"github.com/alysnnix/vmx/internal/vm"
	"github.com/alysnnix/vmx/internal/watch"
)

const version = "0.2.1-dev"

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

func cmdSetup(ctx context.Context, args []string) int {
	fs := flag.NewFlagSet("setup", flag.ExitOnError)
	force := fs.Bool("force", false, "rebuild repo image even if it already exists")
	diskGB := fs.Int("disk", config.DefaultDiskGB, "repo image disk size in GiB")
	token := fs.String("token", "", "GitHub token (defaults to GITHUB_TOKEN / gh auth token)")
	_ = fs.Parse(args)

	if fs.NArg() < 1 {
		fmt.Fprintln(os.Stderr, "usage: vmx setup [--force] <https://github.com/owner/repo | owner/repo>")
		return 2
	}

	_, tools, err := doctor.Run()
	if err != nil {
		fmt.Fprintf(os.Stderr, "vmx setup: host prerequisites missing (run 'vmx doctor'): %v\n", err)
		return 1
	}
	paths, err := config.DefaultPaths()
	if err != nil {
		fmt.Fprintf(os.Stderr, "vmx setup: %v\n", err)
		return 1
	}

	meta, err := setup.Run(ctx, paths, tools, fs.Arg(0), setup.Options{
		Force:  *force,
		DiskGB: *diskGB,
		Token:  *token,
	}, os.Stdout)
	if err != nil {
		fmt.Fprintf(os.Stderr, "vmx setup failed: %v\n", err)
		return 1
	}

	fmt.Printf("\nReady for %s (stacks: %s)\n", meta.Repo, strings.Join(meta.Stacks, ", "))
	fmt.Println("Add this to your workflow job:")
	fmt.Println(`  runs-on: ${{ contains(fromJSON(vars.VMX_ONLINE || '[]'), github.actor) && format('vmx-{0}', github.actor) || 'ubuntu-latest' }}`)
	return 0
}

func cmdList() int {
	paths, err := config.DefaultPaths()
	if err != nil {
		fmt.Fprintf(os.Stderr, "vmx list: %v\n", err)
		return 1
	}
	entries, err := store.List(paths)
	if err != nil {
		fmt.Fprintf(os.Stderr, "vmx list: %v\n", err)
		return 1
	}
	if len(entries) == 0 {
		fmt.Println("No local VM images found. Run 'vmx image build' or 'vmx setup <repo>'.")
		return 0
	}

	tw := tabwriter.NewWriter(os.Stdout, 0, 4, 2, ' ', 0)
	fmt.Fprintln(tw, "NAME\tKIND\tREPO\tSTACKS\tON DISK\tMODIFIED")
	for _, e := range entries {
		repo := e.Repo
		if repo == "" {
			repo = "-"
		}
		stacks := "-"
		if len(e.Stacks) > 0 {
			stacks = strings.Join(e.Stacks, ",")
		}
		fmt.Fprintf(tw, "%s\t%s\t%s\t%s\t%d MiB\t%s\n",
			e.Name, e.Kind, repo, stacks, e.OnDiskMB, e.ModTime.Format("2006-01-02 15:04"))
	}
	_ = tw.Flush()
	return 0
}

func cmdRM(args []string) int {
	fs := flag.NewFlagSet("rm", flag.ExitOnError)
	all := fs.Bool("all", false, "remove all local VM images")
	_ = fs.Parse(args)

	paths, err := config.DefaultPaths()
	if err != nil {
		fmt.Fprintf(os.Stderr, "vmx rm: %v\n", err)
		return 1
	}

	if *all {
		removed, err := store.RemoveAll(paths)
		if err != nil {
			fmt.Fprintf(os.Stderr, "vmx rm --all: %v\n", err)
			return 1
		}
		if len(removed) == 0 {
			fmt.Println("Nothing to remove.")
			return 0
		}
		for _, name := range removed {
			fmt.Printf("removed %s\n", name)
		}
		return 0
	}

	if fs.NArg() < 1 {
		fmt.Fprintln(os.Stderr, "usage: vmx rm <name | owner/repo | --all>")
		return 2
	}

	exitCode := 0
	for _, target := range fs.Args() {
		name, err := store.Remove(paths, target)
		if err != nil {
			fmt.Fprintf(os.Stderr, "vmx rm: %v\n", err)
			exitCode = 1
			continue
		}
		fmt.Printf("removed %s\n", name)
	}
	return exitCode
}

func cmdRun(ctx context.Context, args []string) int {
	fs := flag.NewFlagSet("run", flag.ExitOnError)
	vcpus := fs.Int("cpus", config.DefaultVCPUs, "number of vCPUs")
	memMB := fs.Int("mem", config.DefaultMemMB, "memory in MiB")
	diskGB := fs.Int("disk", config.DefaultDiskGB, "ephemeral disk size in GiB")
	timeout := fs.Duration("timeout", config.DefaultTimeout, "hard timeout for microVM execution")
	repo := fs.String("repo", "", "optional owner/repo to use its dedicated setup image")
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
		Repo:          *repo,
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

func cmdUp(ctx context.Context, args []string) int {
	fs := flag.NewFlagSet("up", flag.ExitOnError)
	serverURL := fs.String("server", os.Getenv("VMX_SERVER_URL"), "control plane URL (e.g. http://localhost:8080)")
	authToken := fs.String("token", os.Getenv("VMX_AUTH_TOKEN"), "control plane auth token")
	login := fs.String("login", os.Getenv("VMX_LOGIN"), "your GitHub username (auto-detected via gh if omitted)")
	maxJobs := fs.Int("max-jobs", 1, "maximum concurrent microVMs")
	vcpus := fs.Int("cpus", config.DefaultVCPUs, "vCPUs per microVM")
	memMB := fs.Int("mem", config.DefaultMemMB, "memory in MiB per microVM")
	diskGB := fs.Int("disk", config.DefaultDiskGB, "ephemeral disk size in GiB")
	_ = fs.Parse(args)

	ghLogin := *login
	if ghLogin == "" {
		out, err := exec.CommandContext(ctx, "gh", "api", "user", "--jq", ".login").Output()
		if err == nil {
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

	if err := daemon.Run(ctx, paths, tools, daemon.Config{
		ServerURL: *serverURL,
		AuthToken: *authToken,
		Login:     ghLogin,
		MaxJobs:   *maxJobs,
		VCPUs:     *vcpus,
		MemMB:     *memMB,
		DiskGB:    *diskGB,
	}, os.Stdout); err != nil {
		fmt.Fprintf(os.Stderr, "vmx up: %v\n", err)
		return 1
	}
	return 0
}

func cmdWatch(ctx context.Context, args []string) int {
	fs := flag.NewFlagSet("watch", flag.ExitOnError)
	interval := fs.Duration("interval", 5*time.Second, "polling interval for queued jobs")
	maxJobs := fs.Int("max-jobs", 1, "maximum concurrent microVMs")
	login := fs.String("login", os.Getenv("VMX_LOGIN"), "your GitHub username (auto-detected if omitted)")
	token := fs.String("token", "", "GitHub token (defaults to GITHUB_TOKEN / gh auth token)")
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

	if err := watch.Run(ctx, paths, tools, watch.Config{
		RepoInput: fs.Arg(0),
		Login:     *login,
		Token:     *token,
		Interval:  *interval,
		MaxJobs:   *maxJobs,
		VCPUs:     *vcpus,
		MemMB:     *memMB,
		DiskGB:    *diskGB,
	}, os.Stdout); err != nil {
		fmt.Fprintf(os.Stderr, "vmx watch: %v\n", err)
		return 1
	}
	return 0
}
