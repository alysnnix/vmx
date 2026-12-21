package ghclient

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
)

func TestActorVarName(t *testing.T) {
	cases := map[string]string{
		"alysnnix":  "VMX_ALYSNNIX",
		"My-User":   "VMX_MY_USER",
		"dev.123":   "VMX_DEV_123",
		" aly_run ": "VMX_ALY_RUN",
	}
	for in, want := range cases {
		if got := ActorVarName(in); got != want {
			t.Errorf("ActorVarName(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestSetOnlineVarAndActorVar(t *testing.T) {
	var mu sync.Mutex
	vars := map[string]string{}

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		switch r.Method {
		case http.MethodPatch:
			var body struct{ Name, Value string }
			_ = json.NewDecoder(r.Body).Decode(&body)
			if _, ok := vars[body.Name]; !ok {
				w.WriteHeader(http.StatusNotFound)
				return
			}
			vars[body.Name] = body.Value
			w.WriteHeader(http.StatusNoContent)
		case http.MethodPost:
			var body struct{ Name, Value string }
			_ = json.NewDecoder(r.Body).Decode(&body)
			vars[body.Name] = body.Value
			w.WriteHeader(http.StatusCreated)
		case http.MethodDelete:
			name := r.URL.Path[len("/repos/o/r/actions/variables/"):]
			delete(vars, name)
			w.WriteHeader(http.StatusNoContent)
		}
	}))
	defer srv.Close()

	c := &Client{Token: "tok", APIBase: srv.URL}
	ctx := context.Background()

	if err := c.SetOnlineVar(ctx, "o/r", []string{"alysnnix"}); err != nil {
		t.Fatalf("SetOnlineVar online: %v", err)
	}
	if err := c.SetActorVar(ctx, "o/r", "alysnnix", true); err != nil {
		t.Fatalf("SetActorVar online: %v", err)
	}
	if vars["VMX_ONLINE"] != `["alysnnix"]` || vars["VMX_RUNNER"] != "vmx-alysnnix" || vars["VMX_ALYSNNIX"] != "vmx-alysnnix" {
		t.Fatalf("unexpected vars online: %#v", vars)
	}

	if err := c.SetOnlineVar(ctx, "o/r", []string{}); err != nil {
		t.Fatalf("SetOnlineVar offline: %v", err)
	}
	if err := c.SetActorVar(ctx, "o/r", "alysnnix", false); err != nil {
		t.Fatalf("SetActorVar offline: %v", err)
	}
	if _, ok := vars["VMX_RUNNER"]; ok {
		t.Fatalf("VMX_RUNNER should be deleted offline: %#v", vars)
	}
	if _, ok := vars["VMX_ALYSNNIX"]; ok {
		t.Fatalf("VMX_ALYSNNIX should be deleted offline: %#v", vars)
	}
}

func TestGenerateJITConfigAndSyncPresence(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/repos/o/r/actions/runners/generate-jitconfig" {
			_, _ = w.Write([]byte(`{"encoded_jit_config":"JIT_OK"}`))
			return
		}
		if r.Method == http.MethodPatch || r.Method == http.MethodPost || r.Method == http.MethodDelete {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		http.Error(w, "err", http.StatusInternalServerError)
	}))
	defer srv.Close()

	c := &Client{Token: "tok", APIBase: srv.URL}
	jit, err := c.GenerateJITConfig(context.Background(), "o/r", "vmx-1", []string{"vmx-aly"})
	if err != nil || jit != "JIT_OK" {
		t.Fatalf("GenerateJITConfig = %q, err=%v", jit, err)
	}
	if _, err := c.GenerateJITConfig(context.Background(), "o/bad", "vmx-1", nil); err == nil {
		t.Fatal("expected HTTP 500 error")
	}
	SyncPresence(c, []string{"o/r"}, "aly", true, []string{"aly"}, nil)
	SyncPresence(nil, nil, "aly", false, nil, nil)
}
