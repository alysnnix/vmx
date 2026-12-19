package controlplane

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestWebhookRejectsInvalidOrMissingSignature(t *testing.T) {
	ts := httptest.NewServer(New(Config{WebhookSecret: "s3cr3t"}).Handler())
	defer ts.Close()

	payload := []byte(`{"action":"queued"}`)
	for _, sig := range []string{"", "sha256=deadbeef", "md5=abc"} {
		req, _ := http.NewRequest(http.MethodPost, ts.URL+"/webhooks/github", bytes.NewReader(payload))
		req.Header.Set("X-GitHub-Event", "workflow_job")
		if sig != "" {
			req.Header.Set("X-Hub-Signature-256", sig)
		}
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatalf("request failed: %v", err)
		}
		resp.Body.Close()
		if resp.StatusCode != http.StatusUnauthorized {
			t.Errorf("sig=%q: expected 401, got %d", sig, resp.StatusCode)
		}
	}
}

func TestWSRejectsBadAuthAndMissingLogin(t *testing.T) {
	ts := httptest.NewServer(New(Config{AuthToken: "valid-token"}).Handler())
	defer ts.Close()

	// Wrong bearer token -> 401
	req1, _ := http.NewRequest(http.MethodGet, ts.URL+"/ws", nil)
	req1.Header.Set("Authorization", "Bearer wrong")
	req1.Header.Set("X-VMX-Login", "alysnnix")
	resp1, err := http.DefaultClient.Do(req1)
	if err != nil {
		t.Fatalf("req1 failed: %v", err)
	}
	resp1.Body.Close()
	if resp1.StatusCode != http.StatusUnauthorized {
		t.Errorf("expected 401 for bad bearer token, got %d", resp1.StatusCode)
	}

	// Missing X-VMX-Login -> 400
	req2, _ := http.NewRequest(http.MethodGet, ts.URL+"/ws", nil)
	req2.Header.Set("Authorization", "Bearer valid-token")
	resp2, err := http.DefaultClient.Do(req2)
	if err != nil {
		t.Fatalf("req2 failed: %v", err)
	}
	resp2.Body.Close()
	if resp2.StatusCode != http.StatusBadRequest {
		t.Errorf("expected 400 for missing login, got %d", resp2.StatusCode)
	}
}
