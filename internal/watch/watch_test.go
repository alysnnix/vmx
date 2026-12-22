package watch

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/alysnnix/vmx/internal/config"
)

func TestMergeOnline(t *testing.T) {
	got := mergeOnline([]string{"guilherme"}, "alysnnix", true)
	if want := []string{"alysnnix", "guilherme"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("add: got %v, want %v", got, want)
	}
	got = mergeOnline(got, "alysnnix", false)
	if want := []string{"guilherme"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("remove: got %v, want %v", got, want)
	}
}

func TestRunMatchesActor(t *testing.T) {
	var r ghRun
	r.Actor.Login, r.TriggeringActor.Login = "alysnnix", "alysnnix"
	if !runMatchesActor(r, "alysnnix") {
		t.Fatal("expected matching actor to be allowed")
	}
	r.TriggeringActor.Login = "guilherme"
	if runMatchesActor(r, "alysnnix") {
		t.Fatal("expected mismatched triggering_actor to be rejected")
	}
}

func TestHasLabel(t *testing.T) {
	if !hasLabel([]string{"self-hosted", "vmx-alysnnix"}, "vmx-alysnnix") || hasLabel([]string{"ubuntu-latest"}, "vmx-alysnnix") {
		t.Fatal("unexpected label match")
	}
}

func TestGHGetBytesAndDetectToken(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer tok" {
			http.Error(w, "unauth", http.StatusUnauthorized)
			return
		}
		_, _ = w.Write([]byte(`{"login":"alysnnix"}`))
	}))
	defer srv.Close()
	if b, err := ghGetBytes(context.Background(), srv.URL, "tok"); err != nil || string(b) != `{"login":"alysnnix"}` {
		t.Fatalf("ghGetBytes ok = %q err=%v", string(b), err)
	}
	for url, token := range map[string]string{srv.URL: "wrong", "://bad": "tok"} {
		if _, err := ghGetBytes(context.Background(), url, token); err == nil {
			t.Fatalf("expected an error from %q with token %q", url, token)
		}
	}
	t.Setenv("GITHUB_TOKEN", "from-gh-token")
	if got := detectToken(context.Background()); got != "from-gh-token" {
		t.Fatalf("detectToken GITHUB_TOKEN = %q", got)
	}
	t.Setenv("GITHUB_TOKEN", "")
	t.Setenv("GH_TOKEN", "from-gh-cli")
	if got := detectToken(context.Background()); got != "from-gh-cli" {
		t.Fatalf("detectToken GH_TOKEN = %q", got)
	}
}

type fakeGitHub string

func (f fakeGitHub) RoundTrip(r *http.Request) (*http.Response, error) {
	if _, compare, ok := strings.Cut(r.URL.Path, "/compare/"); ok {
		f = fakeGitHub(map[string]string{"new...refs/heads/main": `{"status":"identical"}`, "old...refs/heads/main": `{"status":"ahead"}`, "tag...refs/heads/main": `{"status":"diverged"}`}[compare])
	}
	return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(string(f)))}, nil
}

func TestCacheOnlyChangesAfterTrustedSuccess(t *testing.T) {
	defer func(d http.RoundTripper, r time.Duration) { http.DefaultClient.Transport, publishRetry = d, r }(http.DefaultClient.Transport, publishRetry)
	publishRetry = 0
	push := ghRun{Event: "push", HeadBranch: "main"}
	push.HeadRepository.FullName = "a/b"
	branch, pr, fork := push, push, push
	branch.HeadBranch, pr.Event, fork.HeadRepository.FullName = "feat/x", "pull_request", "evil/b"
	const ok = `{"status":"completed","conclusion":"success","runner_name":"mine","head_sha":"new"}`
	for name, c := range map[string]struct {
		run      ghRun
		job, api string
		want     bool
	}{
		"trusted":         {push, "check", ok, true},
		"older commit":    {push, "check", strings.Replace(ok, "new", "old", 1), true},
		"tag named main":  {push, "check", strings.Replace(ok, "new", "tag", 1), false},
		"no commit":       {push, "check", strings.Replace(ok, "new", "", 1), false},
		"other job":       {push, "lint", ok, false},
		"other branch":    {branch, "check", ok, false},
		"pull request":    {pr, "check", ok, false},
		"fork":            {fork, "check", ok, false},
		"failed":          {push, "check", strings.Replace(ok, "success", "failure", 1), false},
		"another runner":  {push, "check", strings.Replace(ok, "mine", "theirs", 1), false},
		"never completes": {push, "check", `{"status":"in_progress"}`, false},
	} {
		http.DefaultClient.Transport = fakeGitHub(c.api)
		w := &watcher{fullRepo: "a/b", log: &bytes.Buffer{}, paths: config.Paths{CacheDir: t.TempDir()}, cfg: Config{CacheJob: "check", CacheGB: 1, defaultBranch: "main"}}
		disk := w.cacheFor(context.Background(), ghJob{ID: 1, Name: c.job, trusted: trustedRun(c.run, "a/b", "main")})
		if disk.Writable {
			w.publishCache(context.Background(), 1, "mine", disk)
		}
		disk.Discard()
		if files, _ := os.ReadDir(w.paths.CacheDir); (len(files) == 1) != c.want {
			t.Errorf("%s: cache published = %v, want %v", name, !c.want, c.want)
		}
	}
}
