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

func dialTestDaemon(t *testing.T, ctx context.Context, baseURL, token, login string) *websocket.Conn {
	t.Helper()
	conn, _, err := websocket.Dial(ctx, "ws"+strings.TrimPrefix(baseURL, "http")+"/ws", &websocket.DialOptions{
		HTTPHeader: http.Header{"Authorization": {"Bearer " + token}, "X-VMX-Login": {login}},
	})
	if err != nil {
		t.Fatalf("ws dial failed: %v", err)
	}
	for range 25 {
		if resp, err := http.Get(baseURL + "/status"); err == nil {
			var st StatusResponse
			_ = json.NewDecoder(resp.Body).Decode(&st)
			resp.Body.Close()
			if len(st.OnlineDaemons) > 0 {
				return conn
			}
		}
		time.Sleep(10 * time.Millisecond)
	}
	return conn
}
func postSignedWebhook(t *testing.T, baseURL, secret, payload string) int {
	t.Helper()
	req, _ := http.NewRequest(http.MethodPost, baseURL+"/webhooks/github", bytes.NewReader([]byte(payload)))
	req.Header.Set("X-GitHub-Event", "workflow_job")
	req.Header.Set("X-Hub-Signature-256", sign(secret, []byte(payload)))
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("webhook request failed: %v", err)
	}
	resp.Body.Close()
	return resp.StatusCode
}

func TestWebhookRejectsActorMismatch(t *testing.T) {
	gh := &fakeGH{}
	ts := httptest.NewServer(New(Config{WebhookSecret: "topsecret", AuthToken: "tok", GitHub: gh}).Handler())
	defer ts.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	conn := dialTestDaemon(t, ctx, ts.URL, "tok", "alysnnix")
	defer conn.Close(websocket.StatusNormalClosure, "")

	bad := `{"action":"queued","workflow_job":{"id":10,"labels":["vmx-alysnnix"]},"repository":{"full_name":"alysnnix/vmx"},"sender":{"login":"guilherme"}}`
	if code := postSignedWebhook(t, ts.URL, "topsecret", bad); code != http.StatusForbidden {
		t.Fatalf("expected 403 for actor mismatch, got %d", code)
	}
	if gh.jitCalls != 0 {
		t.Fatalf("expected 0 JIT calls on actor mismatch, got %d", gh.jitCalls)
	}
}

func TestWebhookDispatchesMatchingActor(t *testing.T) {
	gh := &fakeGH{}
	ts := httptest.NewServer(New(Config{WebhookSecret: "topsecret", AuthToken: "tok", GitHub: gh}).Handler())
	defer ts.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	conn := dialTestDaemon(t, ctx, ts.URL, "tok", "alysnnix")
	defer conn.Close(websocket.StatusNormalClosure, "")

	good := `{"action":"queued","workflow_job":{"id":42,"labels":["vmx-alysnnix"]},"repository":{"full_name":"alysnnix/vmx"},"sender":{"login":"alysnnix"}}`
	if code := postSignedWebhook(t, ts.URL, "topsecret", good); code != http.StatusOK {
		t.Fatalf("expected 200, got %d", code)
	}
	_, msg, err := conn.Read(ctx)
	if err != nil {
		t.Fatalf("ws read failed: %v", err)
	}
	var env protocol.Envelope
	_ = json.Unmarshal(msg, &env)
	var job protocol.RunJob
	_ = json.Unmarshal(env.Payload, &job)
	if env.Type != protocol.TypeRunJob || job.JobID != 42 || job.ExpectedActor != "alysnnix" {
		t.Fatalf("unexpected dispatched job: type=%q job=%+v", env.Type, job)
	}
}
