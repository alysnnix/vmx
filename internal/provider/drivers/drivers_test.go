package drivers

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/alysnnix/vmx/internal/provider"
)

func TestGitHubParseWebhookRegression(t *testing.T) {
	gh := &GitHub{}
	h := http.Header{"X-Github-Event": []string{"workflow_job"}}
	payload := []byte(`{"action":"queued","workflow_job":{"id":99,"name":"ci","labels":["self-hosted","vmx-alysnnix"]},"repository":{"full_name":"alysnnix/vmx"},"sender":{"login":"Alysnnix"}}`)
	ev, err := gh.ParseWebhook(payload, h)
	if err != nil {
		t.Fatalf("ParseWebhook: %v", err)
	}
	if ev.JobID != 99 || ev.Actor != "alysnnix" || ev.Repo != "alysnnix/vmx" || ev.Action != "queued" {
		t.Fatalf("unexpected event: %+v", ev)
	}

	// Non-workflow_job events must be ignored cleanly.
	ev2, err := gh.ParseWebhook([]byte(`{}`), http.Header{"X-Github-Event": []string{"push"}})
	if err != nil || ev2.Action != "ignored" {
		t.Fatalf("expected ignored event, got %+v err=%v", ev2, err)
	}
}

func TestGitLabAndGiteaParseWebhookRegression(t *testing.T) {
	gl := &GitLab{}
	glPayload := []byte(`{"build_id":7,"build_status":"pending","project_name":"alysnnix/vmx","repository":{"name":"vmx"},"user":{"username":"Alysnnix"},"runner":{"tags":["vmx-alysnnix"]}}`)
	ev, err := gl.ParseWebhook(glPayload, http.Header{"X-Gitlab-Event": []string{"Job Hook"}})
	if err != nil {
		t.Fatalf("GitLab ParseWebhook: %v", err)
	}
	if ev.JobID != 7 || ev.Actor != "alysnnix" || ev.Action != "queued" {
		t.Fatalf("unexpected GitLab event: %+v", ev)
	}

	gt := &Gitea{}
	gtPayload := []byte(`{"action":"queued","workflow_job":{"id":15,"name":"build","labels":["vmx-alysnnix"]},"repository":{"full_name":"alysnnix/vmx"},"sender":{"login":"alysnnix"}}`)
	ev2, err := gt.ParseWebhook(gtPayload, http.Header{"X-Gitea-Event": []string{"workflow_job"}})
	if err != nil || ev2.JobID != 15 || ev2.Actor != "alysnnix" {
		t.Fatalf("unexpected Gitea event: %+v err=%v", ev2, err)
	}
}

func TestRegistryAndEmptySecretFailClosed(t *testing.T) {
	if _, err := provider.Get("nonexistent-provider"); err == nil {
		t.Fatal("expected error for unknown provider")
	}
	for _, name := range []string{"github", "gitlab", "gitea", "bitbucket"} {
		if p, err := provider.Get(name); err != nil || p.Name() != name {
			t.Fatalf("provider.Get(%q) = %v, %v", name, p, err)
		}
	}
	if provider.VerifyHMACSHA256("", []byte("body"), "sha256=abc", "sha256=") {
		t.Fatal("verifyHMACSHA256 must reject empty secret")
	}
}

func TestDriversMintAndPresence(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/repos/o/r/actions/runners/generate-jitconfig":
			_, _ = w.Write([]byte(`{"encoded_jit_config":"GH_JIT"}`))
		case "/api/v4/user/runners":
			_, _ = w.Write([]byte(`{"token":"GL_TOK"}`))
		default:
			w.WriteHeader(http.StatusNoContent)
		}
	}))
	defer srv.Close()

	ctx := context.Background()
	gh := &GitHub{Token: "t", APIBase: srv.URL}
	if c, err := gh.MintRunner(ctx, provider.WebhookEvent{Repo: "o/r"}, "r1", []string{"vmx"}); err != nil || c.Token != "GH_JIT" {
		t.Fatalf("GitHub MintRunner = %+v err=%v", c, err)
	}
	if err := gh.SetOnlinePresence(ctx, "o/r", []string{"aly"}); err != nil {
		t.Fatalf("GitHub SetOnlinePresence: %v", err)
	}

	gl := &GitLab{Token: "t", HostURL: srv.URL}
	if c, err := gl.MintRunner(ctx, provider.WebhookEvent{Repo: "o/r"}, "r1", []string{"vmx"}); err != nil || c.Token != "GL_TOK" {
		t.Fatalf("GitLab MintRunner = %+v err=%v", c, err)
	}
	if !gl.VerifyWebhook("sec", nil, http.Header{"X-Gitlab-Token": {"sec"}}) || gl.VerifyWebhook("sec", nil, http.Header{}) {
		t.Fatal("GitLab VerifyWebhook failed")
	}
}
