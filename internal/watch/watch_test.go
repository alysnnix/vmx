package watch

import (
	"context"
	"net/http"
	"net/http/httptest"
	"reflect"
	"testing"
)

func TestMergeOnline(t *testing.T) {
	got := mergeOnline([]string{"guilherme"}, "alysnnix", true)
	want := []string{"alysnnix", "guilherme"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("add: got %v, want %v", got, want)
	}

	got = mergeOnline(got, "alysnnix", false)
	want = []string{"guilherme"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("remove: got %v, want %v", got, want)
	}
}

func TestRunMatchesActor(t *testing.T) {
	var r ghRun
	r.Actor.Login = "alysnnix"
	r.TriggeringActor.Login = "alysnnix"
	if !runMatchesActor(r, "alysnnix") {
		t.Fatal("expected matching actor to be allowed")
	}

	r.TriggeringActor.Login = "guilherme"
	if runMatchesActor(r, "alysnnix") {
		t.Fatal("expected mismatched triggering_actor to be rejected")
	}
}

func TestHasLabel(t *testing.T) {
	if !hasLabel([]string{"self-hosted", "vmx-alysnnix"}, "vmx-alysnnix") {
		t.Fatal("expected label match")
	}
	if hasLabel([]string{"ubuntu-latest"}, "vmx-alysnnix") {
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

	b, err := ghGetBytes(context.Background(), srv.URL, "tok")
	if err != nil || string(b) != `{"login":"alysnnix"}` {
		t.Fatalf("ghGetBytes ok = %q err=%v", string(b), err)
	}
	if _, err := ghGetBytes(context.Background(), srv.URL, "wrong"); err == nil {
		t.Fatal("expected HTTP 401 error")
	}
	if _, err := ghGetBytes(context.Background(), "://bad", "tok"); err == nil {
		t.Fatal("expected bad URL error")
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
