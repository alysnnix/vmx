package cidata

import (
	"strings"
	"testing"
)

func TestRenderUserDataCommand(t *testing.T) {
	out, err := RenderUserData(Spec{Command: "echo hello"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !strings.Contains(out, "VMX_GUEST_READY") || !strings.Contains(out, "VMX_GUEST_EXIT") {
		t.Errorf("missing lifecycle markers in user-data:\n%s", out)
	}
	if !strings.Contains(out, "poweroff -f") {
		t.Errorf("missing poweroff in user-data:\n%s", out)
	}
}

func TestRenderUserDataJITRequiresActor(t *testing.T) {
	_, err := RenderUserData(Spec{JITConfig: "abc123"})
	if err == nil {
		t.Fatal("expected error when ExpectedActor is empty for JITConfig")
	}

	out, err := RenderUserData(Spec{
		JITConfig:     "abc123",
		ExpectedActor: "alysnnix",
		HookScript:    "#!/bin/bash\nexit 0\n",
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	for _, want := range []string{
		`base64 -d`,
		`export VMX_EXPECTED_ACTOR`,
		`ACTIONS_RUNNER_HOOK_JOB_STARTED=/opt/vmx/job-started.sh`,
		`--jitconfig`,
	} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q in JIT user-data:\n%s", want, out)
		}
	}
}

func TestRenderUserDataPreventsShellAndYAMLInjection(t *testing.T) {
	if _, err := RenderUserData(Spec{JITConfig: "ok", ExpectedActor: "aly$(id)"}); err == nil {
		t.Fatal("expected error for shell metacharacters in ExpectedActor")
	}

	out, err := RenderUserData(Spec{
		JITConfig:     "$(touch /tmp/pwned)`id`$HOME",
		ExpectedActor: "alysnnix",
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if strings.Contains(out, "$(touch") || strings.Contains(out, "`id`") {
		t.Fatalf("raw shell metacharacters leaked into user-data:\n%s", out)
	}

	meta := RenderMetaData(Spec{InstanceID: "id\nrun: evil", Hostname: "host\nfoo: bar"})
	if strings.Contains(meta, "\nrun:") || strings.Contains(meta, "\nfoo:") {
		t.Fatalf("YAML injection leaked into meta-data:\n%s", meta)
	}
}
