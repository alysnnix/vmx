package controlplane

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
)

// RESTGitHubClient implements GitHubClient using a GitHub token.
type RESTGitHubClient struct {
	Token string
}

// GenerateJITConfig calls GitHub's generate-jitconfig endpoint for a repository.
func (c *RESTGitHubClient) GenerateJITConfig(ctx context.Context, fullRepo, runnerName string, labels []string) (string, error) {
	payload, _ := json.Marshal(map[string]any{
		"name": runnerName, "runner_group_id": 1, "labels": labels,
	})
	url := fmt.Sprintf("https://api.github.com/repos/%s/actions/runners/generate-jitconfig", fullRepo)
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

// SetOnlineVar creates or updates the VMX_ONLINE repository variable.
func (c *RESTGitHubClient) SetOnlineVar(ctx context.Context, fullRepo string, onlineLogins []string) error {
	valBytes, _ := json.Marshal(onlineLogins)
	body, _ := json.Marshal(map[string]string{"name": "VMX_ONLINE", "value": string(valBytes)})

	patchURL := fmt.Sprintf("https://api.github.com/repos/%s/actions/variables/VMX_ONLINE", fullRepo)
	resp, err := c.doJSON(ctx, http.MethodPatch, patchURL, body)
	if err != nil {
		return err
	}
	resp.Body.Close()
	if resp.StatusCode == http.StatusNoContent || resp.StatusCode == http.StatusOK {
		return nil
	}

	postURL := fmt.Sprintf("https://api.github.com/repos/%s/actions/variables", fullRepo)
	resp2, err := c.doJSON(ctx, http.MethodPost, postURL, body)
	if err != nil {
		return err
	}
	defer resp2.Body.Close()
	if resp2.StatusCode < 200 || resp2.StatusCode >= 300 {
		b, _ := io.ReadAll(resp2.Body)
		return fmt.Errorf("create VMX_ONLINE HTTP %d: %s", resp2.StatusCode, strings.TrimSpace(string(b)))
	}
	return nil
}

func (c *RESTGitHubClient) doJSON(ctx context.Context, method, url string, body []byte) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, method, url, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+c.Token)
	return http.DefaultClient.Do(req)
}
