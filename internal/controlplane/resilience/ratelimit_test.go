package resilience

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestLimiterBurstRefillAndMiddleware(t *testing.T) {
	now := time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC)
	l := NewLimiter(1, 2)
	l.now = func() time.Time { return now }

	if !l.Allow("1.2.3.4") || !l.Allow("1.2.3.4") {
		t.Fatal("expected initial burst of 2 to pass")
	}
	if l.Allow("1.2.3.4") {
		t.Fatal("expected 3rd request to be rate limited")
	}
	now = now.Add(2 * time.Second)
	if !l.Allow("1.2.3.4") {
		t.Fatal("expected token refill after 2s")
	}

	rejected := 0
	h := l.Middleware(func() { rejected++ }, func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	})
	req1 := httptest.NewRequest(http.MethodPost, "/webhooks/github", nil)
	req1.RemoteAddr = "10.0.0.1:12345"
	rr1 := httptest.NewRecorder()
	h(rr1, req1)
	if rr1.Code != http.StatusOK {
		t.Fatalf("first status = %d", rr1.Code)
	}
	h(httptest.NewRecorder(), req1)
	rr3 := httptest.NewRecorder()
	h(rr3, req1)
	if rr3.Code != http.StatusTooManyRequests || rejected != 1 {
		t.Fatalf("third status = %d rejected = %d", rr3.Code, rejected)
	}
}

func TestLimiterDefaultsAndClientIP(t *testing.T) {
	l := NewLimiter(0, 0)
	if l.rate != 5 || l.burst != 20 {
		t.Fatalf("defaults = %v/%v", l.rate, l.burst)
	}
	r := httptest.NewRequest(http.MethodGet, "/", nil)
	r.RemoteAddr = "203.0.113.5"
	if got := ClientIP(r); got != "203.0.113.5" {
		t.Fatalf("ClientIP = %q", got)
	}
}
