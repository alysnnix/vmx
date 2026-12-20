package controlplane

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"

	"github.com/alysnnix/vmx/internal/controlplane/auth"
	"github.com/alysnnix/vmx/internal/protocol"
)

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
	if s.cfg.WebhookSecret != "" && !VerifySignature(s.cfg.WebhookSecret, body, r.Header.Get("X-Hub-Signature-256")) {
		http.Error(w, "invalid signature", http.StatusUnauthorized)
		return
	}
	if r.Header.Get("X-GitHub-Event") != "workflow_job" {
		w.WriteHeader(http.StatusAccepted)
		return
	}
	var ev workflowJobEvent
	if json.Unmarshal(body, &ev) != nil {
		http.Error(w, "invalid JSON", http.StatusBadRequest)
		return
	}
	s.routeWorkflowJob(w, r, ev)
}

func (s *Server) routeWorkflowJob(w http.ResponseWriter, r *http.Request, ev workflowJobEvent) {
	if !auth.IsValidRepo(ev.Repository.FullName) {
		http.Error(w, "invalid repository", http.StatusBadRequest)
		return
	}
	if !auth.IsManagedRepo(s.cfg.ManagedRepos, ev.Repository.FullName) {
		http.Error(w, "repository not allowed", http.StatusForbidden)
		return
	}
	actor := strings.ToLower(strings.TrimSpace(ev.Sender.Login))
	targetLabel := auth.ExtractVMXActorLabel(ev.WorkflowJob.Labels)
	if targetLabel == "" {
		w.WriteHeader(http.StatusAccepted)
		return
	}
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
		w.WriteHeader(http.StatusAccepted)
		return
	}
	s.dispatchAction(w, r, dc, actor, ev)
}

func (s *Server) dispatchAction(w http.ResponseWriter, r *http.Request, dc *daemonConn, actor string, ev workflowJobEvent) {
	switch ev.Action {
	case "queued":
		if s.cfg.GitHub == nil {
			http.Error(w, "github client not configured", http.StatusInternalServerError)
			return
		}
		runnerName := fmt.Sprintf("vmx-%s-%d", actor, ev.WorkflowJob.ID)
		jit, err := s.cfg.GitHub.GenerateJITConfig(r.Context(), ev.Repository.FullName, runnerName, []string{"self-hosted", "vmx-" + actor})
		if err != nil {
			http.Error(w, "jit generation failed", http.StatusBadGateway)
			return
		}
		err = dc.send(r.Context(), protocol.TypeRunJob, protocol.RunJob{
			JobID: ev.WorkflowJob.ID, Repo: ev.Repository.FullName,
			ExpectedActor: actor, JITConfig: jit, TimeoutSec: 900,
		})
		if err != nil {
			http.Error(w, "daemon dispatch failed", http.StatusBadGateway)
			return
		}
		w.WriteHeader(http.StatusOK)
	case "completed":
		_ = dc.send(r.Context(), protocol.TypeCancelJob, protocol.CancelJob{JobID: ev.WorkflowJob.ID})
		w.WriteHeader(http.StatusOK)
	default:
		w.WriteHeader(http.StatusAccepted)
	}
}
