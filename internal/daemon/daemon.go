package daemon

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"runtime"
	"strings"
	"sync"
	"time"

	"github.com/coder/websocket"

	"github.com/alysnnix/vmx/internal/config"
	"github.com/alysnnix/vmx/internal/doctor"
	"github.com/alysnnix/vmx/internal/protocol"
	"github.com/alysnnix/vmx/internal/vm"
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

func runSession(ctx context.Context, wsURL, login string, paths config.Paths, tools doctor.ToolPaths, cfg Config, log io.Writer) error {
	hdr := http.Header{
		"X-VMX-Login": []string{login},
	}
	if cfg.AuthToken != "" {
		hdr.Set("Authorization", "Bearer "+cfg.AuthToken)
	}

	conn, _, err := websocket.Dial(ctx, wsURL, &websocket.DialOptions{HTTPHeader: hdr})
	if err != nil {
		return fmt.Errorf("dial %s: %w", wsURL, err)
	}
	defer conn.Close(websocket.StatusNormalClosure, "shutdown")

	var writeMu sync.Mutex
	sendMsg := func(msgType string, v any) error {
		raw, err := protocol.Encode(msgType, v)
		if err != nil {
			return err
		}
		writeMu.Lock()
		defer writeMu.Unlock()
		return conn.Write(ctx, websocket.MessageText, raw)
	}

	if err := sendMsg(protocol.TypeHello, protocol.Hello{
		Login:   login,
		OS:      runtime.GOOS,
		Arch:    runtime.GOARCH,
		CPUs:    runtime.NumCPU(),
		MaxJobs: cfg.MaxJobs,
	}); err != nil {
		return fmt.Errorf("send hello: %w", err)
	}
	fmt.Fprintf(log, "[vmx-up] online as %s -> %s (max_jobs=%d)\n", login, wsURL, cfg.MaxJobs)

	sem := make(chan struct{}, cfg.MaxJobs)
	var activeMu sync.Mutex
	activeJobs := make(map[int64]context.CancelFunc)

	hbCtx, hbCancel := context.WithCancel(ctx)
	defer hbCancel()
	go func() {
		ticker := time.NewTicker(15 * time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-hbCtx.Done():
				return
			case <-ticker.C:
				activeMu.Lock()
				n := len(activeJobs)
				activeMu.Unlock()
				_ = sendMsg(protocol.TypeHeartbeat, protocol.Heartbeat{
					ActiveJobs: n,
					FreeSlots:  cfg.MaxJobs - n,
				})
			}
		}
	}()

	for {
		_, data, err := conn.Read(ctx)
		if err != nil {
			return err
		}
		var env protocol.Envelope
		if err := json.Unmarshal(data, &env); err != nil {
			continue
		}

		switch env.Type {
		case protocol.TypeRunJob:
			var job protocol.RunJob
			if err := json.Unmarshal(env.Payload, &job); err != nil {
				continue
			}
			// Defense layer #2: local daemon refuses any job whose actor does
			// not match the local user's own GitHub login.
			if !strings.EqualFold(job.ExpectedActor, login) {
				fmt.Fprintf(log, "[vmx-up] BLOCKED job=%d repo=%s: expected_actor=%q != local login=%q\n",
					job.JobID, job.Repo, job.ExpectedActor, login)
				_ = sendMsg(protocol.TypeJobFinished, protocol.JobFinished{
					JobID:    job.JobID,
					ExitCode: 1,
					Error:    "actor mismatch rejected by local daemon",
				})
				continue
			}

			go func(j protocol.RunJob) {
				sem <- struct{}{}
				defer func() { <-sem }()

				jobCtx, cancel := context.WithCancel(ctx)
				activeMu.Lock()
				activeJobs[j.JobID] = cancel
				activeMu.Unlock()
				defer func() {
					cancel()
					activeMu.Lock()
					delete(activeJobs, j.JobID)
					activeMu.Unlock()
				}()

				fmt.Fprintf(log, "[vmx-up] starting microVM for job=%d repo=%s actor=%s\n", j.JobID, j.Repo, j.ExpectedActor)
				_ = sendMsg(protocol.TypeJobStarted, protocol.JobStarted{JobID: j.JobID})

				timeout := time.Duration(j.TimeoutSec) * time.Second
				if timeout <= 0 {
					timeout = config.DefaultTimeout
				}
				res, runErr := vm.Run(jobCtx, paths, tools, vm.Options{
					VCPUs:         cfg.VCPUs,
					MemMB:         cfg.MemMB,
					DiskGB:        cfg.DiskGB,
					Timeout:       timeout,
					Repo:          j.Repo,
					JITConfig:     j.JITConfig,
					ExpectedActor: login,
				}, log)

				fin := protocol.JobFinished{
					JobID:      j.JobID,
					ExitCode:   res.ExitCode,
					DurationMS: res.Duration.Milliseconds(),
				}
				if runErr != nil {
					fin.Error = runErr.Error()
				}
				fmt.Fprintf(log, "[vmx-up] finished job=%d exit=%d duration=%s err=%q\n",
					j.JobID, res.ExitCode, res.Duration.Round(time.Millisecond), fin.Error)
				_ = sendMsg(protocol.TypeJobFinished, fin)
			}(job)

		case protocol.TypeCancelJob:
			var cj protocol.CancelJob
			if json.Unmarshal(env.Payload, &cj) == nil {
				activeMu.Lock()
				if cancel, ok := activeJobs[cj.JobID]; ok {
					fmt.Fprintf(log, "[vmx-up] canceling job=%d\n", cj.JobID)
					cancel()
				}
				activeMu.Unlock()
			}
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
