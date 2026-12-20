package daemon

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"runtime"
	"sync"
	"time"

	"github.com/coder/websocket"

	"github.com/alysnnix/vmx/internal/config"
	"github.com/alysnnix/vmx/internal/doctor"
	"github.com/alysnnix/vmx/internal/protocol"
)

type session struct {
	login  string
	paths  config.Paths
	tools  doctor.ToolPaths
	cfg    Config
	log    io.Writer
	conn   *websocket.Conn
	sem    chan struct{}
	wMu    sync.Mutex
	aMu    sync.Mutex
	active map[int64]context.CancelFunc
}

func runSession(ctx context.Context, wsURL, login string, paths config.Paths, tools doctor.ToolPaths, cfg Config, log io.Writer) error {
	hdr := http.Header{"X-VMX-Login": []string{login}}
	if cfg.AuthToken != "" {
		hdr.Set("Authorization", "Bearer "+cfg.AuthToken)
	}
	conn, _, err := websocket.Dial(ctx, wsURL, &websocket.DialOptions{HTTPHeader: hdr})
	if err != nil {
		return fmt.Errorf("dial %s: %w", wsURL, err)
	}
	defer conn.Close(websocket.StatusNormalClosure, "shutdown")

	s := &session{
		login: login, paths: paths, tools: tools, cfg: cfg, log: log,
		conn: conn, sem: make(chan struct{}, cfg.MaxJobs), active: make(map[int64]context.CancelFunc),
	}
	if err := s.send(ctx, protocol.TypeHello, protocol.Hello{
		Login: login, OS: runtime.GOOS, Arch: runtime.GOARCH, CPUs: runtime.NumCPU(), MaxJobs: cfg.MaxJobs,
	}); err != nil {
		return fmt.Errorf("send hello: %w", err)
	}
	fmt.Fprintf(log, "[vmx-up] online as %s -> %s (max_jobs=%d)\n", login, wsURL, cfg.MaxJobs)

	hbCtx, hbCancel := context.WithCancel(ctx)
	defer hbCancel()
	go s.heartbeatLoop(hbCtx)
	return s.readLoop(ctx)
}

func (s *session) send(ctx context.Context, msgType string, v protocol.Message) error {
	raw, err := protocol.Encode(msgType, v)
	if err != nil {
		return err
	}
	s.wMu.Lock()
	defer s.wMu.Unlock()
	return s.conn.Write(ctx, websocket.MessageText, raw)
}

func (s *session) heartbeatLoop(ctx context.Context) {
	ticker := time.NewTicker(15 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			s.aMu.Lock()
			n := len(s.active)
			s.aMu.Unlock()
			_ = s.send(ctx, protocol.TypeHeartbeat, protocol.Heartbeat{ActiveJobs: n, FreeSlots: s.cfg.MaxJobs - n})
		}
	}
}

func (s *session) readLoop(ctx context.Context) error {
	for {
		_, data, err := s.conn.Read(ctx)
		if err != nil {
			return err
		}
		var env protocol.Envelope
		if json.Unmarshal(data, &env) != nil {
			continue
		}
		switch env.Type {
		case protocol.TypeRunJob:
			var job protocol.RunJob
			if json.Unmarshal(env.Payload, &job) == nil {
				s.handleRunJob(ctx, job)
			}
		case protocol.TypeCancelJob:
			var cj protocol.CancelJob
			if json.Unmarshal(env.Payload, &cj) == nil {
				s.cancelJob(cj.JobID)
			}
		}
	}
}
