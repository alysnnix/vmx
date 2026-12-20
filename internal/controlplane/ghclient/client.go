package ghclient

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
)

// Client implements GitHubClient using a GitHub token.
type Client struct {
	Token   string
	APIBase string
}

func (c *Client) apiBase() string {
	if c.APIBase != "" {
		return strings.TrimRight(c.APIBase, "/")
	}
	return "https://api.github.com"
}

type jitConfigRequest struct {
	Name          string   `json:"name"`
	RunnerGroupID int      `json:"runner_group_id"`
	Labels        []string `json:"labels"`
}

// GenerateJITConfig calls GitHub's generate-jitconfig endpoint for a repository.
func (c *Client) GenerateJITConfig(ctx context.Context, fullRepo, runnerName string, labels []string) (string, error) {
	payload, _ := json.Marshal(jitConfigRequest{Name: runnerName, RunnerGroupID: 1, Labels: labels})
	url := fmt.Sprintf("%s/repos/%s/actions/runners/generate-jitconfig", c.apiBase(), fullRepo)
	resp, err := c.doJSON(ctx, http.MethodPost, url, payload)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		b, _ := io.ReadAll(resp.Body)
		return "", fmt.Errorf("HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(b)))
	}
	var parsed struct {
		EncodedJITConfig string `json:"encoded_jit_config"`
	}
	return parsed.EncodedJITConfig, json.NewDecoder(resp.Body).Decode(&parsed)
}

// SetOnlineVar creates or updates VMX_ONLINE and VMX_RUNNER repository variables.
func (c *Client) SetOnlineVar(ctx context.Context, fullRepo string, onlineLogins []string) error {
	valBytes, _ := json.Marshal(onlineLogins)
	if err := c.SetRepoVar(ctx, fullRepo, "VMX_ONLINE", string(valBytes)); err != nil {
		return err
	}
	if len(onlineLogins) > 0 {
		return c.SetRepoVar(ctx, fullRepo, "VMX_RUNNER", "vmx-"+onlineLogins[0])
	}
	return c.DeleteRepoVar(ctx, fullRepo, "VMX_RUNNER")
}

func (c *Client) doJSON(ctx context.Context, method, url string, body []byte) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, method, url, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+c.Token)
	return http.DefaultClient.Do(req)
}
