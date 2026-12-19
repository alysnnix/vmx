package setup

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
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
		if _, err := os.Stat(rawPath); err == nil {
			fmt.Fprintf(log, "[vmx] repo image already exists for %s: %s (use --force to rebuild)\n", fullRepo, rawPath)
			var meta store.RepoMeta
			if b, err := os.ReadFile(metaPath); err == nil {
				_ = json.Unmarshal(b, &meta)
			}
			return meta, nil
		}
	}

	// Ensure base runner image (Docker + Actions Runner + hook) exists first.
	if err := image.Build(ctx, paths, tools, image.BuildOptions{DiskGB: opts.DiskGB}, log); err != nil {
		return store.RepoMeta{}, fmt.Errorf("ensure runner image: %w", err)
	}

	token := opts.Token
	if token == "" {
		token = detectGitHubToken(ctx)
	}

	fmt.Fprintf(log, "[vmx] inspecting %s on GitHub...\n", fullRepo)
	rootFiles, workflows, err := inspectRepo(ctx, owner, repo, token)
	if err != nil {
		return store.RepoMeta{}, fmt.Errorf("inspect %s: %w", fullRepo, err)
	}
	st := DetectStack(rootFiles, workflows)
	fmt.Fprintf(log, "[vmx] detected stack for %s: %s\n", fullRepo, strings.Join(st.Names(), ", "))

	tmpRaw := rawPath + ".building"
	_ = os.Remove(tmpRaw)
	defer os.Remove(tmpRaw)

	cpCmd := exec.CommandContext(ctx, "cp", "--sparse=always", paths.RunnerImage, tmpRaw)
	if out, err := cpCmd.CombinedOutput(); err != nil {
		return store.RepoMeta{}, fmt.Errorf("clone runner image: %w: %s", err, strings.TrimSpace(string(out)))
	}

	script := ProvisionScript(fullRepo, st)
	fmt.Fprintf(log, "[vmx] baking repo image inside rootless microVM...\n")
	res, err := vm.Run(ctx, paths, tools, vm.Options{
		VCPUs:            config.DefaultVCPUs,
		MemMB:            3072,
		DiskGB:           opts.DiskGB,
		Timeout:          10 * time.Minute,
		Command:          script,
		HookScript:       hooks.JobStartedScript,
		DiskPathOverride: tmpRaw,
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

	meta := store.RepoMeta{
		Repo:      fullRepo,
		Stacks:    st.Names(),
		BuiltAt:   time.Now().UTC(),
		ImageFile: rawPath,
	}
	if err := store.SaveRepoMeta(metaPath, meta); err != nil {
		return store.RepoMeta{}, fmt.Errorf("save repo metadata: %w", err)
	}

	fmt.Fprintf(log, "[vmx] repo image ready in %s -> %s\n", res.Duration.Round(time.Millisecond), rawPath)
	return meta, nil
}

func detectGitHubToken(ctx context.Context) string {
	if tok := os.Getenv("GITHUB_TOKEN"); tok != "" {
		return tok
	}
	if tok := os.Getenv("GH_TOKEN"); tok != "" {
		return tok
	}
	out, err := exec.CommandContext(ctx, "gh", "auth", "token").Output()
	if err == nil {
		return strings.TrimSpace(string(out))
	}
	return ""
}

type ghContentItem struct {
	Name        string `json:"name"`
	Type        string `json:"type"`
	DownloadURL string `json:"download_url"`
	Content     string `json:"content"`
	Encoding    string `json:"encoding"`
}

func inspectRepo(ctx context.Context, owner, repo, token string) (rootFiles []string, workflows []string, err error) {
	items, err := fetchContents(ctx, fmt.Sprintf("https://api.github.com/repos/%s/%s/contents", owner, repo), token)
	if err != nil {
		return nil, nil, err
	}
	for _, it := range items {
		rootFiles = append(rootFiles, it.Name)
	}

	wfItems, err := fetchContents(ctx, fmt.Sprintf("https://api.github.com/repos/%s/%s/contents/.github/workflows", owner, repo), token)
	if err == nil {
		for _, wf := range wfItems {
			if wf.Type != "file" {
				continue
			}
			body, err := fetchFileContent(ctx, fmt.Sprintf("https://api.github.com/repos/%s/%s/contents/.github/workflows/%s", owner, repo, wf.Name), token)
			if err == nil {
				workflows = append(workflows, body)
			}
		}
	}
	return rootFiles, workflows, nil
}

func fetchContents(ctx context.Context, apiURL, token string) ([]ghContentItem, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, apiURL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("GitHub API %s returned HTTP %d", apiURL, resp.StatusCode)
	}
	var items []ghContentItem
	if err := json.NewDecoder(resp.Body).Decode(&items); err != nil {
		return nil, err
	}
	return items, nil
}

func fetchFileContent(ctx context.Context, apiURL, token string) (string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, apiURL, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	var item ghContentItem
	if err := json.NewDecoder(resp.Body).Decode(&item); err != nil {
		return "", err
	}
	if item.Encoding == "base64" {
		raw, err := base64.StdEncoding.DecodeString(strings.ReplaceAll(item.Content, "\n", ""))
		if err != nil {
			return "", err
		}
		return string(raw), nil
	}
	return item.Content, nil
}
