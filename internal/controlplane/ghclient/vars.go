package ghclient

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"strings"
	"time"
)

// ActorVarName returns the GitHub Actions repository variable name for a user login
// (e.g. "alysnnix" -> "VMX_ALYSNNIX", "my-user" -> "VMX_MY_USER").
func ActorVarName(login string) string {
	var b strings.Builder
	b.WriteString("VMX_")
	for _, r := range strings.ToUpper(strings.TrimSpace(login)) {
		if (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
		} else {
			b.WriteByte('_')
		}
	}
	return b.String()
}

// SetRepoVar creates or updates a GitHub Actions repository variable.
func (c *Client) SetRepoVar(ctx context.Context, fullRepo, name, value string) error {
	base := c.apiBase()
	body, _ := json.Marshal(map[string]string{"name": name, "value": value})

	patchURL := fmt.Sprintf("%s/repos/%s/actions/variables/%s", base, fullRepo, name)
	resp, err := c.doJSON(ctx, http.MethodPatch, patchURL, body)
	if err != nil {
		return err
	}
	resp.Body.Close()
	if resp.StatusCode == http.StatusNoContent || resp.StatusCode == http.StatusOK {
		return nil
	}

	postURL := fmt.Sprintf("%s/repos/%s/actions/variables", base, fullRepo)
	resp2, err := c.doJSON(ctx, http.MethodPost, postURL, body)
	if err != nil {
		return err
	}
	defer resp2.Body.Close()
	if resp2.StatusCode < 200 || resp2.StatusCode >= 300 {
		b, _ := io.ReadAll(resp2.Body)
		return fmt.Errorf("create %s HTTP %d: %s", name, resp2.StatusCode, strings.TrimSpace(string(b)))
	}
	return nil
}

// DeleteRepoVar deletes a GitHub Actions repository variable (404 is treated as success).
func (c *Client) DeleteRepoVar(ctx context.Context, fullRepo, name string) error {
	url := fmt.Sprintf("%s/repos/%s/actions/variables/%s", c.apiBase(), fullRepo, name)
	resp, err := c.doJSON(ctx, http.MethodDelete, url, nil)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusNoContent || resp.StatusCode == http.StatusNotFound || resp.StatusCode == http.StatusOK {
		return nil
	}
	b, _ := io.ReadAll(resp.Body)
	return fmt.Errorf("delete %s HTTP %d: %s", name, resp.StatusCode, strings.TrimSpace(string(b)))
}

// SetActorVar sets VMX_<LOGIN> = "vmx-<login>" when online, or deletes it when offline.
func (c *Client) SetActorVar(ctx context.Context, fullRepo, login string, online bool) error {
	login = strings.ToLower(strings.TrimSpace(login))
	if login == "" {
		return nil
	}
	name := ActorVarName(login)
	if online {
		return c.SetRepoVar(ctx, fullRepo, name, "vmx-"+login)
	}
	return c.DeleteRepoVar(ctx, fullRepo, name)
}

// PresenceClient is the minimal subset of GitHubClient needed to sync online presence.
type PresenceClient interface {
	SetOnlineVar(ctx context.Context, fullRepo string, onlineLogins []string) error
}

// SyncPresence updates VMX_ONLINE and VMX_<LOGIN> across all managed repositories.
func SyncPresence(gh PresenceClient, repos []string, login string, isOnline bool, online []string, logger *log.Logger) {
	if gh == nil || len(repos) == 0 {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	actorSyncer, hasActor := gh.(interface {
		SetActorVar(context.Context, string, string, bool) error
	})
	for _, repo := range repos {
		if err := gh.SetOnlineVar(ctx, repo, online); err != nil && logger != nil {
			logger.Printf("sync VMX_ONLINE for %s failed: %v", repo, err)
		}
		if hasActor {
			_ = actorSyncer.SetActorVar(ctx, repo, login, isOnline)
		}
	}
}
