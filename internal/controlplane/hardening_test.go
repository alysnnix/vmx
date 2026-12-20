package controlplane

import (
	"bytes"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func signTestPayload(secret string, payload []byte) string {
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write(payload)
	return "sha256=" + hex.EncodeToString(mac.Sum(nil))
}

func TestVerifySignatureRejectsEmptySecret(t *testing.T) {
	if VerifySignature("", []byte("payload"), "sha256=abc") {
		t.Fatal("VerifySignature must reject empty secret")
	}
}

func TestManifestSecurityHardening(t *testing.T) {
	srv := New(Config{PublicURL: "https://vmx.example.com/'><script>", AuthToken: "secret-tok"})
	h := srv.Handler()

	// Single quotes and HTML tags in PublicURL must be escaped in manifest page.
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/setup/manifest", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("manifest status = %d", rec.Code)
	}
	if strings.Contains(rec.Body.String(), "<script>") {
		t.Fatalf("unescaped script tag in manifest page: %s", rec.Body.String())
	}

	// Callback without Authorization must fail with 401.
	rec2 := httptest.NewRecorder()
	h.ServeHTTP(rec2, httptest.NewRequest(http.MethodGet, "/setup/callback?code=valid123", nil))
	if rec2.Code != http.StatusUnauthorized {
		t.Fatalf("unauthenticated callback status = %d, want 401", rec2.Code)
	}

	// Callback with path traversal code must fail with 400.
	req3 := httptest.NewRequest(http.MethodGet, "/setup/callback?code=../../repos", nil)
	req3.Header.Set("Authorization", "Bearer secret-tok")
	rec3 := httptest.NewRecorder()
	h.ServeHTTP(rec3, req3)
	if rec3.Code != http.StatusBadRequest {
		t.Fatalf("traversal callback status = %d, want 400", rec3.Code)
	}
}

func TestWebhookRepoAllowlistAndTraversal(t *testing.T) {
	srv := New(Config{
		WebhookSecret: "whsec",
		ManagedRepos:  []string{"alysnnix/vmx"},
	})
	h := srv.Handler()

	send := func(repo string) int {
		payload := []byte(`{"action":"queued","repository":{"full_name":"` + repo + `"},"sender":{"login":"alysnnix"},"workflow_job":{"id":1,"labels":["vmx-alysnnix"]}}`)
		req := httptest.NewRequest(http.MethodPost, "/webhooks/github", bytes.NewReader(payload))
		req.Header.Set("X-GitHub-Event", "workflow_job")
		req.Header.Set("X-Hub-Signature-256", signTestPayload("whsec", payload))
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		return rec.Code
	}

	if code := send("evil/repo"); code != http.StatusForbidden {
		t.Fatalf("unmanaged repo status = %d, want 403", code)
	}
	if code := send("../../etc"); code != http.StatusBadRequest {
		t.Fatalf("traversal repo status = %d, want 400", code)
	}
}

func TestWSAuthRequiresBearerPrefix(t *testing.T) {
	srv := New(Config{AuthToken: "tok123"})
	h := srv.Handler()

	req := httptest.NewRequest(http.MethodGet, "/ws", nil)
	req.Header.Set("Authorization", "tok123")
	req.Header.Set("X-VMX-Login", "alysnnix")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("missing Bearer prefix status = %d, want 401", rec.Code)
	}
}
