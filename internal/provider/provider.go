package provider

import (
	"context"
	"net/http"
)

// WebhookEvent is the normalized CI job event emitted by any Git provider.
type WebhookEvent struct {
	Provider string
	Action   string // "queued", "completed", "ignored"
	JobID    int64
	Repo     string // "owner/repo"
	Actor    string // triggering username (lowercase)
	Labels   []string
	HostURL  string // e.g. "https://github.com", "https://gitlab.com", "https://git.company.com"
}

// RunnerCreds holds ephemeral single-job runner credentials minted by a provider.
type RunnerCreds struct {
	Provider   string
	RunnerType string // "github-jit", "gitlab-runner", "gitea-act", "bitbucket"
	Token      string // JIT base64 config or ephemeral registration token
	HostURL    string
}

// Provider abstracts a Git/CI platform (GitHub, GitLab, Gitea/Forgejo, Bitbucket, self-hosted).
type Provider interface {
	Name() string
	VerifyWebhook(secret string, payload []byte, headers http.Header) bool
	ParseWebhook(payload []byte, headers http.Header) (*WebhookEvent, error)
	MintRunner(ctx context.Context, ev WebhookEvent, runnerName string, labels []string) (*RunnerCreds, error)
	SetOnlinePresence(ctx context.Context, repo string, logins []string) error
}
