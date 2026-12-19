package daemon

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/alysnnix/vmx/internal/config"
	"github.com/alysnnix/vmx/internal/protocol"
	"github.com/alysnnix/vmx/internal/vm"
)

func (s *session) handleRunJob(ctx context.Context, job protocol.RunJob) {
	// Defense layer #2: reject any job whose actor does not match local login.
	if !strings.EqualFold(job.ExpectedActor, s.login) {
		fmt.Fprintf(s.log, "[vmx-up] BLOCKED job=%d repo=%s: expected_actor=%q != local login=%q\n",
			job.JobID, job.Repo, job.ExpectedActor, s.login)
		_ = s.send(ctx, protocol.TypeJobFinished, protocol.JobFinished{
			JobID: job.JobID, ExitCode: 1, Error: "actor mismatch rejected by local daemon",
		})
		return
	}
	go s.executeJob(ctx, job)
}

func (s *session) executeJob(ctx context.Context, j protocol.RunJob) {
	s.sem <- struct{}{}
	defer func() { <-s.sem }()

	jobCtx, cancel := context.WithCancel(ctx)
	s.aMu.Lock()
	s.active[j.JobID] = cancel
	s.aMu.Unlock()
	defer func() {
		cancel()
		s.aMu.Lock()
		delete(s.active, j.JobID)
		s.aMu.Unlock()
	}()

	fmt.Fprintf(s.log, "[vmx-up] starting microVM for job=%d repo=%s actor=%s\n", j.JobID, j.Repo, j.ExpectedActor)
	_ = s.send(ctx, protocol.TypeJobStarted, protocol.JobStarted{JobID: j.JobID})

	timeout := time.Duration(j.TimeoutSec) * time.Second
	if timeout <= 0 {
		timeout = config.DefaultTimeout
	}
	res, runErr := vm.Run(jobCtx, s.paths, s.tools, vm.Options{
		VCPUs: s.cfg.VCPUs, MemMB: s.cfg.MemMB, DiskGB: s.cfg.DiskGB, Timeout: timeout,
		Repo: j.Repo, JITConfig: j.JITConfig, ExpectedActor: s.login,
	}, s.log)

	fin := protocol.JobFinished{JobID: j.JobID, ExitCode: res.ExitCode, DurationMS: res.Duration.Milliseconds()}
	if runErr != nil {
		fin.Error = runErr.Error()
	}
	fmt.Fprintf(s.log, "[vmx-up] finished job=%d exit=%d duration=%s err=%q\n",
		j.JobID, res.ExitCode, res.Duration.Round(time.Millisecond), fin.Error)
	_ = s.send(ctx, protocol.TypeJobFinished, fin)
}

func (s *session) cancelJob(jobID int64) {
	s.aMu.Lock()
	cancel, ok := s.active[jobID]
	s.aMu.Unlock()
	if ok {
		fmt.Fprintf(s.log, "[vmx-up] canceling job=%d\n", jobID)
		cancel()
	}
}
