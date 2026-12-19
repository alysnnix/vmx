package watch

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/alysnnix/vmx/internal/config"
	"github.com/alysnnix/vmx/internal/controlplane"
	"github.com/alysnnix/vmx/internal/doctor"
	"github.com/alysnnix/vmx/internal/setup"
	"github.com/alysnnix/vmx/internal/vm"
)

// Config configures serverless local watching (`vmx watch <repo>`).
type Config struct {
	RepoInput string
	Login     string
	Token     string
	Interval  time.Duration
	MaxJobs   int
	VCPUs     int
	MemMB     int
	DiskGB    int
}

type ghRunsResp struct {
	WorkflowRuns []ghRun `json:"workflow_runs"`
}

type ghRun struct {
	ID              int64 `json:"id"`
	Actor           struct{ Login string `json:"login"` } `json:"actor"`
	TriggeringActor struct{ Login string `json:"login"` } `json:"triggering_actor"`
}

type ghJobsResp struct {
	Jobs []ghJob `json:"jobs"`
}

type ghJob struct {
	ID     int64    `json:"id"`
	Name   string   `json:"name"`
	Status string   `json:"status"`
	Labels []string `json:"labels"`
}

// Run polls a single GitHub repository for queued jobs matching vmx-<login>,
// generates ephemeral JIT runner configs, and executes each job in an isolated
// rootless microVM without needing a separate control plane server.
func Run(ctx context.Context, paths config.Paths, tools doctor.ToolPaths, cfg Config, log io.Writer) error {
	owner, repo, err := setup.ParseRepoURL(cfg.RepoInput)
	if err != nil {
		return err
	}
	fullRepo := owner + "/" + repo

	token := cfg.Token
	if token == "" {
		token = detectToken(ctx)
	}
	if token == "" {
		return fmt.Errorf("GitHub token required (run 'gh auth login' or set GITHUB_TOKEN)")
	}

	login := strings.ToLower(strings.TrimSpace(cfg.Login))
	if login == "" {
		l, err := detectLogin(ctx, token)
		if err != nil {
			return fmt.Errorf("detect GitHub login: %w", err)
		}
		login = strings.ToLower(l)
	}

	if cfg.Interval <= 0 {
		cfg.Interval = 5 * time.Second
	}
	if cfg.MaxJobs <= 0 {
		cfg.MaxJobs = 1
	}

	gh := &controlplane.RESTGitHubClient{Token: token}
	targetLabel := "vmx-" + login

	// Register this user in VMX_ONLINE on startup, and remove on clean shutdown.
	if err := updateOnlinePresence(ctx, token, gh, fullRepo, login, true); err != nil {
		fmt.Fprintf(log, "[vmx-watch] warning: could not add %s to VMX_ONLINE: %v\n", login, err)
	} else {
		fmt.Fprintf(log, "[vmx-watch] added %s to vars.VMX_ONLINE on %s\n", login, fullRepo)
	}
	defer func() {
		cleanCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if err := updateOnlinePresence(cleanCtx, token, gh, fullRepo, login, false); err != nil {
			fmt.Fprintf(log, "[vmx-watch] warning: could not remove %s from VMX_ONLINE: %v\n", login, err)
		} else {
			fmt.Fprintf(log, "[vmx-watch] removed %s from vars.VMX_ONLINE on %s\n", login, fullRepo)
		}
	}()

	fmt.Fprintf(log, "[vmx-watch] watching %s as %s (label=%s, interval=%s, max_jobs=%d)\n",
		fullRepo, login, targetLabel, cfg.Interval, cfg.MaxJobs)

	sem := make(chan struct{}, cfg.MaxJobs)
	var mu sync.Mutex
	seen := make(map[int64]bool)
	var wg sync.WaitGroup

	poll := func() {
		jobs, err := findQueuedJobs(ctx, token, fullRepo, login, targetLabel)
		if err != nil {
			if ctx.Err() == nil {
				fmt.Fprintf(log, "[vmx-watch] poll error: %v\n", err)
			}
			return
		}
		for _, job := range jobs {
			mu.Lock()
			if seen[job.ID] {
				mu.Unlock()
				continue
			}
			seen[job.ID] = true
			mu.Unlock()

			wg.Add(1)
			go func(j ghJob) {
				defer wg.Done()
				sem <- struct{}{}
				defer func() { <-sem }()

				fmt.Fprintf(log, "[vmx-watch] claimed job=%d (%s) on %s\n", j.ID, j.Name, fullRepo)
				runnerName := fmt.Sprintf("vmx-%s-%d", login, j.ID)
				jit, err := gh.GenerateJITConfig(ctx, fullRepo, runnerName, []string{"self-hosted", targetLabel})
				if err != nil {
					fmt.Fprintf(log, "[vmx-watch] generate-jitconfig failed for job=%d: %v\n", j.ID, err)
					return
				}

				res, runErr := vm.Run(ctx, paths, tools, vm.Options{
					VCPUs:         cfg.VCPUs,
					MemMB:         cfg.MemMB,
					DiskGB:        cfg.DiskGB,
					Repo:          fullRepo,
					JITConfig:     jit,
					ExpectedActor: login,
				}, log)
				if runErr != nil {
					fmt.Fprintf(log, "[vmx-watch] job=%d failed: %v (duration=%s)\n", j.ID, runErr, res.Duration.Round(time.Millisecond))
					return
				}
				fmt.Fprintf(log, "[vmx-watch] job=%d completed exit=%d duration=%s\n", j.ID, res.ExitCode, res.Duration.Round(time.Millisecond))
			}(job)
		}
	}

	poll()
	ticker := time.NewTicker(cfg.Interval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			fmt.Fprintf(log, "[vmx-watch] shutting down, waiting for active microVMs...\n")
			wg.Wait()
			return nil
		case <-ticker.C:
			poll()
		}
	}
}

func findQueuedJobs(ctx context.Context, token, fullRepo, login, targetLabel string) ([]ghJob, error) {
	var matched []ghJob
	seenRuns := make(map[int64]bool)

	for _, status := range []string{"queued", "in_progress"} {
		url := fmt.Sprintf("https://api.github.com/repos/%s/actions/runs?status=%s&per_page=10", fullRepo, status)
		var runs ghRunsResp
		if err := ghGetJSON(ctx, url, token, &runs); err != nil {
			return nil, err
		}
		for _, r := range runs.WorkflowRuns {
			if seenRuns[r.ID] {
				continue
			}
			seenRuns[r.ID] = true

			if !runMatchesActor(r, login) {
				continue
			}

			jobsURL := fmt.Sprintf("https://api.github.com/repos/%s/actions/runs/%d/jobs?filter=latest", fullRepo, r.ID)
			var jr ghJobsResp
			if err := ghGetJSON(ctx, jobsURL, token, &jr); err != nil {
				continue
			}
			for _, j := range jr.Jobs {
				if j.Status == "queued" && hasLabel(j.Labels, targetLabel) {
					matched = append(matched, j)
				}
			}
		}
	}
	return matched, nil
}

func runMatchesActor(r ghRun, login string) bool {
	actor := strings.ToLower(strings.TrimSpace(r.Actor.Login))
	trig := strings.ToLower(strings.TrimSpace(r.TriggeringActor.Login))
	if trig != "" && trig != login {
		return false
	}
	return actor == login
}

func hasLabel(labels []string, target string) bool {
	for _, l := range labels {
		if strings.EqualFold(strings.TrimSpace(l), target) {
			return true
		}
	}
	return false
}

func mergeOnline(current []string, login string, present bool) []string {
	set := make(map[string]bool, len(current)+1)
	for _, u := range current {
		u = strings.ToLower(strings.TrimSpace(u))
		if u != "" {
			set[u] = true
		}
	}
	login = strings.ToLower(strings.TrimSpace(login))
	if present {
		set[login] = true
	} else {
		delete(set, login)
	}
	out := make([]string, 0, len(set))
	for u := range set {
		out = append(out, u)
	}
	sort.Strings(out)
	return out
}

func updateOnlinePresence(ctx context.Context, token string, gh *controlplane.RESTGitHubClient, fullRepo, login string, present bool) error {
	var cur []string
	var resp struct {
		Value string `json:"value"`
	}
	url := fmt.Sprintf("https://api.github.com/repos/%s/actions/variables/VMX_ONLINE", fullRepo)
	if err := ghGetJSON(ctx, url, token, &resp); err == nil && resp.Value != "" {
		_ = json.Unmarshal([]byte(resp.Value), &cur)
	}
	next := mergeOnline(cur, login, present)
	return gh.SetOnlineVar(ctx, fullRepo, next)
}

func ghGetJSON(ctx context.Context, url, token string, dst any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("Authorization", "Bearer "+token)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		b, _ := io.ReadAll(resp.Body)
		return fmt.Errorf("GET %s: HTTP %d: %s", url, resp.StatusCode, strings.TrimSpace(string(bytes.TrimSpace(b))))
	}
	return json.NewDecoder(resp.Body).Decode(dst)
}

func detectToken(ctx context.Context) string {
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

func detectLogin(ctx context.Context, token string) (string, error) {
	var u struct {
		Login string `json:"login"`
	}
	if err := ghGetJSON(ctx, "https://api.github.com/user", token, &u); err != nil {
		return "", err
	}
	if u.Login == "" {
		return "", fmt.Errorf("empty login from /user")
	}
	return u.Login, nil
}
