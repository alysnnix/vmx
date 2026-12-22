// Package requeue decides when a queued job may be dispatched, or dispatched
// again. A JIT runner takes any queued job with its label, so a microVM can end
// while the job it was started for is still waiting.
package requeue

import (
	"encoding/json"
	"fmt"
	"io"
	"time"
)

var (
	// Cooldown delays a retry after a run, as GitHub's job status can lag.
	Cooldown = 15 * time.Second
	// Backoff delays a retry after a failed dispatch and doubles per failure.
	Backoff = 30 * time.Second
	// MaxBackoff caps the delay after repeated failures.
	MaxBackoff = 10 * time.Minute
)

// forgetAfter is how long an idle job stays tracked once it may be retried. A
// job still queued is claimed again long before that.
const forgetAfter = time.Hour

type entry struct {
	running  bool
	failures int
	retryAt  time.Time
}

// Tracker remembers dispatched jobs. The zero value is ready to use. It is not
// safe for concurrent use: the caller holds its own lock.
type Tracker struct {
	Now  func() time.Time // defaults to time.Now
	jobs map[int64]*entry
}

func (t *Tracker) now() time.Time {
	if t.Now != nil {
		return t.Now()
	}
	return time.Now()
}

// Claim reports whether the job may be dispatched now, and marks it in flight.
func (t *Tracker) Claim(id int64, log io.Writer) bool {
	now := t.now()
	e, known := t.jobs[id]
	if known && (e.running || now.Before(e.retryAt)) {
		return false
	}
	t.prune(now)
	if t.jobs == nil {
		t.jobs = make(map[int64]*entry)
	}
	if known {
		fmt.Fprintf(log, "[vmx-watch] retrying job=%d: still queued (failures=%d)\n", id, e.failures)
	} else {
		e = &entry{}
	}
	e.running = true
	t.jobs[id] = e
	return true
}

// Finish ends a dispatch; ok is false when it failed before the job could run.
func (t *Tracker) Finish(id int64, ok bool) {
	e := t.jobs[id]
	if e == nil {
		return
	}
	delay := Cooldown
	if ok {
		e.failures = 0
	} else {
		e.failures++
		delay = Backoff
		for n := 1; n < e.failures && delay < MaxBackoff; n++ {
			delay *= 2
		}
		delay = min(delay, MaxBackoff)
	}
	e.running = false
	e.retryAt = t.now().Add(delay)
}

func (t *Tracker) prune(now time.Time) {
	for id, e := range t.jobs {
		if !e.running && now.Sub(e.retryAt) > forgetAfter {
			delete(t.jobs, id)
		}
	}
}

// Left reads the answer of GET /repos/{repo}/actions/jobs/{id} and reports the
// status of a job that is no longer queued. An error or an unreadable answer
// does not count, so the dispatch goes on.
func Left(raw []byte, err error) (string, bool) {
	var job struct {
		Status string `json:"status"`
	}
	if err != nil || json.Unmarshal(raw, &job) != nil {
		return "", false
	}
	return job.Status, job.Status != "" && job.Status != "queued"
}
