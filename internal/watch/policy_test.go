package watch

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestRunAllowedPolicies(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Path == "/repos/o/r/commits/signed123" {
			_, _ = w.Write([]byte(`{"commit":{"verification":{"verified":true}}}`))
			return
		}
		_, _ = w.Write([]byte(`{"commit":{"verification":{"verified":false}}}`))
	}))
	defer srv.Close()

	makeRun := func(event, branch, sha string) ghRun {
		var r ghRun
		r.ID = 1
		r.Event = event
		r.HeadBranch = branch
		r.HeadSHA = sha
		r.Actor.Login = "alysnnix"
		return r
	}

	var buf bytes.Buffer
	ctx := context.Background()

	if runAllowed(ctx, srv.URL, "t", "o/r", makeRun("pull_request_target", "main", "signed123"), "alysnnix", Config{}, &buf) {
		t.Fatal("pull_request_target must be blocked by default")
	}
	if runAllowed(ctx, srv.URL, "t", "o/r", makeRun("push", "main", "signed123"), "alysnnix", Config{DenyBranches: []string{"main"}}, &buf) {
		t.Fatal("denied branch main must be blocked")
	}
	if runAllowed(ctx, srv.URL, "t", "o/r", makeRun("push", "feat/a", "unsigned999"), "alysnnix", Config{RequireSigned: true}, &buf) {
		t.Fatal("unsigned commit must be blocked when RequireSigned is true")
	}
	if !runAllowed(ctx, srv.URL, "t", "o/r", makeRun("pull_request", "feat/a", "signed123"), "alysnnix", Config{RequireSigned: true, DenyBranches: []string{"main"}}, &buf) {
		t.Fatal("verified signed commit on allowed branch should pass")
	}
}
