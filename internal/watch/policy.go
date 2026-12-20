package watch

import (
	"context"
	"fmt"
	"io"
	"strings"
)

func isBranchDenied(branch string, denied []string) bool {
	b := strings.ToLower(strings.TrimSpace(branch))
	if b == "" {
		return false
	}
	for _, d := range denied {
		if strings.ToLower(strings.TrimSpace(d)) == b {
			return true
		}
	}
	return false
}

func isCommitSigned(ctx context.Context, apiBase, token, fullRepo, sha string) (bool, error) {
	if sha == "" {
		return false, nil
	}
	if apiBase == "" {
		apiBase = "https://api.github.com"
	}
	url := fmt.Sprintf("%s/repos/%s/commits/%s", strings.TrimRight(apiBase, "/"), fullRepo, sha)
	var resp struct {
		Commit struct {
			Verification struct {
				Verified bool `json:"verified"`
			} `json:"verification"`
		} `json:"commit"`
	}
	if err := ghGetJSON(ctx, url, token, &resp); err != nil {
		return false, err
	}
	return resp.Commit.Verification.Verified, nil
}

func runAllowed(ctx context.Context, apiBase, token, fullRepo string, r ghRun, login string, cfg Config, log io.Writer) bool {
	if !runMatchesActor(r, login) {
		return false
	}
	if strings.EqualFold(r.Event, "pull_request_target") && !cfg.AllowPRTarget {
		fmt.Fprintf(log, "[vmx-watch] BLOCKED run=%d: pull_request_target disabled\n", r.ID)
		return false
	}
	if isBranchDenied(r.HeadBranch, cfg.DenyBranches) {
		fmt.Fprintf(log, "[vmx-watch] BLOCKED run=%d: branch %q denied\n", r.ID, r.HeadBranch)
		return false
	}
	if cfg.RequireSigned {
		ok, err := isCommitSigned(ctx, apiBase, token, fullRepo, r.HeadSHA)
		if err != nil || !ok {
			fmt.Fprintf(log, "[vmx-watch] BLOCKED run=%d: commit %s not verified-signed\n", r.ID, r.HeadSHA)
			return false
		}
	}
	return true
}
