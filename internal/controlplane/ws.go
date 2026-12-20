package controlplane

import (
	"encoding/json"
	"net/http"
	"strings"

	"github.com/coder/websocket"

	"github.com/alysnnix/vmx/internal/controlplane/auth"
	"github.com/alysnnix/vmx/internal/controlplane/ghclient"
	"github.com/alysnnix/vmx/internal/protocol"
)

func (s *Server) handleWS(w http.ResponseWriter, r *http.Request) {
	if s.cfg.AuthToken != "" && !auth.BearerMatch(r.Header.Get("Authorization"), s.cfg.AuthToken) {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}
	login := strings.ToLower(strings.TrimSpace(r.Header.Get("X-VMX-Login")))
	if !auth.IsValidLogin(login) {
		http.Error(w, "invalid X-VMX-Login header", http.StatusBadRequest)
		return
	}
	s.mu.RLock()
	_, alreadyOnline := s.daemons[login]
	s.mu.RUnlock()
	if alreadyOnline {
		http.Error(w, "login already connected", http.StatusConflict)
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
	s.readDaemonLoop(r, dc)
}

func (s *Server) readDaemonLoop(r *http.Request, dc *daemonConn) {
	for {
		_, data, err := dc.conn.Read(r.Context())
		if err != nil {
			s.log.Printf("daemon %s disconnected: %v", dc.login, err)
			return
		}
		var env protocol.Envelope
		if json.Unmarshal(data, &env) == nil {
			s.handleDaemonMessage(dc, env)
		}
	}
}

func (s *Server) handleDaemonMessage(dc *daemonConn, env protocol.Envelope) {
	switch env.Type {
	case protocol.TypeHello:
		var h protocol.Hello
		if json.Unmarshal(env.Payload, &h) == nil && h.MaxJobs > 0 {
			dc.mu.Lock()
			dc.maxJobs = h.MaxJobs
			dc.mu.Unlock()
			s.log.Printf("daemon hello: login=%s os=%s/%s cpus=%d max_jobs=%d", dc.login, h.OS, h.Arch, h.CPUs, h.MaxJobs)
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
			s.log.Printf("job started: id=%d login=%s", js.JobID, dc.login)
		}
	case protocol.TypeJobFinished:
		var jf protocol.JobFinished
		if json.Unmarshal(env.Payload, &jf) == nil {
			s.log.Printf("job finished: id=%d login=%s exit=%d duration_ms=%d err=%q", jf.JobID, dc.login, jf.ExitCode, jf.DurationMS, jf.Error)
		}
	}
}

func (s *Server) registerDaemon(dc *daemonConn) {
	s.mu.Lock()
	s.daemons[dc.login] = dc
	online := s.onlineListLocked()
	s.mu.Unlock()
	s.log.Printf("daemon online: %s (total=%d)", dc.login, len(online))
	go ghclient.SyncPresence(s.cfg.GitHub, s.cfg.ManagedRepos, dc.login, true, online, s.log)
}

func (s *Server) unregisterDaemon(login string, dc *daemonConn) {
	s.mu.Lock()
	if cur, ok := s.daemons[login]; ok && cur == dc {
		delete(s.daemons, login)
	}
	online := s.onlineListLocked()
	s.mu.Unlock()
	s.log.Printf("daemon offline: %s (total=%d)", login, len(online))
	go ghclient.SyncPresence(s.cfg.GitHub, s.cfg.ManagedRepos, login, false, online, s.log)
}
