package controlplane

import (
	"context"
	"encoding/json"
	"io"
	"log"
	"net/http"
	"sort"
	"sync"

	"github.com/coder/websocket"

	"github.com/alysnnix/vmx/internal/controlplane/auth"
	"github.com/alysnnix/vmx/internal/controlplane/ghclient"
	"github.com/alysnnix/vmx/internal/controlplane/manifest"
	"github.com/alysnnix/vmx/internal/controlplane/resilience"
	"github.com/alysnnix/vmx/internal/protocol"
	"github.com/alysnnix/vmx/internal/provider"
)

type RESTGitHubClient = ghclient.Client
type StatusResponse = resilience.StatusResponse

func VerifySignature(secret string, payload []byte, sig string) bool {
	return auth.VerifySignature(secret, payload, sig)
}

type GitHubClient interface {
	GenerateJITConfig(ctx context.Context, fullRepo, runnerName string, labels []string) (string, error)
	SetOnlineVar(ctx context.Context, fullRepo string, onlineLogins []string) error
}

type Config struct {
	PublicURL, WebhookSecret, AuthToken string
	ManagedRepos                        []string
	GitHub                              GitHubClient
	Providers                           map[string]provider.Provider
	Logger                              *log.Logger
	RateLimit, RateBurst                float64
}

type daemonConn struct {
	login           string
	conn            *websocket.Conn
	maxJobs, active int
	mu              sync.Mutex
}

func (d *daemonConn) send(ctx context.Context, msgType string, v protocol.Message) error {
	raw, err := protocol.Encode(msgType, v)
	if err != nil {
		return err
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.conn.Write(ctx, websocket.MessageText, raw)
}

type Server struct {
	cfg     Config
	mu      sync.RWMutex
	daemons map[string]*daemonConn
	log     *log.Logger
	limiter *resilience.Limiter
	metrics *resilience.Metrics
}

func New(cfg Config) *Server {
	if cfg.Logger == nil {
		cfg.Logger = log.New(io.Discard, "[vmx-server] ", log.LstdFlags)
	}
	return &Server{
		cfg: cfg, daemons: make(map[string]*daemonConn), log: cfg.Logger,
		limiter: resilience.NewLimiter(cfg.RateLimit, cfg.RateBurst), metrics: resilience.NewMetrics(),
	}
}

func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) { o, a := s.counts(); s.metrics.ServeHealth(w, o, a) })
	mux.HandleFunc("GET /metrics", func(w http.ResponseWriter, _ *http.Request) { o, a := s.counts(); s.metrics.ServeMetrics(w, o, a) })
	mux.HandleFunc("GET /status", func(w http.ResponseWriter, _ *http.Request) {
		s.mu.RLock()
		online := s.onlineListLocked()
		s.mu.RUnlock()
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(StatusResponse{OnlineDaemons: online, ManagedRepos: s.cfg.ManagedRepos})
	})
	mux.HandleFunc("GET /ws", s.handleWS)
	mux.HandleFunc("POST /webhooks/{provider}", resilience.WrapWebhook(s.limiter, s.metrics, s.handleProviderWebhook))
	mux.HandleFunc("GET /setup/manifest", func(w http.ResponseWriter, _ *http.Request) { manifest.ServePage(w, s.cfg.PublicURL) })
	mux.HandleFunc("GET /setup/callback", func(w http.ResponseWriter, r *http.Request) { manifest.ServeCallback(w, r, s.cfg.AuthToken) })
	return mux
}

func (s *Server) BeginDrain(ctx context.Context) error {
	return s.metrics.WaitDrain(ctx, func() int { _, a := s.counts(); return a })
}

func (s *Server) counts() (int, int) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	active := 0
	for _, dc := range s.daemons {
		dc.mu.Lock()
		active += dc.active
		dc.mu.Unlock()
	}
	return len(s.daemons), active
}

func (s *Server) onlineListLocked() []string {
	out := make([]string, 0, len(s.daemons))
	for k := range s.daemons {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}
