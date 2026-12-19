package controlplane

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/coder/websocket"

	"github.com/alysnnix/vmx/internal/protocol"
)

// GitHubClient abstracts the GitHub REST API calls made by the control plane.
type GitHubClient interface {
	GenerateJITConfig(ctx context.Context, fullRepo, runnerName string, labels []string) (string, error)
	SetOnlineVar(ctx context.Context, fullRepo string, onlineLogins []string) error
}

// Config configures the vmx control plane HTTP/WebSocket server.
type Config struct {
	PublicURL     string
	WebhookSecret string
	AuthToken     string
	ManagedRepos  []string
	GitHub        GitHubClient
	Logger        *log.Logger
}

type daemonConn struct {
	login   string
	conn    *websocket.Conn
	maxJobs int
	active  int
	mu      sync.Mutex
}

func (d *daemonConn) send(ctx context.Context, msgType string, v any) error {
	raw, err := protocol.Encode(msgType, v)
	if err != nil {
		return err
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.conn.Write(ctx, websocket.MessageText, raw)
}

// Server is the lightweight vmx control plane coordinating GitHub webhooks
// and connected local daemons over WebSocket.
type Server struct {
	cfg     Config
	mu      sync.RWMutex
	daemons map[string]*daemonConn // keyed by lowercase GitHub login
	log     *log.Logger
}

// New creates a new control plane Server.
func New(cfg Config) *Server {
	logger := cfg.Logger
	if logger == nil {
		logger = log.New(osStderr(), "[vmx-server] ", log.LstdFlags)
	}
	return &Server{
		cfg:     cfg,
		daemons: make(map[string]*daemonConn),
		log:     logger,
	}
}

// Handler returns the HTTP handler for the control plane.
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", s.handleHealth)
	mux.HandleFunc("GET /status", s.handleStatus)
	mux.HandleFunc("GET /ws", s.handleWS)
	mux.HandleFunc("POST /webhooks/github", s.handleGitHubWebhook)
	mux.HandleFunc("GET /setup/manifest", s.handleManifestPage)
	mux.HandleFunc("GET /setup/callback", s.handleManifestCallback)
	return mux
}

func (s *Server) handleHealth(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	_, _ = w.Write([]byte(`{"ok":true}`))
}

func (s *Server) handleStatus(w http.ResponseWriter, _ *http.Request) {
	s.mu.RLock()
	online := make([]string, 0, len(s.daemons))
	for login := range s.daemons {
		online = append(online, login)
	}
	s.mu.RUnlock()
	sort.Strings(online)

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{
		"online_daemons": online,
		"managed_repos":  s.cfg.ManagedRepos,
	})
}

func (s *Server) handleWS(w http.ResponseWriter, r *http.Request) {
	if s.cfg.AuthToken != "" {
		got := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
		if got != s.cfg.AuthToken {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
	}

	login := strings.ToLower(strings.TrimSpace(r.Header.Get("X-VMX-Login")))
	if login == "" {
		http.Error(w, "missing X-VMX-Login header", http.StatusBadRequest)
		return
	}

	conn, err := websocket.Accept(w, r, nil)
	if err != nil {
		s.log.Printf("ws accept error for %s: %v", login, err)
		return
	}
	defer conn.Close(websocket.StatusNormalClosure, "bye")

	dc := &daemonConn{login: login, conn: conn, maxJobs: 1}
	s.registerDaemon(dc)
	defer s.unregisterDaemon(login, dc)

	ctx := r.Context()
	for {
		_, data, err := conn.Read(ctx)
		if err != nil {
			s.log.Printf("daemon %s disconnected: %v", login, err)
			return
		}
		var env protocol.Envelope
		if err := json.Unmarshal(data, &env); err != nil {
			continue
		}
		switch env.Type {
		case protocol.TypeHello:
			var h protocol.Hello
			if json.Unmarshal(env.Payload, &h) == nil && h.MaxJobs > 0 {
				dc.mu.Lock()
				dc.maxJobs = h.MaxJobs
				dc.mu.Unlock()
				s.log.Printf("daemon hello: login=%s os=%s/%s cpus=%d max_jobs=%d", login, h.OS, h.Arch, h.CPUs, h.MaxJobs)
			}
		case protocol.TypeHeartbeat:
			var hb protocol.Heartbeat
			if json.Unmarshal(env.Payload, &hb) == nil {
				dc.mu.Lock()
				dc.active = hb.ActiveJobs
				dc.mu.Unlock()
			}
		case protocol.TypeJobStarted:
			var js protocol.JobStarted
			if json.Unmarshal(env.Payload, &js) == nil {
				s.log.Printf("job started: id=%d login=%s", js.JobID, login)
			}
		case protocol.TypeJobFinished:
			var jf protocol.JobFinished
			if json.Unmarshal(env.Payload, &jf) == nil {
				s.log.Printf("job finished: id=%d login=%s exit=%d duration_ms=%d err=%q", jf.JobID, login, jf.ExitCode, jf.DurationMS, jf.Error)
			}
		}
	}
}

func (s *Server) registerDaemon(dc *daemonConn) {
	s.mu.Lock()
	s.daemons[dc.login] = dc
	online := s.onlineListLocked()
	s.mu.Unlock()
	s.log.Printf("daemon online: %s (total=%d)", dc.login, len(online))
	go s.syncOnlineVars(online)
}

func (s *Server) unregisterDaemon(login string, dc *daemonConn) {
	s.mu.Lock()
	if cur, ok := s.daemons[login]; ok && cur == dc {
		delete(s.daemons, login)
	}
	online := s.onlineListLocked()
	s.mu.Unlock()
	s.log.Printf("daemon offline: %s (total=%d)", login, len(online))
	go s.syncOnlineVars(online)
}

func (s *Server) onlineListLocked() []string {
	out := make([]string, 0, len(s.daemons))
	for k := range s.daemons {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

func (s *Server) syncOnlineVars(online []string) {
	if s.cfg.GitHub == nil || len(s.cfg.ManagedRepos) == 0 {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	for _, repo := range s.cfg.ManagedRepos {
		if err := s.cfg.GitHub.SetOnlineVar(ctx, repo, online); err != nil {
			s.log.Printf("sync VMX_ONLINE for %s failed: %v", repo, err)
		}
	}
}

type workflowJobEvent struct {
	Action      string `json:"action"`
	WorkflowJob struct {
		ID     int64    `json:"id"`
		Name   string   `json:"name"`
		Labels []string `json:"labels"`
	} `json:"workflow_job"`
	Repository struct {
		FullName string `json:"full_name"`
	} `json:"repository"`
	Sender struct {
		Login string `json:"login"`
	} `json:"sender"`
}

func (s *Server) handleGitHubWebhook(w http.ResponseWriter, r *http.Request) {
	body, err := io.ReadAll(io.LimitReader(r.Body, 4<<20))
	if err != nil {
		http.Error(w, "read body failed", http.StatusBadRequest)
		return
	}

	if s.cfg.WebhookSecret != "" {
		sig := r.Header.Get("X-Hub-Signature-256")
		if !VerifySignature(s.cfg.WebhookSecret, body, sig) {
			http.Error(w, "invalid signature", http.StatusUnauthorized)
			return
		}
	}

	eventType := r.Header.Get("X-GitHub-Event")
	if eventType != "workflow_job" {
		w.WriteHeader(http.StatusAccepted)
		return
	}

	var ev workflowJobEvent
	if err := json.Unmarshal(body, &ev); err != nil {
		http.Error(w, "invalid JSON", http.StatusBadRequest)
		return
	}

	actor := strings.ToLower(strings.TrimSpace(ev.Sender.Login))
	targetLabel := extractVMXActorLabel(ev.WorkflowJob.Labels)
	if targetLabel == "" {
		w.WriteHeader(http.StatusAccepted)
		return
	}

	// Defense layer #1: control plane only dispatches when the triggering actor
	// matches the requested vmx-<actor> label.
	if targetLabel != actor {
		s.log.Printf("BLOCKED webhook job=%d repo=%s: sender=%q != label_actor=%q",
			ev.WorkflowJob.ID, ev.Repository.FullName, actor, targetLabel)
		http.Error(w, "actor mismatch", http.StatusForbidden)
		return
	}

	s.mu.RLock()
	dc := s.daemons[actor]
	s.mu.RUnlock()
	if dc == nil {
		s.log.Printf("no online daemon for actor=%s job=%d", actor, ev.WorkflowJob.ID)
		w.WriteHeader(http.StatusAccepted)
		return
	}

	switch ev.Action {
	case "queued":
		if s.cfg.GitHub == nil {
			http.Error(w, "github client not configured", http.StatusInternalServerError)
			return
		}
		runnerName := fmt.Sprintf("vmx-%s-%d", actor, ev.WorkflowJob.ID)
		labels := []string{"self-hosted", "vmx-" + actor}
		jit, err := s.cfg.GitHub.GenerateJITConfig(r.Context(), ev.Repository.FullName, runnerName, labels)
		if err != nil {
			s.log.Printf("generate-jitconfig failed for %s job=%d: %v", ev.Repository.FullName, ev.WorkflowJob.ID, err)
			http.Error(w, "jit generation failed", http.StatusBadGateway)
			return
		}
		if err := dc.send(r.Context(), protocol.TypeRunJob, protocol.RunJob{
			JobID:         ev.WorkflowJob.ID,
			Repo:          ev.Repository.FullName,
			ExpectedActor: actor,
			JITConfig:     jit,
			TimeoutSec:    900,
		}); err != nil {
			s.log.Printf("dispatch run_job failed for actor=%s job=%d: %v", actor, ev.WorkflowJob.ID, err)
			http.Error(w, "daemon dispatch failed", http.StatusBadGateway)
			return
		}
		s.log.Printf("dispatched job=%d repo=%s to daemon=%s", ev.WorkflowJob.ID, ev.Repository.FullName, actor)
		w.WriteHeader(http.StatusOK)

	case "completed":
		_ = dc.send(r.Context(), protocol.TypeCancelJob, protocol.CancelJob{JobID: ev.WorkflowJob.ID})
		w.WriteHeader(http.StatusOK)

	default:
		w.WriteHeader(http.StatusAccepted)
	}
}

// VerifySignature validates GitHub's X-Hub-Signature-256 HMAC header.
func VerifySignature(secret string, payload []byte, signatureHeader string) bool {
	if !strings.HasPrefix(signatureHeader, "sha256=") {
		return false
	}
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write(payload)
	expected := "sha256=" + hex.EncodeToString(mac.Sum(nil))
	return hmac.Equal([]byte(expected), []byte(signatureHeader))
}

func extractVMXActorLabel(labels []string) string {
	for _, l := range labels {
		low := strings.ToLower(strings.TrimSpace(l))
		if strings.HasPrefix(low, "vmx-") && len(low) > 4 {
			return strings.TrimPrefix(low, "vmx-")
		}
	}
	return ""
}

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
		"hook_attributes": map[string]any{
			"url":    baseURL + "/webhooks/github",
			"active": true,
		},
		"redirect_url": baseURL + "/setup/callback",
		"public":       false,
		"default_permissions": map[string]string{
			"actions":                         "read",
			"administration":                  "write",
			"variables":                       "write",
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
	req, err := http.NewRequestWithContext(r.Context(), http.MethodPost,
		fmt.Sprintf("https://api.github.com/app-manifests/%s/conversions", code), nil)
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

// RESTGitHubClient implements GitHubClient using a GitHub token.
type RESTGitHubClient struct {
	Token string
}

// GenerateJITConfig calls GitHub's generate-jitconfig endpoint for a repository.
func (c *RESTGitHubClient) GenerateJITConfig(ctx context.Context, fullRepo, runnerName string, labels []string) (string, error) {
	payload, _ := json.Marshal(map[string]any{
		"name":            runnerName,
		"runner_group_id": 1,
		"labels":          labels,
	})
	url := fmt.Sprintf("https://api.github.com/repos/%s/actions/runners/generate-jitconfig", fullRepo)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(payload))
	if err != nil {
		return "", err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+c.Token)

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		b, _ := io.ReadAll(resp.Body)
		return "", fmt.Errorf("HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(b)))
	}
	var parsed struct {
		EncodedJITConfig string `json:"encoded_jit_config"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&parsed); err != nil {
		return "", err
	}
	return parsed.EncodedJITConfig, nil
}

// SetOnlineVar creates or updates the VMX_ONLINE repository variable.
func (c *RESTGitHubClient) SetOnlineVar(ctx context.Context, fullRepo string, onlineLogins []string) error {
	valBytes, _ := json.Marshal(onlineLogins)
	body, _ := json.Marshal(map[string]string{
		"name":  "VMX_ONLINE",
		"value": string(valBytes),
	})

	patchURL := fmt.Sprintf("https://api.github.com/repos/%s/actions/variables/VMX_ONLINE", fullRepo)
	req, _ := http.NewRequestWithContext(ctx, http.MethodPatch, patchURL, bytes.NewReader(body))
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+c.Token)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return err
	}
	resp.Body.Close()
	if resp.StatusCode == http.StatusNoContent || resp.StatusCode == http.StatusOK {
		return nil
	}

	// Variable does not exist yet: create it with POST.
	postURL := fmt.Sprintf("https://api.github.com/repos/%s/actions/variables", fullRepo)
	req2, _ := http.NewRequestWithContext(ctx, http.MethodPost, postURL, bytes.NewReader(body))
	req2.Header.Set("Accept", "application/vnd.github+json")
	req2.Header.Set("Content-Type", "application/json")
	req2.Header.Set("Authorization", "Bearer "+c.Token)
	resp2, err := http.DefaultClient.Do(req2)
	if err != nil {
		return err
	}
	defer resp2.Body.Close()
	if resp2.StatusCode < 200 || resp2.StatusCode >= 300 {
		b, _ := io.ReadAll(resp2.Body)
		return fmt.Errorf("create VMX_ONLINE HTTP %d: %s", resp2.StatusCode, strings.TrimSpace(string(b)))
	}
	return nil
}

func osStderr() io.Writer {
	return io.Discard
}
