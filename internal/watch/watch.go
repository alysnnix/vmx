package watch

import (
	"context"
	"fmt"
	"io"
	"strings"
	"sync"
	"time"

	"github.com/alysnnix/vmx/internal/config"
	"github.com/alysnnix/vmx/internal/controlplane"
	"github.com/alysnnix/vmx/internal/doctor"
	"github.com/alysnnix/vmx/internal/setup"
	"github.com/alysnnix/vmx/internal/ux"
	"github.com/alysnnix/vmx/internal/watch/policy"
	"github.com/alysnnix/vmx/internal/watch/requeue"
)

// Config configures serverless local watching (`vmx watch <repo>`).
type Config struct {
	RepoInput, Login, Token                  string
	Interval                                 time.Duration
	MaxJobs, VCPUs, MemMB, DiskGB            int
	RequireSigned, AllowPRTarget, AllowForks bool
	DenyBranches                             []string
	// CacheJob names the job that fills the dependency cache ("" for no cache).
	CacheJob      string
	CacheGB       int
	defaultBranch string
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
	seen                                requeue.Tracker // guarded by mu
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
	if gc := ux.PruneOrphanRuns(paths.RunsDir); len(gc.Removed) > 0 {
		fmt.Fprintf(log, "[vmx-watch] reclaimed %d orphaned temp run(s) (%.1f MiB)\n", len(gc.Removed), float64(gc.Bytes)/(1024*1024))
	}
	if err := w.initCache(ctx); err != nil {
		return err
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
	return &watcher{paths: paths, tools: tools, cfg: cfg, fullRepo: owner + "/" + repo, login: login, token: token, targetLabel: "vmx-" + login, gh: &controlplane.RESTGitHubClient{Token: token}, log: log, sem: make(chan struct{}, cfg.MaxJobs)}, nil
}
