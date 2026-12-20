package protocol

import (
	"encoding/json"
	"errors"
	"testing"
)

type badPayload struct{}

func (badPayload) isProtocolMessage()           {}
func (badPayload) MarshalJSON() ([]byte, error) { return nil, errors.New("marshal boom") }

func TestEncodeRoundTrip(t *testing.T) {
	for _, m := range []Message{Hello{}, Heartbeat{}, CancelJob{}, JobStarted{}, JobFinished{}} {
		if _, err := Encode(TypeHello, m); err != nil {
			t.Fatalf("Encode(%T): %v", m, err)
		}
	}
	in := RunJob{
		JobID: 42, Repo: "alysnnix/vmx", ExpectedActor: "alysnnix",
		Provider: "github", RunnerType: "github-actions", JITConfig: "tok", TimeoutSec: 600,
	}
	raw, err := Encode(TypeRunJob, in)
	if err != nil {
		t.Fatalf("Encode: %v", err)
	}
	var env Envelope
	if err := json.Unmarshal(raw, &env); err != nil {
		t.Fatalf("unmarshal envelope: %v", err)
	}
	if env.Type != TypeRunJob {
		t.Fatalf("Type = %q, want %q", env.Type, TypeRunJob)
	}
	var out RunJob
	if err := json.Unmarshal(env.Payload, &out); err != nil {
		t.Fatalf("unmarshal payload: %v", err)
	}
	if out.JobID != 42 || out.Repo != "alysnnix/vmx" || out.ExpectedActor != "alysnnix" {
		t.Fatalf("unexpected decoded payload: %+v", out)
	}
}

func TestEncodeReturnsMarshalError(t *testing.T) {
	if _, err := Encode(TypeHello, badPayload{}); err == nil {
		t.Fatal("expected error from failing MarshalJSON")
	}
}
