package policy

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestAllowedPolicies(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/repos/o/r/commits/signed-by-aly":
			_, _ = w.Write([]byte(`{"author":{"login":"alysnnix"},"commit":{"verification":{"verified":true}}}`))
		case "/repos/o/r/commits/signed-by-other":
			_, _ = w.Write([]byte(`{"author":{"login":"stranger"},"committer":{"login":"stranger"},"commit":{"verification":{"verified":true}}}`))
		default:
			_, _ = w.Write([]byte(`{"author":{"login":"alysnnix"},"commit":{"verification":{"verified":false}}}`))
		}
	}))
	defer srv.Close()

	var buf bytes.Buffer
	ctx := context.Background()

	if Allowed(ctx, srv.URL, "t", "o/r", RunMeta{ID: 1, Event: "pull_request_target", HeadSHA: "signed-by-aly", Actor: "alysnnix"}, "alysnnix", Rules{}, &buf) {
		t.Fatal("pull_request_target must be blocked by default")
	}
	optIn := Rules{AllowPRTarget: true}
	if !Allowed(ctx, srv.URL, "t", "o/r", RunMeta{ID: 8, Event: "pull_request_target", HeadRepo: "o/r", Actor: "alysnnix"}, "alysnnix", optIn, &buf) {
		t.Fatal("pull_request_target must pass on opt-in")
	}
	if Allowed(ctx, srv.URL, "t", "o/r", RunMeta{ID: 9, Event: "pull_request_target", HeadRepo: "attacker/r", Actor: "alysnnix"}, "alysnnix", optIn, &buf) {
		t.Fatal("opt-in must not let a fork through")
	}
	if Allowed(ctx, srv.URL, "t", "o/r", RunMeta{ID: 10, Event: "pull_request_target", Actor: "alysnnix"}, "alysnnix", optIn, &buf) {
		t.Fatal("a pull request with no head repository must count as a fork")
	}
	if Allowed(ctx, srv.URL, "t", "o/r", RunMeta{ID: 2, Event: "workflow_run", HeadSHA: "signed-by-aly", Actor: "alysnnix"}, "alysnnix", Rules{}, &buf) {
		t.Fatal("workflow_run must be blocked by default")
	}
	if Allowed(ctx, srv.URL, "t", "o/r", RunMeta{ID: 3, Event: "pull_request", HeadRepo: "attacker/r", HeadSHA: "signed-by-aly", Actor: "alysnnix"}, "alysnnix", Rules{}, &buf) {
		t.Fatal("fork PR must be blocked by default")
	}
	if Allowed(ctx, srv.URL, "t", "o/r", RunMeta{ID: 4, Event: "push", HeadBranch: "main", HeadSHA: "signed-by-aly", Actor: "alysnnix"}, "alysnnix", Rules{DenyBranches: []string{"main"}}, &buf) {
		t.Fatal("denied branch main must be blocked")
	}
	if Allowed(ctx, srv.URL, "t", "o/r", RunMeta{ID: 5, Event: "push", HeadBranch: "feat/a", HeadSHA: "unsigned999", Actor: "alysnnix"}, "alysnnix", Rules{RequireSigned: true}, &buf) {
		t.Fatal("unsigned commit must be blocked")
	}
	if Allowed(ctx, srv.URL, "t", "o/r", RunMeta{ID: 6, Event: "push", HeadBranch: "feat/a", HeadSHA: "signed-by-other", Actor: "alysnnix"}, "alysnnix", Rules{RequireSigned: true}, &buf) {
		t.Fatal("commit signed by another user must be blocked")
	}
	if !Allowed(ctx, srv.URL, "t", "o/r", RunMeta{ID: 7, Event: "pull_request", HeadRepo: "o/r", HeadBranch: "feat/a", HeadSHA: "signed-by-aly", Actor: "alysnnix"}, "alysnnix", Rules{RequireSigned: true, DenyBranches: []string{"main"}}, &buf) {
		t.Fatal("verified signed commit by same login on same repo should pass")
	}

	buf.Reset()
	WarnBroadToken("gho_broadtoken", &buf)
	if !strings.Contains(buf.String(), "Fine-grained PAT") {
		t.Fatalf("expected broad token hint, got %q", buf.String())
	}
	buf.Reset()
	WarnBroadToken("github_pat_scoped", &buf)
	if buf.Len() != 0 {
		t.Fatalf("fine-grained PAT should not warn, got %q", buf.String())
	}
}
