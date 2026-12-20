package policy

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

var client = &http.Client{Timeout: 20 * time.Second}

// RunMeta carries the minimal workflow run metadata needed for policy checks.
type RunMeta struct {
	ID              int64
	Event           string
	HeadBranch      string
	HeadSHA         string
	Actor           string
	TriggeringActor string
}

// Rules configures which workflow runs a local watcher will accept.
type Rules struct {
	RequireSigned bool
	AllowPRTarget bool
	DenyBranches  []string
}

// MatchActor checks that both actor and triggering actor match login.
func MatchActor(actor, triggering, login string) bool {
	a := strings.ToLower(strings.TrimSpace(actor))
	t := strings.ToLower(strings.TrimSpace(triggering))
	if t != "" && t != login {
		return false
	}
	return a == login
}

// IsBranchDenied reports whether branch appears in denied (case-insensitive).
func IsBranchDenied(branch string, denied []string) bool {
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

// IsCommitSigned checks GitHub's commit verification API for a verified signature.
func IsCommitSigned(ctx context.Context, apiBase, token, fullRepo, sha string) (bool, error) {
	if sha == "" {
		return false, nil
	}
	if apiBase == "" {
		apiBase = "https://api.github.com"
	}
	url := fmt.Sprintf("%s/repos/%s/commits/%s", strings.TrimRight(apiBase, "/"), fullRepo, sha)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return false, err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	resp, err := client.Do(req)
	if err != nil {
		return false, err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return false, fmt.Errorf("commit check HTTP %d", resp.StatusCode)
	}
	var parsed struct {
		Commit struct {
			Verification struct {
				Verified bool `json:"verified"`
			} `json:"verification"`
		} `json:"commit"`
	}
	return parsed.Commit.Verification.Verified, json.NewDecoder(resp.Body).Decode(&parsed)
}

// Allowed evaluates actor, event, branch, and commit-signature rules.
func Allowed(ctx context.Context, apiBase, token, fullRepo string, r RunMeta, login string, rules Rules, log io.Writer) bool {
	if !MatchActor(r.Actor, r.TriggeringActor, login) {
		return false
	}
	if strings.EqualFold(r.Event, "pull_request_target") && !rules.AllowPRTarget {
		fmt.Fprintf(log, "[vmx-watch] BLOCKED run=%d: pull_request_target disabled\n", r.ID)
		return false
	}
	if IsBranchDenied(r.HeadBranch, rules.DenyBranches) {
		fmt.Fprintf(log, "[vmx-watch] BLOCKED run=%d: branch %q denied\n", r.ID, r.HeadBranch)
		return false
	}
	if rules.RequireSigned {
		ok, err := IsCommitSigned(ctx, apiBase, token, fullRepo, r.HeadSHA)
		if err != nil || !ok {
			fmt.Fprintf(log, "[vmx-watch] BLOCKED run=%d: commit %s not verified-signed\n", r.ID, r.HeadSHA)
			return false
		}
	}
	return true
}
