package main

import (
	"context"
	"flag"
	"fmt"
	"os"

	"github.com/alysnnix/vmx/internal/config"
	"github.com/alysnnix/vmx/internal/doctor"
	"github.com/alysnnix/vmx/internal/image"
)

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
		return cmdImagePull(ctx, paths, args[1:])
	case "build":
		return cmdImageBuild(ctx, paths, args[1:])
	default:
		fmt.Fprintf(os.Stderr, "vmx image: unknown subcommand %q (expected pull or build)\n", args[0])
		return 2
	}
}

func cmdImagePull(ctx context.Context, paths config.Paths, args []string) int {
	fs := flag.NewFlagSet("image pull", flag.ExitOnError)
	force := fs.Bool("force", false, "re-download firmware and base image")
	_ = fs.Parse(args)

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
}

func cmdImageBuild(ctx context.Context, paths config.Paths, args []string) int {
	fs := flag.NewFlagSet("image build", flag.ExitOnError)
	force := fs.Bool("force", false, "rebuild runner image even if already present")
	runnerVer := fs.String("runner-version", config.DefaultRunnerVersion, "GitHub Actions Runner version")
	diskGB := fs.Int("disk", config.DefaultDiskGB, "runner image disk size in GiB")
	_ = fs.Parse(args)

	_, tools, err := doctor.Run()
	if err != nil {
		fmt.Fprintf(os.Stderr, "vmx image build: host prerequisites missing (run 'vmx doctor'): %v\n", err)
		return 1
	}
	err = image.Build(ctx, paths, tools, image.BuildOptions{
		RunnerVersion: *runnerVer,
		DiskGB:        *diskGB,
		Force:         *force,
	}, os.Stdout)
	if err != nil {
		fmt.Fprintf(os.Stderr, "vmx image build failed: %v\n", err)
		return 1
	}
	return 0
}
