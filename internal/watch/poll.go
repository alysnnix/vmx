package watch

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"strings"

	"github.com/alysnnix/vmx/internal/watch/policy"
)

type ghRunsResp struct {
	WorkflowRuns []ghRun `json:"workflow_runs"`
}

type ghRun struct {
	ID             int64  `json:"id"`
	Event          string `json:"event"`
	HeadBranch     string `json:"head_branch"`
	HeadSHA        string `json:"head_sha"`
	HeadRepository struct {
		FullName string `json:"full_name"`
	} `json:"head_repository"`
	Actor struct {
		Login string `json:"login"`
	} `json:"actor"`
	TriggeringActor struct {
		Login string `json:"login"`
	} `json:"triggering_actor"`
}

type ghJobsResp struct {
	Jobs []ghJob `json:"jobs"`
}

type ghJob struct {
	ID         int64    `json:"id"`
	Name       string   `json:"name"`
	Status     string   `json:"status"`
	Labels     []string `json:"labels"`
	Conclusion string   `json:"conclusion"`
	RunnerName string   `json:"runner_name"`
	HeadSHA    string   `json:"head_sha"`
	trusted    bool     // see trustedRun
}

func (w *watcher) poll(ctx context.Context) {
	jobs, err := findQueuedJobs(ctx, w.token, w.fullRepo, w.login, w.targetLabel, w.cfg, w.log)
	if err != nil {
		if ctx.Err() == nil {
			fmt.Fprintf(w.log, "[vmx-watch] poll error: %v\n", err)
		}
		return
	}
	for _, job := range jobs {
		w.mu.Lock()
		if w.seen[job.ID] {
			w.mu.Unlock()
			continue
		}
		w.seen[job.ID] = true
		w.mu.Unlock()
		w.wg.Add(1)
		go w.dispatch(ctx, job)
	}
}

func findQueuedJobs(ctx context.Context, token, fullRepo, login, targetLabel string, cfg Config, log io.Writer) ([]ghJob, error) {
	var matched []ghJob
	seenRuns := make(map[int64]bool)
	for _, status := range []string{"queued", "in_progress"} {
		url := fmt.Sprintf("https://api.github.com/repos/%s/actions/runs?status=%s&per_page=10", fullRepo, status)
		rawRuns, err := ghGetBytes(ctx, url, token)
		if err != nil {
			return nil, err
		}
		var runs ghRunsResp
		if err := json.Unmarshal(rawRuns, &runs); err != nil {
			return nil, err
		}
		for _, r := range runs.WorkflowRuns {
			meta := policy.RunMeta{
				ID: r.ID, Event: r.Event, HeadBranch: r.HeadBranch, HeadSHA: r.HeadSHA,
				HeadRepo: r.HeadRepository.FullName, Actor: r.Actor.Login, TriggeringActor: r.TriggeringActor.Login,
			}
			rules := policy.Rules{
				RequireSigned: cfg.RequireSigned, AllowPRTarget: cfg.AllowPRTarget,
				AllowForks: cfg.AllowForks, DenyBranches: cfg.DenyBranches,
			}
			if seenRuns[r.ID] || !policy.Allowed(ctx, "", token, fullRepo, meta, login, rules, log) {
				continue
			}
			seenRuns[r.ID] = true
			jobsURL := fmt.Sprintf("https://api.github.com/repos/%s/actions/runs/%d/jobs?filter=latest", fullRepo, r.ID)
			rawJobs, err := ghGetBytes(ctx, jobsURL, token)
			var jr ghJobsResp
			if err != nil || json.Unmarshal(rawJobs, &jr) != nil {
				continue
			}
			for _, j := range jr.Jobs {
				if j.Status == "queued" && hasLabel(j.Labels, targetLabel) {
					j.trusted = trustedRun(r, fullRepo, cfg.defaultBranch)
					matched = append(matched, j)
				}
			}
		}
	}
	return matched, nil
}

func hasLabel(labels []string, target string) bool {
	for _, l := range labels {
		if strings.EqualFold(strings.TrimSpace(l), target) {
			return true
		}
	}
	return false
}
