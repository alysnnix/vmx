package controlplane

import (
	"fmt"
	"io"
	"net/http"

	"github.com/alysnnix/vmx/internal/controlplane/auth"
	"github.com/alysnnix/vmx/internal/protocol"
	"github.com/alysnnix/vmx/internal/provider"
	_ "github.com/alysnnix/vmx/internal/provider/drivers"
)

func (s *Server) handleProviderWebhook(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("provider")
	if name == "github" && (s.cfg.Providers == nil || s.cfg.Providers["github"] == nil) {
		s.handleGitHubWebhook(w, r)
		return
	}
	prov := s.resolveProvider(name)
	if prov == nil {
		http.Error(w, "unsupported provider", http.StatusNotFound)
		return
	}
	body, err := io.ReadAll(io.LimitReader(r.Body, 4<<20))
	if err != nil {
		http.Error(w, "read body failed", http.StatusBadRequest)
		return
	}
	if s.cfg.WebhookSecret != "" && !prov.VerifyWebhook(s.cfg.WebhookSecret, body, r.Header) {
		http.Error(w, "invalid signature", http.StatusUnauthorized)
		return
	}
	ev, err := prov.ParseWebhook(body, r.Header)
	if err != nil {
		http.Error(w, "invalid payload", http.StatusBadRequest)
		return
	}
	if ev.Action == "ignored" {
		w.WriteHeader(http.StatusAccepted)
		return
	}
	s.routeProviderEvent(w, r, prov, *ev)
}

func (s *Server) resolveProvider(name string) provider.Provider {
	if s.cfg.Providers != nil {
		if p, ok := s.cfg.Providers[name]; ok {
			return p
		}
	}
	p, err := provider.Get(name)
	if err != nil {
		return nil
	}
	return p
}

func (s *Server) routeProviderEvent(w http.ResponseWriter, r *http.Request, prov provider.Provider, ev provider.WebhookEvent) {
	if !auth.IsValidRepo(ev.Repo) {
		http.Error(w, "invalid repository", http.StatusBadRequest)
		return
	}
	if !auth.IsManagedRepo(s.cfg.ManagedRepos, ev.Repo) {
		http.Error(w, "repository not allowed", http.StatusForbidden)
		return
	}
	targetLabel := auth.ExtractVMXActorLabel(ev.Labels)
	if targetLabel == "" {
		w.WriteHeader(http.StatusAccepted)
		return
	}
	if targetLabel != ev.Actor {
		http.Error(w, "actor mismatch", http.StatusForbidden)
		return
	}
	s.mu.RLock()
	dc := s.daemons[ev.Actor]
	s.mu.RUnlock()
	if dc == nil {
		w.WriteHeader(http.StatusAccepted)
		return
	}
	if ev.Action == "completed" {
		_ = dc.send(r.Context(), protocol.TypeCancelJob, protocol.CancelJob{JobID: ev.JobID})
		w.WriteHeader(http.StatusOK)
		return
	}
	if ev.Action != "queued" {
		w.WriteHeader(http.StatusAccepted)
		return
	}
	runnerName := fmt.Sprintf("vmx-%s-%d", ev.Actor, ev.JobID)
	creds, err := prov.MintRunner(r.Context(), ev, runnerName, []string{"self-hosted", "vmx-" + ev.Actor})
	if err != nil {
		http.Error(w, "runner mint failed", http.StatusBadGateway)
		return
	}
	err = dc.send(r.Context(), protocol.TypeRunJob, protocol.RunJob{
		JobID: ev.JobID, Repo: ev.Repo, ExpectedActor: ev.Actor,
		Provider: creds.Provider, RunnerType: creds.RunnerType, HostURL: creds.HostURL,
		JITConfig: creds.Token, TimeoutSec: 900,
	})
	if err != nil {
		http.Error(w, "daemon dispatch failed", http.StatusBadGateway)
		return
	}
	w.WriteHeader(http.StatusOK)
}
