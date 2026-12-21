package daemon

import (
	"context"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	"github.com/alysnnix/vmx/internal/config"
	"github.com/alysnnix/vmx/internal/doctor"
	"github.com/alysnnix/vmx/internal/ux"
)

// Config configures the persistent local vmx daemon (`vmx up`).
type Config struct {
	ServerURL string
	AuthToken string
	Login     string
	MaxJobs   int
	VCPUs     int
	MemMB     int
	DiskGB    int
}

// Run connects to the control plane over WebSocket, maintains presence with
// automatic reconnects, and executes dispatched jobs inside isolated microVMs.
func Run(ctx context.Context, paths config.Paths, tools doctor.ToolPaths, cfg Config, log io.Writer) error {
	if cfg.ServerURL == "" {
		return fmt.Errorf("--server URL is required")
	}
	if cfg.Login == "" {
		return fmt.Errorf("--login (your GitHub username) is required")
	}
	if cfg.MaxJobs <= 0 {
		cfg.MaxJobs = 1
	}
	ux.PruneOrphanRuns(os.TempDir())

	login := strings.ToLower(strings.TrimSpace(cfg.Login))
	wsURL := toWSURL(cfg.ServerURL)
	backoff := 2 * time.Second

	for {
		if ctx.Err() != nil {
			return nil
		}
		err := runSession(ctx, wsURL, login, paths, tools, cfg, log)
		if ctx.Err() != nil {
			return nil
		}
		fmt.Fprintf(log, "[vmx-up] disconnected (%v); reconnecting in %s...\n", err, backoff)
		select {
		case <-ctx.Done():
			return nil
		case <-time.After(backoff):
		}
		if backoff < 30*time.Second {
			backoff *= 2
		}
	}
}

func toWSURL(serverURL string) string {
	u := strings.TrimRight(strings.TrimSpace(serverURL), "/")
	switch {
	case strings.HasPrefix(u, "https://"):
		u = "wss://" + strings.TrimPrefix(u, "https://")
	case strings.HasPrefix(u, "http://"):
		u = "ws://" + strings.TrimPrefix(u, "http://")
	case !strings.HasPrefix(u, "ws://") && !strings.HasPrefix(u, "wss://"):
		u = "wss://" + u
	}
	if !strings.HasSuffix(u, "/ws") {
		u += "/ws"
	}
	return u
}
