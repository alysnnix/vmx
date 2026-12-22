package requeue_test

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/alysnnix/vmx/internal/config"
	"github.com/alysnnix/vmx/internal/doctor"
	"github.com/alysnnix/vmx/internal/watch"
	"github.com/alysnnix/vmx/internal/watch/requeue"
)

// fakeGitHub keeps one job queued in the run listing and stops the watcher
// after enough dispatch attempts.
type fakeGitHub struct {
	mu           sync.Mutex
	status       string // what GET actions/jobs/1 answers
	checks, jits int
	wantC, wantJ int
	stopTheWatch context.CancelFunc
}

func (f *fakeGitHub) RoundTrip(r *http.Request) (*http.Response, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	code, body := http.StatusOK, `{}`
	switch path := r.URL.Path; {
	case strings.HasSuffix(path, "/actions/runs"):
		body = `{"workflow_runs":[{"id":7,"event":"push","actor":{"login":"me"}}]}`
	case strings.HasSuffix(path, "/runs/7/jobs"):
		body = `{"jobs":[{"id":1,"status":"queued","labels":["vmx-me"]}]}`
	case strings.HasSuffix(path, "/actions/jobs/1"):
		f.checks++
		body = `{"status":"` + f.status + `"}`
	case strings.HasSuffix(path, "/generate-jitconfig"):
		f.jits++
		code, body = http.StatusCreated, `{"encoded_jit_config":"x"}`
	}
	if f.checks >= f.wantC && f.jits >= f.wantJ {
		f.stopTheWatch()
	}
	return &http.Response{StatusCode: code, Body: io.NopCloser(strings.NewReader(body))}, nil
}

// runWatch runs the real watch loop. Every microVM fails: there is no firmware.
func runWatch(t *testing.T, f *fakeGitHub) string {
	t.Helper()
	t.Setenv("TMPDIR", t.TempDir())
	transport, cooldown, backoff := http.DefaultClient.Transport, requeue.Cooldown, requeue.Backoff
	t.Cleanup(func() {
		http.DefaultClient.Transport, requeue.Cooldown, requeue.Backoff = transport, cooldown, backoff
	})
	http.DefaultClient.Transport, requeue.Cooldown, requeue.Backoff = f, 0, 0
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	f.stopTheWatch = cancel
	var log syncBuffer
	cfg := watch.Config{RepoInput: "a/b", Login: "me", Token: "tok", Interval: time.Millisecond}
	if err := watch.Run(ctx, config.Paths{FirmwarePath: "/nonexistent"}, doctor.ToolPaths{}, cfg, &log); err != nil {
		t.Fatal(err)
	}
	return log.b.String()
}

type syncBuffer struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (s *syncBuffer) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.Write(p)
}

func TestQueuedJobIsDispatchedAgain(t *testing.T) {
	f := &fakeGitHub{status: "queued", wantJ: 2}
	log := runWatch(t, f)
	if f.jits < 2 || !strings.Contains(log, "retrying job=1") {
		t.Fatalf("jit configs = %d, want a retry; log:\n%s", f.jits, log)
	}
}

func TestJobNoLongerQueuedIsSkipped(t *testing.T) {
	f := &fakeGitHub{status: "in_progress", wantC: 1}
	log := runWatch(t, f)
	if f.jits != 0 || !strings.Contains(log, "skipping job=1: no longer queued (status=in_progress)") {
		t.Fatalf("jit configs = %d, want none; log:\n%s", f.jits, log)
	}
}
