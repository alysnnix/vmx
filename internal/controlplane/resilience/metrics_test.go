package resilience

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestMetricsAndHealthAndDrain(t *testing.T) {
	m := NewMetrics()
	m.WebhooksTotal.Add(3)
	m.WebhooksRejected.Add(1)
	m.JobsDispatched.Add(2)

	rr := httptest.NewRecorder()
	m.ServeMetrics(rr, 2, 1)
	body := rr.Body.String()
	for _, want := range []string{"vmx_daemons_online 2", "vmx_jobs_active 1", "vmx_webhooks_total 3", "vmx_webhooks_rate_limited_total 1", "vmx_jobs_dispatched_total 2", "vmx_draining 0"} {
		if !strings.Contains(body, want) {
			t.Fatalf("missing %q in:\n%s", want, body)
		}
	}

	h1 := httptest.NewRecorder()
	m.ServeHealth(h1, 2, 1)
	if h1.Code != http.StatusOK || !strings.Contains(h1.Body.String(), `"ok":true`) {
		t.Fatalf("health ok = %d %s", h1.Code, h1.Body.String())
	}

	var active atomic.Int32
	active.Store(1)
	go func() {
		time.Sleep(80 * time.Millisecond)
		active.Store(0)
	}()
	if err := m.WaitDrain(context.Background(), func() int { return int(active.Load()) }); err != nil {
		t.Fatalf("WaitDrain: %v", err)
	}

	h2 := httptest.NewRecorder()
	m.ServeHealth(h2, 0, 0)
	if h2.Code != http.StatusServiceUnavailable || !strings.Contains(h2.Body.String(), `"draining":true`) {
		t.Fatalf("health draining = %d %s", h2.Code, h2.Body.String())
	}

	rr2 := httptest.NewRecorder()
	m.ServeMetrics(rr2, 0, 0)
	if !strings.Contains(rr2.Body.String(), "vmx_draining 1") {
		t.Fatalf("expected draining 1 in metrics")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Millisecond)
	defer cancel()
	if err := m.WaitDrain(ctx, func() int { return 1 }); err == nil {
		t.Fatal("expected timeout error when active jobs never reach 0")
	}
}

func TestWrapWebhook(t *testing.T) {
	l := NewLimiter(1, 2)
	m := NewMetrics()
	called := 0
	h := WrapWebhook(l, m, func(w http.ResponseWriter, _ *http.Request) {
		called++
		w.WriteHeader(http.StatusOK)
	})
	req := httptest.NewRequest(http.MethodPost, "/webhooks/github", nil)
	req.RemoteAddr = "198.51.100.1:4444"

	rr := httptest.NewRecorder()
	h(rr, req)
	if rr.Code != http.StatusOK || called != 1 || m.WebhooksTotal.Load() != 1 {
		t.Fatalf("first = %d called=%d total=%d", rr.Code, called, m.WebhooksTotal.Load())
	}

	m.Draining.Store(true)
	rrDrain := httptest.NewRecorder()
	h(rrDrain, req)
	if rrDrain.Code != http.StatusServiceUnavailable {
		t.Fatalf("draining status = %d", rrDrain.Code)
	}

	rrLim := httptest.NewRecorder()
	h(rrLim, req)
	if rrLim.Code != http.StatusTooManyRequests || m.WebhooksRejected.Load() != 1 {
		t.Fatalf("rate limit status = %d rejected=%d", rrLim.Code, m.WebhooksRejected.Load())
	}
}
