package requeue

import (
	"bytes"
	"errors"
	"strings"
	"testing"
	"time"
)

func TestNoSecondClaimWhileInFlight(t *testing.T) {
	now := time.Unix(1000, 0)
	tr := &Tracker{Now: func() time.Time { return now }}
	var log bytes.Buffer
	if !tr.Claim(1, &log) {
		t.Fatal("first claim refused")
	}
	now = now.Add(24 * time.Hour)
	if tr.Claim(1, &log) || !tr.Claim(2, &log) || tr.Claim(1, &log) {
		t.Fatal("a job in flight was claimed again, or blocked another")
	}
}

func TestCooldownAndCappedBackoff(t *testing.T) {
	now := time.Unix(1000, 0)
	tr := &Tracker{Now: func() time.Time { return now }}
	var log bytes.Buffer
	tr.Claim(1, &log)
	step := func(ok bool, want time.Duration) {
		t.Helper()
		tr.Finish(1, ok)
		now = now.Add(want - time.Nanosecond)
		if tr.Claim(1, &log) {
			t.Fatalf("claimed before %s", want)
		}
		now = now.Add(time.Nanosecond)
		if !tr.Claim(1, &log) {
			t.Fatalf("not claimed after %s", want)
		}
	}
	step(true, Cooldown)
	for _, want := range []time.Duration{Backoff, 2 * Backoff, 4 * Backoff, 8 * Backoff, 16 * Backoff, MaxBackoff, MaxBackoff} {
		step(false, want)
	}
	step(true, Cooldown)
	step(false, Backoff)
	if !strings.Contains(log.String(), "[vmx-watch] retrying job=1: still queued") {
		t.Fatalf("no retry log: %q", log.String())
	}
}

func TestIdleJobsAreForgotten(t *testing.T) {
	now := time.Unix(1000, 0)
	tr := &Tracker{Now: func() time.Time { return now }}
	var log bytes.Buffer
	tr.Claim(1, &log)
	tr.Claim(2, &log)
	tr.Finish(1, true)
	tr.Finish(9, true)
	now = now.Add(2 * forgetAfter)
	tr.Claim(3, &log)
	if len(tr.jobs) != 2 || tr.jobs[1] != nil {
		t.Fatalf("tracked %d jobs, want the running one and the new one", len(tr.jobs))
	}
}

func TestLeft(t *testing.T) {
	for raw, want := range map[string]bool{
		`{"status":"queued"}`: false, `{"status":"in_progress"}`: true,
		`{"status":"completed"}`: true, `{}`: false, `nope`: false,
	} {
		if _, left := Left([]byte(raw), nil); left != want {
			t.Errorf("Left(%s) = %v, want %v", raw, left, want)
		}
	}
	if _, left := Left([]byte(`{"status":"completed"}`), errors.New("boom")); left {
		t.Error("a failed check must not skip the job")
	}
}
