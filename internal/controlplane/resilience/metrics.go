package resilience

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"sync/atomic"
	"time"
)

// Metrics tracks lightweight Prometheus-compatible counters and server state.
type Metrics struct {
	StartedAt        time.Time
	WebhooksTotal    atomic.Uint64
	WebhooksRejected atomic.Uint64
	JobsDispatched   atomic.Uint64
	Draining         atomic.Bool
}

// NewMetrics initializes a new Metrics registry.
func NewMetrics() *Metrics {
	return &Metrics{StartedAt: time.Now()}
}

// ServeMetrics writes Prometheus text exposition format.
func (m *Metrics) ServeMetrics(w http.ResponseWriter, onlineDaemons, activeJobs int) {
	w.Header().Set("Content-Type", "text/plain; version=0.0.4; charset=utf-8")
	uptime := int64(time.Since(m.StartedAt).Seconds())
	draining := 0
	if m.Draining.Load() {
		draining = 1
	}
	fmt.Fprintf(w,
		"# TYPE vmx_uptime_seconds gauge\nvmx_uptime_seconds %d\n"+
			"# TYPE vmx_draining gauge\nvmx_draining %d\n"+
			"# TYPE vmx_daemons_online gauge\nvmx_daemons_online %d\n"+
			"# TYPE vmx_jobs_active gauge\nvmx_jobs_active %d\n"+
			"# TYPE vmx_webhooks_total counter\nvmx_webhooks_total %d\n"+
			"# TYPE vmx_webhooks_rate_limited_total counter\nvmx_webhooks_rate_limited_total %d\n"+
			"# TYPE vmx_jobs_dispatched_total counter\nvmx_jobs_dispatched_total %d\n",
		uptime, draining, onlineDaemons, activeJobs,
		m.WebhooksTotal.Load(), m.WebhooksRejected.Load(), m.JobsDispatched.Load(),
	)
}

// StatusResponse is the typed JSON payload returned by GET /status.
type StatusResponse struct {
	OnlineDaemons []string `json:"online_daemons"`
	ManagedRepos  []string `json:"managed_repos"`
}

// HealthResponse is the typed JSON payload returned by GET /healthz.
type HealthResponse struct {
	OK            bool  `json:"ok"`
	Draining      bool  `json:"draining"`
	OnlineDaemons int   `json:"online_daemons"`
	ActiveJobs    int   `json:"active_jobs"`
	UptimeSeconds int64 `json:"uptime_seconds"`
}

// ServeHealth writes JSON health status (503 while draining).
func (m *Metrics) ServeHealth(w http.ResponseWriter, onlineDaemons, activeJobs int) {
	w.Header().Set("Content-Type", "application/json")
	draining := m.Draining.Load()
	if draining {
		w.WriteHeader(http.StatusServiceUnavailable)
	}
	_ = json.NewEncoder(w).Encode(HealthResponse{
		OK:            !draining,
		Draining:      draining,
		OnlineDaemons: onlineDaemons,
		ActiveJobs:    activeJobs,
		UptimeSeconds: int64(time.Since(m.StartedAt).Seconds()),
	})
}

// WaitDrain marks the server as draining and waits until activeFn() == 0 or ctx ends.
func (m *Metrics) WaitDrain(ctx context.Context, activeFn func() int) error {
	m.Draining.Store(true)
	if activeFn == nil || activeFn() == 0 {
		return nil
	}
	ticker := time.NewTicker(50 * time.Millisecond)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-ticker.C:
			if activeFn() == 0 {
				return nil
			}
		}
	}
}

// WrapWebhook guards a webhook handler with rate limiting, drain rejection, and counters.
func WrapWebhook(l *Limiter, m *Metrics, next http.HandlerFunc) http.HandlerFunc {
	return l.Middleware(
		func() { m.WebhooksRejected.Add(1) },
		func(w http.ResponseWriter, r *http.Request) {
			if m.Draining.Load() {
				http.Error(w, "server draining", http.StatusServiceUnavailable)
				return
			}
			m.WebhooksTotal.Add(1)
			next(w, r)
		},
	)
}
