package drivers

import (
	"github.com/alysnnix/vmx/internal/provider"

	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
)

// Gitea implements provider.Provider for self-hosted Gitea and Forgejo Actions instances.
type Gitea struct {
	Token   string
	HostURL string // e.g. https://git.example.com
}

func (g *Gitea) Name() string { return "gitea" }

func (g *Gitea) hostURL() string {
	return strings.TrimRight(g.HostURL, "/")
}

// VerifyWebhook validates Gitea/Forgejo X-Gitea-Signature HMAC-SHA256 hex digest.
func (g *Gitea) VerifyWebhook(secret string, payload []byte, headers http.Header) bool {
	return provider.VerifyHMACSHA256(secret, payload, headers.Get("X-Gitea-Signature"), "")
}

// ParseWebhook normalizes a Gitea/Forgejo workflow_job webhook payload.
func (g *Gitea) ParseWebhook(payload []byte, headers http.Header) (*provider.WebhookEvent, error) {
	evName := headers.Get("X-Gitea-Event")
	if evName != "workflow_job" && evName != "action_run_job" {
		return &provider.WebhookEvent{Provider: "gitea", Action: "ignored"}, nil
	}
	var raw struct {
		Action      string `json:"action"`
		WorkflowJob struct {
			ID     int64    `json:"id"`
			Labels []string `json:"labels"`
		} `json:"workflow_job"`
		Repository struct {
			FullName string `json:"full_name"`
		} `json:"repository"`
		Sender struct {
			Login string `json:"login"`
		} `json:"sender"`
	}
	if err := json.Unmarshal(payload, &raw); err != nil {
		return nil, err
	}
	return &provider.WebhookEvent{
		Provider: "gitea", Action: raw.Action, JobID: raw.WorkflowJob.ID,
		Repo: raw.Repository.FullName, Actor: strings.ToLower(strings.TrimSpace(raw.Sender.Login)),
		Labels: raw.WorkflowJob.Labels, HostURL: g.hostURL(),
	}, nil
}

// MintRunner requests a repository runner registration token from Gitea/Forgejo.
func (g *Gitea) MintRunner(ctx context.Context, ev provider.WebhookEvent, _ string, _ []string) (*provider.RunnerCreds, error) {
	if g.hostURL() == "" {
		return nil, fmt.Errorf("gitea HostURL is required")
	}
	url := fmt.Sprintf("%s/api/v1/repos/%s/actions/runners/registration-token", g.hostURL(), ev.Repo)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "token "+g.Token)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		b, _ := io.ReadAll(resp.Body)
		return nil, fmt.Errorf("gitea registration-token HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(b)))
	}
	var out struct {
		Token string `json:"token"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		return nil, err
	}
	return &provider.RunnerCreds{Provider: "gitea", RunnerType: "gitea-act", Token: out.Token, HostURL: g.hostURL()}, nil
}

// SetOnlinePresence is a no-op for Gitea/Forgejo until repo vars API is enabled.
func (g *Gitea) SetOnlinePresence(_ context.Context, _ string, _ []string) error { return nil }
