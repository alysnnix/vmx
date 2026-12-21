package daemon

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"

	"github.com/alysnnix/vmx/internal/config"
	"github.com/alysnnix/vmx/internal/doctor"
	"github.com/alysnnix/vmx/internal/protocol"
)

func TestToWSURLAndRunValidation(t *testing.T) {
	cases := map[string]string{
		"https://vmx.example.com":  "wss://vmx.example.com/ws",
		"http://localhost:8080/":   "ws://localhost:8080/ws",
		"vmx.example.com":          "wss://vmx.example.com/ws",
		"wss://vmx.example.com/ws": "wss://vmx.example.com/ws",
	}
	for in, want := range cases {
		if got := toWSURL(in); got != want {
			t.Fatalf("toWSURL(%q) = %q, want %q", in, got, want)
		}
	}
	var log bytes.Buffer
	if err := Run(context.Background(), config.Paths{}, doctor.ToolPaths{}, Config{}, &log); err == nil {
		t.Fatal("expected error for missing server")
	}
	if err := Run(context.Background(), config.Paths{}, doctor.ToolPaths{}, Config{ServerURL: "http://x"}, &log); err == nil {
		t.Fatal("expected error for missing login")
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := Run(ctx, config.Paths{}, doctor.ToolPaths{}, Config{ServerURL: "http://x", Login: "aly"}, &log); err != nil {
		t.Fatalf("canceled Run returned err: %v", err)
	}
}

func TestSessionHelloMismatchAndCancel(t *testing.T) {
	gotHello := make(chan protocol.Hello, 1)
	gotFin := make(chan protocol.JobFinished, 2)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		conn, err := websocket.Accept(w, r, nil)
		if err != nil {
			return
		}
		defer conn.Close(websocket.StatusNormalClosure, "")
		ctx := r.Context()
		_, raw, err := conn.Read(ctx)
		if err != nil {
			return
		}
		var env protocol.Envelope
		_ = json.Unmarshal(raw, &env)
		var h protocol.Hello
		_ = json.Unmarshal(env.Payload, &h)
		gotHello <- h

		badJob, _ := protocol.Encode(protocol.TypeRunJob, protocol.RunJob{JobID: 7, Repo: "o/r", ExpectedActor: "mallory"})
		_ = conn.Write(ctx, websocket.MessageText, badJob)
		cancelMsg, _ := protocol.Encode(protocol.TypeCancelJob, protocol.CancelJob{JobID: 7})
		_ = conn.Write(ctx, websocket.MessageText, cancelMsg)

		_, raw2, err := conn.Read(ctx)
		if err == nil {
			var env2 protocol.Envelope
			_ = json.Unmarshal(raw2, &env2)
			var fin protocol.JobFinished
			_ = json.Unmarshal(env2.Payload, &fin)
			gotFin <- fin
		}
	}))
	defer srv.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	var log bytes.Buffer
	_ = runSession(ctx, toWSURL(srv.URL), "alysnnix", config.Paths{}, doctor.ToolPaths{}, Config{AuthToken: "tok", MaxJobs: 2}, &log)

	select {
	case h := <-gotHello:
		if h.Login != "alysnnix" || h.MaxJobs != 2 {
			t.Fatalf("hello = %+v", h)
		}
	default:
		t.Fatal("did not receive hello")
	}
	select {
	case fin := <-gotFin:
		if fin.JobID != 7 || fin.ExitCode != 1 || !strings.Contains(fin.Error, "actor mismatch") {
			t.Fatalf("unexpected finish = %+v", fin)
		}
	default:
		t.Fatal("did not receive mismatch rejection")
	}
}
