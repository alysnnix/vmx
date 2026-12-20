package provider

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
)

// Bitbucket implements Provider for Bitbucket Cloud Pipelines runners.
type Bitbucket struct {
	Token string
}

func (b *Bitbucket) Name() string { return "bitbucket" }

// VerifyWebhook validates Bitbucket's X-Hub-Signature HMAC-SHA256 header.
func (b *Bitbucket) VerifyWebhook(secret string, payload []byte, headers http.Header) bool {
	return verifyHMACSHA256(secret, payload, headers.Get("X-Hub-Signature"), "sha256=")
}

// ParseWebhook normalizes a Bitbucket pipeline status webhook event.
func (b *Bitbucket) ParseWebhook(payload []byte, headers http.Header) (*WebhookEvent, error) {
	if !strings.HasPrefix(headers.Get("X-Event-Key"), "repo:commit_status") {
		return &WebhookEvent{Provider: "bitbucket", Action: "ignored"}, nil
	}
	var raw struct {
		Actor struct {
			Nickname string `json:"nickname"`
		} `json:"actor"`
		Repository struct {
			FullName string `json:"full_name"`
		} `json:"repository"`
		CommitStatus struct {
			State string `json:"state"`
		} `json:"commit_status"`
	}
	if err := json.Unmarshal(payload, &raw); err != nil {
		return nil, err
	}
	action := "ignored"
	if raw.CommitStatus.State == "INPROGRESS" {
		action = "queued"
	}
	return &WebhookEvent{
		Provider: "bitbucket", Action: action, Repo: raw.Repository.FullName,
		Actor: strings.ToLower(strings.TrimSpace(raw.Actor.Nickname)), HostURL: "https://bitbucket.org",
	}, nil
}

// MintRunner returns configured Bitbucket runner credentials.
func (b *Bitbucket) MintRunner(_ context.Context, _ WebhookEvent, _ string, _ []string) (*RunnerCreds, error) {
	if b.Token == "" {
		return nil, fmt.Errorf("bitbucket runner token is required")
	}
	return &RunnerCreds{Provider: "bitbucket", RunnerType: "bitbucket", Token: b.Token, HostURL: "https://bitbucket.org"}, nil
}

// SetOnlinePresence is a no-op for Bitbucket Pipelines.
func (b *Bitbucket) SetOnlinePresence(_ context.Context, _ string, _ []string) error { return nil }
