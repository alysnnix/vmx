package watch

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/alysnnix/vmx/internal/cache"
	"github.com/alysnnix/vmx/internal/vm"
	"github.com/alysnnix/vmx/internal/watch/policy"
)

func (w *watcher) dispatch(ctx context.Context, j ghJob) {
	defer w.wg.Done()
	w.sem <- struct{}{}
	defer func() { <-w.sem }()
	fmt.Fprintf(w.log, "[vmx-watch] claimed job=%d (%s) on %s\n", j.ID, j.Name, w.fullRepo)
	disk := w.cacheFor(ctx, j)
	defer disk.Discard()
	runnerName := fmt.Sprintf("vmx-%s-%d-%d", w.login, j.ID, time.Now().Unix()%10000)
	jit, err := w.gh.GenerateJITConfig(ctx, w.fullRepo, runnerName, []string{"self-hosted", w.targetLabel})
	if err != nil {
		fmt.Fprintf(w.log, "[vmx-watch] generate-jitconfig failed for job=%d: %v\n", j.ID, err)
		return
	}
	res, runErr := vm.Run(ctx, w.paths, w.tools, vm.Options{VCPUs: w.cfg.VCPUs, MemMB: w.cfg.MemMB, DiskGB: w.cfg.DiskGB, Repo: w.fullRepo, JITConfig: jit, ExpectedActor: w.login, Cache: disk}, w.log)
	if runErr != nil {
		fmt.Fprintf(w.log, "[vmx-watch] job=%d failed: %v (duration=%s)\n", j.ID, runErr, res.Duration.Round(time.Millisecond))
		return
	}
	fmt.Fprintf(w.log, "[vmx-watch] job=%d completed exit=%d duration=%s\n", j.ID, res.ExitCode, res.Duration.Round(time.Millisecond))
	if disk.Writable && res.CacheClean {
		w.publishCache(ctx, j.ID, runnerName, disk)
	}
}

func (w *watcher) initCache(ctx context.Context) error {
	if w.cfg.CacheJob == "" {
		return nil
	}
	if w.cfg.CacheGB <= 0 {
		return fmt.Errorf("the cache size must be at least 1 GiB, got %d", w.cfg.CacheGB)
	}
	var repo struct {
		DefaultBranch string `json:"default_branch"`
	}
	raw, err := ghGetBytes(ctx, "https://api.github.com/repos/"+w.fullRepo, w.token)
	if err != nil {
		return fmt.Errorf("find the default branch for the cache: %w", err)
	}
	if err := json.Unmarshal(raw, &repo); err != nil {
		return err
	}
	w.cfg.defaultBranch = repo.DefaultBranch
	cache.PruneDrafts(w.paths.CacheDir)
	return nil
}

func (w *watcher) cacheFor(ctx context.Context, j ghJob) cache.Disk {
	if w.cfg.CacheJob == "" {
		return cache.Disk{}
	}
	store := cache.Store{Dir: w.paths.CacheDir, Repo: w.fullRepo, SizeGB: w.cfg.CacheGB}
	if !j.trusted || j.Name != w.cfg.CacheJob {
		return store.Reader()
	}
	draft, err := store.Draft(ctx, j.ID)
	if err != nil {
		fmt.Fprintf(w.log, "[vmx-watch] job=%d will not update the cache: %v\n", j.ID, err)
		return store.Reader()
	}
	return draft
}

// publishCache asks GitHub which job really used the runner: a runner takes any
// queued job with its label, so a pull request may have landed on the draft.
func (w *watcher) publishCache(ctx context.Context, jobID int64, runner string, draft cache.Disk) {
	url := fmt.Sprintf("https://api.github.com/repos/%s/actions/jobs/%d", w.fullRepo, jobID)
	var j ghJob
	for try := 0; try < 10 && j.Status != "completed"; try++ {
		if raw, err := ghGetBytes(ctx, url, w.token); err == nil {
			_ = json.Unmarshal(raw, &j)
		}
		if j.Status != "completed" {
			select {
			case <-ctx.Done():
				return
			case <-time.After(publishRetry):
			}
		}
	}
	if j.Status != "completed" || j.Conclusion != "success" || j.RunnerName != runner {
		fmt.Fprintf(w.log, "[vmx-watch] cache not updated: job=%d is %q (%s) on runner %q\n", jobID, j.Status, j.Conclusion, j.RunnerName)
		return
	}
	if !w.onDefaultBranch(ctx, j.HeadSHA) {
		fmt.Fprintf(w.log, "[vmx-watch] cache not updated: commit %q of job=%d is not on %s\n", j.HeadSHA, jobID, w.cfg.defaultBranch)
		return
	}
	if err := draft.Publish(); err != nil {
		fmt.Fprintf(w.log, "[vmx-watch] cache not updated: %v\n", err)
		return
	}
	fmt.Fprintf(w.log, "[vmx-watch] cache of %s updated by job=%d\n", w.fullRepo, jobID)
}

var publishRetry = 3 * time.Second

// trustedRun reports whether a run looks like a push to the default branch. A
// tag of the same name looks alike, so publishCache also checks the commit.
func trustedRun(r ghRun, fullRepo, defaultBranch string) bool {
	return defaultBranch != "" && r.Event == "push" && r.HeadBranch == defaultBranch &&
		strings.EqualFold(r.HeadRepository.FullName, fullRepo)
}

func runMatchesActor(r ghRun, login string) bool {
	return policy.MatchActor(r.Actor.Login, r.TriggeringActor.Login, login)
}
