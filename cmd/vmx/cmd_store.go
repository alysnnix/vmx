package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"strings"
	"text/tabwriter"

	"github.com/alysnnix/vmx/internal/config"
	"github.com/alysnnix/vmx/internal/doctor"
	"github.com/alysnnix/vmx/internal/setup"
	"github.com/alysnnix/vmx/internal/store"
)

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
		Force: *force, DiskGB: *diskGB, Token: *token,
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
		repo, stacks := "-", "-"
		if e.Repo != "" {
			repo = e.Repo
		}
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
		for _, name := range removed {
			fmt.Printf("removed %s\n", name)
		}
		return 0
	}
	if fs.NArg() < 1 {
		fmt.Fprintln(os.Stderr, "usage: vmx rm <name | owner/repo | --all>")
		return 2
	}
	code := 0
	for _, target := range fs.Args() {
		name, err := store.Remove(paths, target)
		if err != nil {
			fmt.Fprintf(os.Stderr, "vmx rm: %v\n", err)
			code = 1
			continue
		}
		fmt.Printf("removed %s\n", name)
	}
	return code
}
