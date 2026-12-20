package manifest

import (
	"encoding/json"
	"fmt"
	"html"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"

	"github.com/alysnnix/vmx/internal/controlplane/auth"
)

var (
	validCodeRe = regexp.MustCompile(`^[A-Za-z0-9_-]{1,128}$`)
	httpClient  = &http.Client{Timeout: 20 * time.Second}
)

type hookAttributes struct {
	URL    string `json:"url"`
	Active bool   `json:"active"`
}

type appManifest struct {
	Name               string            `json:"name"`
	URL                string            `json:"url"`
	RedirectURL        string            `json:"redirect_url"`
	Public             bool              `json:"public"`
	HookAttributes     hookAttributes    `json:"hook_attributes"`
	DefaultPermissions map[string]string `json:"default_permissions"`
	DefaultEvents      []string          `json:"default_events"`
}

// ServePage renders the 1-click GitHub App Manifest form.
func ServePage(w http.ResponseWriter, publicURL string) {
	baseURL := strings.TrimRight(publicURL, "/")
	if baseURL == "" {
		http.Error(w, "public URL not configured", http.StatusServiceUnavailable)
		return
	}
	payload := appManifest{
		Name: "vmx-local-ci", URL: baseURL, RedirectURL: baseURL + "/setup/callback", Public: false,
		HookAttributes: hookAttributes{URL: baseURL + "/webhooks/github", Active: true},
		DefaultPermissions: map[string]string{
			"actions": "read", "administration": "write",
			"variables": "write", "organization_self_hosted_runners": "write",
		},
		DefaultEvents: []string{"workflow_job"},
	}
	raw, _ := json.Marshal(payload)
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	fmt.Fprintf(w, `<!doctype html>
<html><body style="font-family:sans-serif;max-width:520px;margin:48px auto">
<h2>Create vmx GitHub App</h2>
<p>Click below to register your vmx GitHub App with pre-configured permissions and webhook.</p>
<form action="https://github.com/settings/apps/new" method="post">
  <input type="hidden" name="manifest" value="%s">
  <button type="submit" style="padding:10px 18px;font-size:16px;cursor:pointer">Create GitHub App</button>
</form>
</body></html>`, html.EscapeString(string(raw)))
}

// ServeCallback exchanges a manifest conversion code with GitHub.
func ServeCallback(w http.ResponseWriter, r *http.Request, authToken string) {
	if authToken != "" && !auth.BearerMatch(r.Header.Get("Authorization"), authToken) {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}
	code := r.URL.Query().Get("code")
	if !validCodeRe.MatchString(code) {
		http.Error(w, "invalid code", http.StatusBadRequest)
		return
	}
	endpoint := fmt.Sprintf("https://api.github.com/app-manifests/%s/conversions", url.PathEscape(code))
	req, err := http.NewRequestWithContext(r.Context(), http.MethodPost, endpoint, nil)
	if err != nil {
		http.Error(w, "request error", http.StatusInternalServerError)
		return
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	resp, err := httpClient.Do(req)
	if err != nil {
		http.Error(w, "upstream error", http.StatusBadGateway)
		return
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(resp.StatusCode)
	_, _ = w.Write(body)
}
