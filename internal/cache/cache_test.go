package cache

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

func TestDraftIsPrivateUntilPublished(t *testing.T) {
	s := Store{Dir: filepath.Join(t.TempDir(), "cache"), Repo: "Acme/App", SizeGB: 1}
	if d := s.Reader(); d.Path != "" {
		t.Fatalf("cache before any publish: %+v", d)
	}
	d, err := s.Draft(context.Background(), 7)
	if err != nil {
		t.Fatal(err)
	}
	if got := s.Reader(); got.Path != "" {
		t.Fatalf("a draft is visible to other jobs: %+v", got)
	}
	if err := d.Publish(); err != nil {
		t.Fatal(err)
	}
	d.Discard()
	r := s.Reader()
	if r.Path != filepath.Join(s.Dir, "acme@app.raw") || r.Writable {
		t.Fatalf("published cache = %+v", r)
	}
	r.Discard()
	if err := r.Publish(); err == nil || s.Reader().Path == "" {
		t.Fatal("a reader changed the cache")
	}
}

func TestDraftKeepsContentAndDiscardRestores(t *testing.T) {
	s := Store{Dir: t.TempDir(), Repo: "acme/app", SizeGB: 1}
	published := filepath.Join(s.Dir, "acme@app.raw")
	if err := os.WriteFile(published, []byte("deps"), 0o600); err != nil {
		t.Fatal(err)
	}
	d, err := s.Draft(context.Background(), 1)
	if err != nil {
		t.Fatal(err)
	}
	f, err := os.OpenFile(d.Path, os.O_RDWR, 0)
	if err != nil {
		t.Fatal(err)
	}
	head := make([]byte, 4)
	if _, err := f.ReadAt(head, 0); err != nil || string(head) != "deps" {
		t.Fatalf("draft starts with %q err=%v", head, err)
	}
	_, _ = f.WriteAt([]byte("evil"), 0)
	f.Close()
	d.Discard()
	if raw, _ := os.ReadFile(published); string(raw) != "deps" {
		t.Fatalf("a discarded draft changed the cache: %q", raw)
	}
}

func TestDraftRefusals(t *testing.T) {
	dir := t.TempDir()
	for _, repo := range []string{"", "app", "../../etc", "a/b/c", "a/b,readonly=off"} {
		if _, err := (Store{Dir: dir, Repo: repo, SizeGB: 1}).Draft(context.Background(), 1); err == nil {
			t.Errorf("repository %q accepted", repo)
		}
	}
	if _, err := (Store{Dir: dir, Repo: "a/b", SizeGB: 1 << 30}).Draft(context.Background(), 1); err == nil {
		t.Error("draft larger than the free space accepted")
	}
	a, _ := Store{Dir: dir, Repo: "a/b.c"}.path()
	b, _ := Store{Dir: dir, Repo: "a/b-c"}.path()
	if a == b {
		t.Error("two repositories share one cache")
	}
}

func TestPruneDrafts(t *testing.T) {
	s := Store{Dir: t.TempDir(), Repo: "a/b", SizeGB: 1}
	live, err := s.Draft(context.Background(), 1)
	if err != nil {
		t.Fatal(err)
	}
	dead := filepath.Join(s.Dir, "a@b.raw.draft-999999999-1")
	kept := filepath.Join(s.Dir, "a@b.raw")
	for _, p := range []string{dead, kept} {
		if err := os.WriteFile(p, nil, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	PruneDrafts(s.Dir)
	if _, err := os.Stat(dead); err == nil {
		t.Error("draft of a dead process kept")
	}
	for _, p := range []string{live.Path, kept} {
		if _, err := os.Stat(p); err != nil {
			t.Errorf("%s was deleted", p)
		}
	}
}
