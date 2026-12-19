package controlplane

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
)

func (s *Server) handleManifestPage(w http.ResponseWriter, r *http.Request) {
	baseURL := strings.TrimRight(s.cfg.PublicURL, "/")
	if baseURL == "" {
		scheme := "http"
		if r.TLS != nil {
			scheme = "https"
		}
		baseURL = scheme + "://" + r.Host
	}

	manifest := map[string]any{
		"name":         "vmx-local-ci",
		"url":          baseURL,
		"redirect_url": baseURL + "/setup/callback",
		"public":       false,
		"hook_attributes": map[string]any{
			"url":    baseURL + "/webhooks/github",
			"active": true,
		},
		"default_permissions": map[string]string{
			"actions":                          "read",
			"administration":                   "write",
			"variables":                        "write",
			"organization_self_hosted_runners": "write",
		},
		"default_events": []string{"workflow_job"},
	}
	raw, _ := json.Marshal(manifest)

	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	fmt.Fprintf(w, `<!doctype html>
<html><body style="font-family:sans-serif;max-width:520px;margin:48px auto">
<h2>Create vmx GitHub App</h2>
<p>Click below to register your vmx GitHub App with pre-configured permissions and webhook.</p>
<form action="https://github.com/settings/apps/new" method="post">
  <input type="hidden" name="manifest" value='%s'>
  <button type="submit" style="padding:10px 18px;font-size:16px;cursor:pointer">Create GitHub App</button>
</form>
</body></html>`, string(raw))
}

func (s *Server) handleManifestCallback(w http.ResponseWriter, r *http.Request) {
	code := r.URL.Query().Get("code")
	if code == "" {
		http.Error(w, "missing code", http.StatusBadRequest)
		return
	}
	url := fmt.Sprintf("https://api.github.com/app-manifests/%s/conversions", code)
	req, err := http.NewRequestWithContext(r.Context(), http.MethodPost, url, nil)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadGateway)
		return
	}
	defer resp.Body.Close()

	body, _ := io.ReadAll(resp.Body)
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(resp.StatusCode)
	_, _ = w.Write(body)
}
