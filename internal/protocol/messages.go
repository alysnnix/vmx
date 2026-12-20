package protocol

import "encoding/json"

const (
	TypeHello       = "hello"
	TypeHeartbeat   = "heartbeat"
	TypeRunJob      = "run_job"
	TypeCancelJob   = "cancel_job"
	TypeJobStarted  = "job_started"
	TypeJobFinished = "job_finished"
)

// Envelope wraps every WebSocket message exchanged between the control plane
// and a local vmx daemon.
type Envelope struct {
	Type    string          `json:"type"`
	Payload json.RawMessage `json:"payload"`
}

// Hello is sent by the daemon immediately after opening the WebSocket.
type Hello struct {
	Login   string `json:"login"`
	OS      string `json:"os"`
	Arch    string `json:"arch"`
	CPUs    int    `json:"cpus"`
	MaxJobs int    `json:"max_jobs"`
}

// Heartbeat reports current daemon capacity.
type Heartbeat struct {
	ActiveJobs int `json:"active_jobs"`
	FreeSlots  int `json:"free_slots"`
}

// RunJob is sent by the control plane to dispatch a single ephemeral runner job.
type RunJob struct {
	JobID         int64  `json:"job_id"`
	Provider      string `json:"provider,omitempty"`
	RunnerType    string `json:"runner_type,omitempty"`
	HostURL       string `json:"host_url,omitempty"`
	Repo          string `json:"repo"`
	ExpectedActor string `json:"expected_actor"`
	JITConfig     string `json:"jit_config"`
	TimeoutSec    int    `json:"timeout_sec"`
}

// CancelJob instructs the daemon to terminate an in-flight microVM.
type CancelJob struct {
	JobID int64 `json:"job_id"`
}

// JobStarted notifies the control plane that the microVM boot has started.
type JobStarted struct {
	JobID int64 `json:"job_id"`
}

// JobFinished reports the final outcome of a microVM job execution.
type JobFinished struct {
	JobID      int64  `json:"job_id"`
	ExitCode   int    `json:"exit_code"`
	DurationMS int64  `json:"duration_ms"`
	Error      string `json:"error,omitempty"`
}

// Message is the sealed union of all strongly typed protocol payloads.
type Message interface {
	isProtocolMessage()
}

func (Hello) isProtocolMessage()       {}
func (Heartbeat) isProtocolMessage()   {}
func (RunJob) isProtocolMessage()      {}
func (CancelJob) isProtocolMessage()   {}
func (JobStarted) isProtocolMessage()  {}
func (JobFinished) isProtocolMessage() {}

// Encode wraps a strongly typed Message into a JSON-encoded Envelope.
func Encode(msgType string, v Message) ([]byte, error) {
	payload, err := json.Marshal(v)
	if err != nil {
		return nil, err
	}
	return json.Marshal(Envelope{Type: msgType, Payload: payload})
}
