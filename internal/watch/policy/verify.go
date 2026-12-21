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

// IsCommitSignedBy checks GitHub's commit verification API for a verified
// signature authored or committed by expectedLogin.
func IsCommitSignedBy(ctx context.Context, apiBase, token, fullRepo, sha, expectedLogin string) (bool, error) {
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
		Author struct {
			Login string `json:"login"`
		} `json:"author"`
		Committer struct {
			Login string `json:"login"`
		} `json:"committer"`
		Commit struct {
			Verification struct {
				Verified bool `json:"verified"`
			} `json:"verification"`
		} `json:"commit"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&parsed); err != nil {
		return false, err
	}
	if !parsed.Commit.Verification.Verified {
		return false, nil
	}
	if expectedLogin == "" {
		return true, nil
	}
	return strings.EqualFold(parsed.Author.Login, expectedLogin) ||
		strings.EqualFold(parsed.Committer.Login, expectedLogin), nil
}

// WarnBroadToken prints a hint if token is not a repo-scoped fine-grained PAT.
func WarnBroadToken(token string, log io.Writer) {
	if token != "" && !strings.HasPrefix(token, "github_pat_") && log != nil {
		fmt.Fprintln(log, "[vmx-watch] hint: consider using a single-repo Fine-grained PAT (github_pat_*) with minimal scopes (Administration: RW, Variables: RW, Actions: R)")
	}
}
