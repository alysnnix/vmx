package setup

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"strings"
)

type ghContentItem struct {
	Name     string `json:"name"`
	Type     string `json:"type"`
	Content  string `json:"content"`
	Encoding string `json:"encoding"`
}

func detectGitHubToken(ctx context.Context) string {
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

func inspectRepo(ctx context.Context, owner, repo, token string) (rootFiles []string, workflows []string, err error) {
	items, err := fetchContents(ctx, fmt.Sprintf("https://api.github.com/repos/%s/%s/contents", owner, repo), token)
	if err != nil {
		return nil, nil, err
	}
	for _, it := range items {
		rootFiles = append(rootFiles, it.Name)
	}
	wfItems, err := fetchContents(ctx, fmt.Sprintf("https://api.github.com/repos/%s/%s/contents/.github/workflows", owner, repo), token)
	if err == nil {
		for _, wf := range wfItems {
			if wf.Type != "file" {
				continue
			}
			url := fmt.Sprintf("https://api.github.com/repos/%s/%s/contents/.github/workflows/%s", owner, repo, wf.Name)
			if body, err := fetchFileContent(ctx, url, token); err == nil {
				workflows = append(workflows, body)
			}
		}
	}
	return rootFiles, workflows, nil
}

func fetchContents(ctx context.Context, apiURL, token string) ([]ghContentItem, error) {
	resp, err := ghGet(ctx, apiURL, token)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	var items []ghContentItem
	return items, json.NewDecoder(resp.Body).Decode(&items)
}

func fetchFileContent(ctx context.Context, apiURL, token string) (string, error) {
	resp, err := ghGet(ctx, apiURL, token)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	var item ghContentItem
	if err := json.NewDecoder(resp.Body).Decode(&item); err != nil {
		return "", err
	}
	if item.Encoding == "base64" {
		raw, err := base64.StdEncoding.DecodeString(strings.ReplaceAll(item.Content, "\n", ""))
		if err != nil {
			return "", err
		}
		return string(raw), nil
	}
	return item.Content, nil
}

func ghGet(ctx context.Context, apiURL, token string) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, apiURL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode != http.StatusOK {
		resp.Body.Close()
		return nil, fmt.Errorf("GitHub API %s returned HTTP %d", apiURL, resp.StatusCode)
	}
	return resp, nil
}
