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
	"strings"

	"github.com/alysnnix/vmx/internal/watch/requeue"
)

func ghGetBytes(ctx context.Context, url, token string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("Authorization", "Bearer "+token)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	b, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("GET %s: HTTP %d: %s", url, resp.StatusCode, strings.TrimSpace(string(bytes.TrimSpace(b))))
	}
	return b, nil
}

// onDefaultBranch reports whether the default branch already holds a commit.
// Any error counts as no.
func (w *watcher) onDefaultBranch(ctx context.Context, sha string) bool {
	if sha == "" || w.cfg.defaultBranch == "" {
		return false
	}
	var diff struct {
		Status string `json:"status"`
	}
	raw, err := ghGetBytes(ctx, fmt.Sprintf("https://api.github.com/repos/%s/compare/%s...refs/heads/%s?per_page=1", w.fullRepo, sha, w.cfg.defaultBranch), w.token)
	if err != nil || json.Unmarshal(raw, &diff) != nil {
		return false
	}
	return diff.Status == "ahead" || diff.Status == "identical"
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
	raw, err := ghGetBytes(ctx, "https://api.github.com/user", token)
	if err != nil {
		return "", err
	}
	if err := json.Unmarshal(raw, &u); err != nil {
		return "", err
	}
	if u.Login == "" {
		return "", fmt.Errorf("empty login from /user")
	}
	return u.Login, nil
}

// handle runs a claimed job once a microVM slot is free, unless another runner
// took it meanwhile, and tells the tracker how it ended.
func (w *watcher) handle(ctx context.Context, j ghJob) {
	defer w.wg.Done()
	ok := false
	defer func() {
		w.mu.Lock()
		defer w.mu.Unlock()
		w.seen.Finish(j.ID, ok)
	}()
	w.sem <- struct{}{}
	defer func() { <-w.sem }()
	url := fmt.Sprintf("https://api.github.com/repos/%s/actions/jobs/%d", w.fullRepo, j.ID)
	if status, left := requeue.Left(ghGetBytes(ctx, url, w.token)); left {
		fmt.Fprintf(w.log, "[vmx-watch] skipping job=%d: no longer queued (status=%s)\n", j.ID, status)
		ok = true
		return
	}
	ok = w.dispatch(ctx, j)
}
