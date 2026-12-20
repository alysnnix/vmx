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

// GitHub implements provider.Provider for GitHub Actions (cloud or GitHub Enterprise).
type GitHub struct {
	Token   string
	APIBase string // defaults to https://api.github.com
}

func (g *GitHub) Name() string { return "github" }

func (g *GitHub) apiBase() string {
	if g.APIBase != "" {
		return strings.TrimRight(g.APIBase, "/")
	}
	return "https://api.github.com"
}

func (g *GitHub) VerifyWebhook(secret string, payload []byte, headers http.Header) bool {
	return provider.VerifyHMACSHA256(secret, payload, headers.Get("X-Hub-Signature-256"), "sha256=")
}

func (g *GitHub) ParseWebhook(payload []byte, headers http.Header) (*provider.WebhookEvent, error) {
	if headers.Get("X-GitHub-Event") != "workflow_job" {
		return &provider.WebhookEvent{Provider: "github", Action: "ignored"}, nil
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
		Provider: "github", Action: raw.Action, JobID: raw.WorkflowJob.ID,
		Repo: raw.Repository.FullName, Actor: strings.ToLower(strings.TrimSpace(raw.Sender.Login)),
		Labels: raw.WorkflowJob.Labels, HostURL: "https://github.com",
	}, nil
}

type githubJITRequest struct {
	Name          string   `json:"name"`
	RunnerGroupID int      `json:"runner_group_id"`
	Labels        []string `json:"labels"`
}

func (g *GitHub) MintRunner(ctx context.Context, ev provider.WebhookEvent, runnerName string, labels []string) (*provider.RunnerCreds, error) {
	body, _ := json.Marshal(githubJITRequest{Name: runnerName, RunnerGroupID: 1, Labels: labels})
	url := fmt.Sprintf("%s/repos/%s/actions/runners/generate-jitconfig", g.apiBase(), ev.Repo)
	resp, err := provider.DoBearerJSON(ctx, http.MethodPost, url, g.Token, body)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		b, _ := io.ReadAll(resp.Body)
		return nil, fmt.Errorf("github generate-jitconfig HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(b)))
	}
	var out struct {
		EncodedJITConfig string `json:"encoded_jit_config"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		return nil, err
	}
	return &provider.RunnerCreds{Provider: "github", RunnerType: "github-jit", Token: out.EncodedJITConfig, HostURL: ev.HostURL}, nil
}

func (g *GitHub) SetOnlinePresence(ctx context.Context, repo string, logins []string) error {
	val, _ := json.Marshal(logins)
	body, _ := json.Marshal(map[string]string{"name": "VMX_ONLINE", "value": string(val)})
	patchURL := fmt.Sprintf("%s/repos/%s/actions/variables/VMX_ONLINE", g.apiBase(), repo)
	resp, err := provider.DoBearerJSON(ctx, http.MethodPatch, patchURL, g.Token, body)
	if err != nil {
		return err
	}
	resp.Body.Close()
	if resp.StatusCode == http.StatusNoContent || resp.StatusCode == http.StatusOK {
		return nil
	}
	postURL := fmt.Sprintf("%s/repos/%s/actions/variables", g.apiBase(), repo)
	resp2, err := provider.DoBearerJSON(ctx, http.MethodPost, postURL, g.Token, body)
	if err != nil {
		return err
	}
	defer resp2.Body.Close()
	if resp2.StatusCode < 200 || resp2.StatusCode >= 300 {
		return fmt.Errorf("github create VMX_ONLINE HTTP %d", resp2.StatusCode)
	}
	return nil
}

func init() {
	provider.Register(&GitHub{})
	provider.Register(&GitLab{})
	provider.Register(&Gitea{})
	provider.Register(&Bitbucket{})
}
