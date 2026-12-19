package setup

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"
	"time"

	"github.com/alysnnix/vmx/internal/config"
	"github.com/alysnnix/vmx/internal/doctor"
	"github.com/alysnnix/vmx/internal/hooks"
	"github.com/alysnnix/vmx/internal/image"
	"github.com/alysnnix/vmx/internal/store"
	"github.com/alysnnix/vmx/internal/vm"
)

// Options configures `vmx setup <repo>`.
type Options struct {
	Force  bool
	DiskGB int
	Token  string
}

// Run inspects a GitHub repository, detects its build/test stack, and bakes a
// dedicated microVM image ready to run CI jobs for that repo.
func Run(ctx context.Context, paths config.Paths, tools doctor.ToolPaths, repoInput string, opts Options, log io.Writer) (store.RepoMeta, error) {
	owner, repo, err := ParseRepoURL(repoInput)
	if err != nil {
		return store.RepoMeta{}, err
	}
	fullRepo := owner + "/" + repo
	if opts.DiskGB <= 0 {
		opts.DiskGB = config.DefaultDiskGB
	}
	rawPath, metaPath := store.RepoImagePath(paths, owner, repo)
	if !opts.Force {
		if meta, ok := existingMeta(rawPath, metaPath, fullRepo, log); ok {
			return meta, nil
		}
	}
	if err := image.Build(ctx, paths, tools, image.BuildOptions{DiskGB: opts.DiskGB}, log); err != nil {
		return store.RepoMeta{}, fmt.Errorf("ensure runner image: %w", err)
	}
	st, err := detectRemoteStack(ctx, owner, repo, opts.Token, log)
	if err != nil {
		return store.RepoMeta{}, err
	}
	return bakeRepoImage(ctx, paths, tools, fullRepo, rawPath, metaPath, opts.DiskGB, st, log)
}

func existingMeta(rawPath, metaPath, fullRepo string, log io.Writer) (store.RepoMeta, bool) {
	if _, err := os.Stat(rawPath); err != nil {
		return store.RepoMeta{}, false
	}
	fmt.Fprintf(log, "[vmx] repo image already exists for %s: %s (use --force to rebuild)\n", fullRepo, rawPath)
	var meta store.RepoMeta
	if b, err := os.ReadFile(metaPath); err == nil {
		_ = json.Unmarshal(b, &meta)
	}
	return meta, true
}

func detectRemoteStack(ctx context.Context, owner, repo, token string, log io.Writer) (Stack, error) {
	if token == "" {
		token = detectGitHubToken(ctx)
	}
	fullRepo := owner + "/" + repo
	fmt.Fprintf(log, "[vmx] inspecting %s on GitHub...\n", fullRepo)
	rootFiles, workflows, err := inspectRepo(ctx, owner, repo, token)
	if err != nil {
		return Stack{}, fmt.Errorf("inspect %s: %w", fullRepo, err)
	}
	st := DetectStack(rootFiles, workflows)
	fmt.Fprintf(log, "[vmx] detected stack for %s: %s\n", fullRepo, strings.Join(st.Names(), ", "))
	return st, nil
}

func bakeRepoImage(ctx context.Context, paths config.Paths, tools doctor.ToolPaths, fullRepo, rawPath, metaPath string, diskGB int, st Stack, log io.Writer) (store.RepoMeta, error) {
	tmpRaw := rawPath + ".building"
	_ = os.Remove(tmpRaw)
	defer os.Remove(tmpRaw)
	cpCmd := exec.CommandContext(ctx, "cp", "--sparse=always", paths.RunnerImage, tmpRaw)
	if out, err := cpCmd.CombinedOutput(); err != nil {
		return store.RepoMeta{}, fmt.Errorf("clone runner image: %w: %s", err, strings.TrimSpace(string(out)))
	}

	fmt.Fprintf(log, "[vmx] baking repo image inside rootless microVM...\n")
	res, err := vm.Run(ctx, paths, tools, vm.Options{
		VCPUs: config.DefaultVCPUs, MemMB: 3072, DiskGB: diskGB, Timeout: 10 * time.Minute,
		Command: ProvisionScript(fullRepo, st), HookScript: hooks.JobStartedScript, DiskPathOverride: tmpRaw,
	}, log)
	if err != nil {
		return store.RepoMeta{}, fmt.Errorf("setup provisioning failed: %w", err)
	}
	if res.ExitCode != 0 || !strings.Contains(res.SerialLog, "=== VMX_SETUP_OK") {
		return store.RepoMeta{}, fmt.Errorf("setup provisioning exited with code %d", res.ExitCode)
	}
	if err := os.Rename(tmpRaw, rawPath); err != nil {
		return store.RepoMeta{}, fmt.Errorf("install repo image: %w", err)
	}
	meta := store.RepoMeta{Repo: fullRepo, Stacks: st.Names(), BuiltAt: time.Now().UTC(), ImageFile: rawPath}
	if err := store.SaveRepoMeta(metaPath, meta); err != nil {
		return store.RepoMeta{}, fmt.Errorf("save repo metadata: %w", err)
	}
	fmt.Fprintf(log, "[vmx] repo image ready in %s -> %s\n", res.Duration.Round(time.Millisecond), rawPath)
	return meta, nil
}
