package controlplane

import (
	"context"
	"encoding/json"
	"io"
	"log"
	"net/http"
	"sort"
	"sync"
	"time"

	"github.com/coder/websocket"

	"github.com/alysnnix/vmx/internal/protocol"
	"github.com/alysnnix/vmx/internal/provider"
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
	Providers     map[string]provider.Provider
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

// Server coordinates GitHub webhooks and connected local daemons over WebSocket.
type Server struct {
	cfg     Config
	mu      sync.RWMutex
	daemons map[string]*daemonConn
	log     *log.Logger
}

// New creates a new control plane Server.
func New(cfg Config) *Server {
	logger := cfg.Logger
	if logger == nil {
		logger = log.New(io.Discard, "[vmx-server] ", log.LstdFlags)
	}
	return &Server{cfg: cfg, daemons: make(map[string]*daemonConn), log: logger}
}

// Handler returns the HTTP handler for the control plane.
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", s.handleHealth)
	mux.HandleFunc("GET /status", s.handleStatus)
	mux.HandleFunc("GET /ws", s.handleWS)
	mux.HandleFunc("POST /webhooks/{provider}", s.handleProviderWebhook)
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
	online := s.onlineListLocked()
	s.mu.RUnlock()
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{
		"online_daemons": online,
		"managed_repos":  s.cfg.ManagedRepos,
	})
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
