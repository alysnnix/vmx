package policy

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestAllowedPolicies(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Path == "/repos/o/r/commits/signed123" {
			_, _ = w.Write([]byte(`{"commit":{"verification":{"verified":true}}}`))
			return
		}
		_, _ = w.Write([]byte(`{"commit":{"verification":{"verified":false}}}`))
	}))
	defer srv.Close()

	var buf bytes.Buffer
	ctx := context.Background()

	if Allowed(ctx, srv.URL, "t", "o/r", RunMeta{ID: 1, Event: "pull_request_target", HeadBranch: "main", HeadSHA: "signed123", Actor: "alysnnix"}, "alysnnix", Rules{}, &buf) {
		t.Fatal("pull_request_target must be blocked by default")
	}
	if Allowed(ctx, srv.URL, "t", "o/r", RunMeta{ID: 1, Event: "push", HeadBranch: "main", HeadSHA: "signed123", Actor: "alysnnix"}, "alysnnix", Rules{DenyBranches: []string{"main"}}, &buf) {
		t.Fatal("denied branch main must be blocked")
	}
	if Allowed(ctx, srv.URL, "t", "o/r", RunMeta{ID: 1, Event: "push", HeadBranch: "feat/a", HeadSHA: "unsigned999", Actor: "alysnnix"}, "alysnnix", Rules{RequireSigned: true}, &buf) {
		t.Fatal("unsigned commit must be blocked when RequireSigned is true")
	}
	if !Allowed(ctx, srv.URL, "t", "o/r", RunMeta{ID: 1, Event: "pull_request", HeadBranch: "feat/a", HeadSHA: "signed123", Actor: "alysnnix"}, "alysnnix", Rules{RequireSigned: true, DenyBranches: []string{"main"}}, &buf) {
		t.Fatal("verified signed commit on allowed branch should pass")
	}
}
