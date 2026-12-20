package drivers

import (
	"github.com/alysnnix/vmx/internal/provider"

	"context"
	"crypto/subtle"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
)

// GitLab implements provider.Provider for GitLab.com and self-hosted GitLab instances.
type GitLab struct {
	Token   string
	HostURL string // defaults to https://gitlab.com
}

func (g *GitLab) Name() string { return "gitlab" }

func (g *GitLab) hostURL() string {
	if g.HostURL != "" {
		return strings.TrimRight(g.HostURL, "/")
	}
	return "https://gitlab.com"
}

// VerifyWebhook validates GitLab's X-Gitlab-Token shared secret header.
func (g *GitLab) VerifyWebhook(secret string, _ []byte, headers http.Header) bool {
	got := headers.Get("X-Gitlab-Token")
	if secret == "" || got == "" {
		return false
	}
	return subtle.ConstantTimeCompare([]byte(secret), []byte(got)) == 1
}

// ParseWebhook normalizes a GitLab "Job Hook" payload into a provider.WebhookEvent.
func (g *GitLab) ParseWebhook(payload []byte, headers http.Header) (*provider.WebhookEvent, error) {
	if headers.Get("X-Gitlab-Event") != "Job Hook" {
		return &provider.WebhookEvent{Provider: "gitlab", Action: "ignored"}, nil
	}
	var raw struct {
		BuildID     int64  `json:"build_id"`
		BuildStatus string `json:"build_status"`
		ProjectName string `json:"project_name"`
		Repository  struct {
			Name string `json:"name"`
		} `json:"repository"`
		User struct {
			Username string `json:"username"`
		} `json:"user"`
		Runner struct {
			Tags []string `json:"tags"`
		} `json:"runner"`
	}
	if err := json.Unmarshal(payload, &raw); err != nil {
		return nil, err
	}
	action := "ignored"
	switch raw.BuildStatus {
	case "pending", "created":
		action = "queued"
	case "success", "failed", "canceled":
		action = "completed"
	}
	repo := raw.ProjectName
	if repo == "" {
		repo = raw.Repository.Name
	}
	return &provider.WebhookEvent{
		Provider: "gitlab", Action: action, JobID: raw.BuildID, Repo: repo,
		Actor:  strings.ToLower(strings.TrimSpace(raw.User.Username)),
		Labels: raw.Runner.Tags, HostURL: g.hostURL(),
	}, nil
}

type gitlabRunnerRequest struct {
	RunnerType  string   `json:"runner_type"`
	Description string   `json:"description"`
	TagList     []string `json:"tag_list"`
	RunUntagged bool     `json:"run_untagged"`
}

// MintRunner creates an ephemeral GitLab runner via POST /api/v4/user/runners.
func (g *GitLab) MintRunner(ctx context.Context, ev provider.WebhookEvent, runnerName string, labels []string) (*provider.RunnerCreds, error) {
	body, _ := json.Marshal(gitlabRunnerRequest{
		RunnerType: "instance_type", Description: runnerName, TagList: labels, RunUntagged: false,
	})
	url := g.hostURL() + "/api/v4/user/runners"
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, strings.NewReader(string(body)))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("PRIVATE-TOKEN", g.Token)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		b, _ := io.ReadAll(resp.Body)
		return nil, fmt.Errorf("gitlab mint runner HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(b)))
	}
	var out struct {
		Token string `json:"token"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		return nil, err
	}
	return &provider.RunnerCreds{Provider: "gitlab", RunnerType: "gitlab-runner", Token: out.Token, HostURL: g.hostURL()}, nil
}

// SetOnlinePresence is a no-op on GitLab unless project variables API is configured.
func (g *GitLab) SetOnlinePresence(_ context.Context, _ string, _ []string) error { return nil }
