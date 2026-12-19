package controlplane

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"

	"github.com/alysnnix/vmx/internal/protocol"
)

type fakeGH struct {
	jitCalls int
	lastVar  []string
}

func (f *fakeGH) GenerateJITConfig(_ context.Context, _, _ string, _ []string) (string, error) {
	f.jitCalls++
	return "fake-jit-base64", nil
}

func (f *fakeGH) SetOnlineVar(_ context.Context, _ string, online []string) error {
	f.lastVar = append([]string(nil), online...)
	return nil
}

func sign(secret string, payload []byte) string {
	m := hmac.New(sha256.New, []byte(secret))
	m.Write(payload)
	return "sha256=" + hex.EncodeToString(m.Sum(nil))
}

func TestWebhookDispatchAndActorEnforcement(t *testing.T) {
	gh := &fakeGH{}
	srv := New(Config{
		WebhookSecret: "topsecret",
		AuthToken:     "daemon-tok",
		GitHub:        gh,
	})
	ts := httptest.NewServer(srv.Handler())
	defer ts.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	wsURL := "ws" + strings.TrimPrefix(ts.URL, "http") + "/ws"
	conn, _, err := websocket.Dial(ctx, wsURL, &websocket.DialOptions{
		HTTPHeader: http.Header{
			"Authorization": []string{"Bearer daemon-tok"},
			"X-VMX-Login":   []string{"alysnnix"},
		},
	})
	if err != nil {
		t.Fatalf("ws dial failed: %v", err)
	}
	defer conn.Close(websocket.StatusNormalClosure, "")

	// 1. Mismatched actor must be rejected with 403 and never generate JIT.
	badPayload := []byte(`{"action":"queued","workflow_job":{"id":10,"labels":["vmx-alysnnix"]},"repository":{"full_name":"alysnnix/vmx"},"sender":{"login":"guilherme"}}`)
	reqBad, _ := http.NewRequest(http.MethodPost, ts.URL+"/webhooks/github", bytes.NewReader(badPayload))
	reqBad.Header.Set("X-GitHub-Event", "workflow_job")
	reqBad.Header.Set("X-Hub-Signature-256", sign("topsecret", badPayload))
	respBad, err := http.DefaultClient.Do(reqBad)
	if err != nil {
		t.Fatalf("bad webhook request failed: %v", err)
	}
	respBad.Body.Close()
	if respBad.StatusCode != http.StatusForbidden {
		t.Fatalf("expected 403 for actor mismatch, got %d", respBad.StatusCode)
	}
	if gh.jitCalls != 0 {
		t.Fatalf("expected 0 JIT calls on actor mismatch, got %d", gh.jitCalls)
	}

	// 2. Matching actor dispatches run_job to the connected daemon over WS.
	goodPayload := []byte(`{"action":"queued","workflow_job":{"id":42,"labels":["vmx-alysnnix"]},"repository":{"full_name":"alysnnix/vmx"},"sender":{"login":"alysnnix"}}`)
	reqGood, _ := http.NewRequest(http.MethodPost, ts.URL+"/webhooks/github", bytes.NewReader(goodPayload))
	reqGood.Header.Set("X-GitHub-Event", "workflow_job")
	reqGood.Header.Set("X-Hub-Signature-256", sign("topsecret", goodPayload))
	respGood, err := http.DefaultClient.Do(reqGood)
	if err != nil {
		t.Fatalf("good webhook request failed: %v", err)
	}
	respGood.Body.Close()
	if respGood.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 for matching actor, got %d", respGood.StatusCode)
	}

	_, msg, err := conn.Read(ctx)
	if err != nil {
		t.Fatalf("ws read failed: %v", err)
	}
	var env protocol.Envelope
	if err := json.Unmarshal(msg, &env); err != nil {
		t.Fatalf("unmarshal envelope: %v", err)
	}
	if env.Type != protocol.TypeRunJob {
		t.Fatalf("expected %q, got %q", protocol.TypeRunJob, env.Type)
	}
	var job protocol.RunJob
	if err := json.Unmarshal(env.Payload, &job); err != nil {
		t.Fatalf("unmarshal job: %v", err)
	}
	if job.JobID != 42 || job.ExpectedActor != "alysnnix" || job.JITConfig != "fake-jit-base64" {
		t.Fatalf("unexpected dispatched job: %+v", job)
	}
}
