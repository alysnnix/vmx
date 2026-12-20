package protocol

import (
	"encoding/json"
	"testing"
)

func TestEncodeRoundTrip(t *testing.T) {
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

func TestEncodeRejectsUnsupportedValue(t *testing.T) {
	if _, err := Encode(TypeHello, make(chan int)); err == nil {
		t.Fatal("expected error encoding channel")
	}
}
