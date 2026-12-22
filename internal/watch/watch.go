package watch

import (
	"context"
	"fmt"
	"io"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/alysnnix/vmx/internal/config"
	"github.com/alysnnix/vmx/internal/controlplane"
	"github.com/alysnnix/vmx/internal/doctor"
	"github.com/alysnnix/vmx/internal/setup"
	"github.com/alysnnix/vmx/internal/ux"
	"github.com/alysnnix/vmx/internal/vm"
	"github.com/alysnnix/vmx/internal/watch/policy"
)

// Config configures serverless local watching (`vmx watch <repo>`).
type Config struct {
	RepoInput, Login, Token                  string
	Interval                                 time.Duration
	MaxJobs, VCPUs, MemMB, DiskGB            int
	RequireSigned, AllowPRTarget, AllowForks bool
	DenyBranches                             []string
}

type watcher struct {
	paths                               config.Paths
	tools                               doctor.ToolPaths
	cfg                                 Config
	fullRepo, login, token, targetLabel string
	gh                                  *controlplane.RESTGitHubClient
	log                                 io.Writer
	sem                                 chan struct{}
	mu                                  sync.Mutex
	seen                                map[int64]bool
	wg                                  sync.WaitGroup
}

// Run polls a GitHub repository for queued jobs matching vmx-<login> and runs
// each job in an isolated rootless microVM without a separate control plane.
func Run(ctx context.Context, paths config.Paths, tools doctor.ToolPaths, cfg Config, log io.Writer) error {
	w, err := newWatcher(ctx, paths, tools, cfg, log)
	if err != nil {
		return err
	}
	w.setPresence(ctx, true)
	defer w.clearPresence()
	if gc := ux.PruneOrphanRuns(os.TempDir()); len(gc.Removed) > 0 {
		fmt.Fprintf(log, "[vmx-watch] reclaimed %d orphaned temp run(s) (%.1f MiB)\n", len(gc.Removed), float64(gc.Bytes)/(1024*1024))
	}
	policy.WarnBroadToken(w.token, log)
	fmt.Fprintf(log, "[vmx-watch] watching %s as %s (label=%s, interval=%s, max_jobs=%d)\n",
		w.fullRepo, w.login, w.targetLabel, w.cfg.Interval, w.cfg.MaxJobs)
	w.poll(ctx)
	ticker := time.NewTicker(w.cfg.Interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			fmt.Fprintf(log, "[vmx-watch] shutting down, waiting for active microVMs...\n")
			w.wg.Wait()
			return nil
		case <-ticker.C:
			w.poll(ctx)
		}
	}
}

func newWatcher(ctx context.Context, paths config.Paths, tools doctor.ToolPaths, cfg Config, log io.Writer) (*watcher, error) {
	owner, repo, err := setup.ParseRepoURL(cfg.RepoInput)
	if err != nil {
		return nil, err
	}
	token := cfg.Token
	if token == "" {
		token = detectToken(ctx)
	}
	if token == "" {
		return nil, fmt.Errorf("GitHub token required (run 'gh auth login' or set GITHUB_TOKEN)")
	}
	login := strings.ToLower(strings.TrimSpace(cfg.Login))
	if login == "" {
		l, err := detectLogin(ctx, token)
		if err != nil {
			return nil, fmt.Errorf("detect GitHub login: %w", err)
		}
		login = strings.ToLower(l)
	}
	if cfg.Interval <= 0 {
		cfg.Interval = 5 * time.Second
	}
	if cfg.MaxJobs <= 0 {
		cfg.MaxJobs = 1
	}
	return &watcher{paths: paths, tools: tools, cfg: cfg, fullRepo: owner + "/" + repo, login: login, token: token, targetLabel: "vmx-" + login, gh: &controlplane.RESTGitHubClient{Token: token}, log: log, sem: make(chan struct{}, cfg.MaxJobs), seen: make(map[int64]bool)}, nil
}

func (w *watcher) dispatch(ctx context.Context, j ghJob) {
	defer w.wg.Done()
	w.sem <- struct{}{}
	defer func() { <-w.sem }()
	fmt.Fprintf(w.log, "[vmx-watch] claimed job=%d (%s) on %s\n", j.ID, j.Name, w.fullRepo)
	runnerName := fmt.Sprintf("vmx-%s-%d-%d", w.login, j.ID, time.Now().Unix()%10000)
	jit, err := w.gh.GenerateJITConfig(ctx, w.fullRepo, runnerName, []string{"self-hosted", w.targetLabel})
	if err != nil {
		fmt.Fprintf(w.log, "[vmx-watch] generate-jitconfig failed for job=%d: %v\n", j.ID, err)
		return
	}
	res, runErr := vm.Run(ctx, w.paths, w.tools, vm.Options{VCPUs: w.cfg.VCPUs, MemMB: w.cfg.MemMB, DiskGB: w.cfg.DiskGB, Repo: w.fullRepo, JITConfig: jit, ExpectedActor: w.login, AllowPRTarget: w.cfg.AllowPRTarget}, w.log)
	if runErr != nil {
		fmt.Fprintf(w.log, "[vmx-watch] job=%d failed: %v (duration=%s)\n", j.ID, runErr, res.Duration.Round(time.Millisecond))
		return
	}
	fmt.Fprintf(w.log, "[vmx-watch] job=%d completed exit=%d duration=%s\n", j.ID, res.ExitCode, res.Duration.Round(time.Millisecond))
}
