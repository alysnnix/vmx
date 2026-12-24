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

func TestRenderUserDataAllowsPRTargetOnlyOnOptIn(t *testing.T) {
	for _, allow := range []bool{false, true} {
		out, err := RenderUserData(Spec{JITConfig: "abc123", ExpectedActor: "alysnnix", AllowPRTarget: allow})
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if got := strings.Contains(out, "export VMX_ALLOW_PR_TARGET=1"); got != allow {
			t.Errorf("AllowPRTarget=%v: export present=%v", allow, got)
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

func TestRenderUserDataEnablesOvercommitBeforeJob(t *testing.T) {
	for name, tc := range map[string]struct {
		spec Spec
		job  string
	}{
		"command": {Spec{Command: "echo hello"}, "bash /tmp/vmx-cmd.sh"},
		"jit":     {Spec{JITConfig: "abc123", ExpectedActor: "alysnnix"}, "/opt/actions-runner/run.sh"},
	} {
		out, err := RenderUserData(tc.spec)
		if err != nil {
			t.Fatalf("%s: unexpected error: %v", name, err)
		}
		set := strings.Index(out, "sysctl -qw vm.overcommit_memory=1 || true")
		job := strings.Index(out, tc.job)
		if set < 0 || job < 0 || set > job {
			t.Errorf("%s: overcommit must be set before the job starts:\n%s", name, out)
		}
	}
}

func TestRenderUserDataCache(t *testing.T) {
	for mode, want := range map[string]string{"": "", CacheRead: "VMX_CACHE_MODE=ro", CacheWrite: "VMX_CACHE_MODE=rw"} {
		out, err := RenderUserData(Spec{Command: "true", CacheMode: mode})
		if err != nil {
			t.Fatal(err)
		}
		if (want == "") == strings.Contains(out, "VMX_CACHE") || !strings.Contains(out, want) {
			t.Errorf("mode %q: unexpected cache setup:\n%s", mode, out)
		}
		job, clean := strings.Index(out, "bash /tmp/vmx-cmd.sh"), strings.Index(out, CacheCleanMarker)
		if (mode == CacheWrite) != (clean > job) {
			t.Errorf("mode %q: clean marker at %d, job at %d", mode, clean, job)
		}
		for _, line := range strings.Split(strings.SplitN(out, "  - |\n", 2)[1], "\n") {
			if line != "" && !strings.HasPrefix(line, "    ") {
				t.Errorf("mode %q: line leaves the YAML block: %q", mode, line)
			}
		}
	}
}
