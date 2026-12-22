package hooks

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func TestJobStartedHookSecurity(t *testing.T) {
	dir := t.TempDir()
	hookPath := filepath.Join(dir, "job-started.sh")
	if err := os.WriteFile(hookPath, []byte(JobStartedScript), 0o755); err != nil {
		t.Fatalf("write hook: %v", err)
	}

	cases := []struct {
		name         string
		expected     string
		actor        string
		trigActor    string
		eventName    string
		refName      string
		denyBranches string
		allowTarget  string
		wantOK       bool
	}{
		{"matching actor allowed", "alysnnix", "alysnnix", "alysnnix", "pull_request", "feat/x", "main", "", true},
		{"mixed case actor allowed", "alysnnix", "Alysnnix", "ALYSNNIX", "push", "dev", "", "", true},
		{"matching actor with empty triggering", "alysnnix", "alysnnix", "", "push", "dev", "", "", true},
		{"different actor blocked", "alysnnix", "guilherme", "guilherme", "pull_request", "feat/x", "", "", false},
		{"rerun by other actor blocked", "alysnnix", "alysnnix", "guilherme", "pull_request", "feat/x", "", "", false},
		{"missing expected actor blocked", "", "alysnnix", "alysnnix", "push", "dev", "", "", false},
		{"empty github actor blocked", "alysnnix", "", "", "push", "dev", "", "", false},
		{"actor suffix injection blocked", "alysnnix", "alysnnix ", "alysnnix", "push", "dev", "", "", false},
		{"pull_request_target blocked by default", "alysnnix", "alysnnix", "alysnnix", "pull_request_target", "main", "", "", false},
		{"pull_request_target allowed on opt-in", "alysnnix", "alysnnix", "alysnnix", "pull_request_target", "main", "", "1", true},
		{"opt-in still blocks other actors", "alysnnix", "guilherme", "guilherme", "pull_request_target", "main", "", "1", false},
		{"denied branch blocked", "alysnnix", "alysnnix", "alysnnix", "push", "main", "main,release", "", false},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			cmd := exec.Command("bash", hookPath)
			cmd.Env = []string{
				"PATH=" + os.Getenv("PATH"),
				"VMX_EXPECTED_ACTOR=" + tc.expected,
				"GITHUB_ACTOR=" + tc.actor,
				"GITHUB_TRIGGERING_ACTOR=" + tc.trigActor,
				"GITHUB_EVENT_NAME=" + tc.eventName,
				"GITHUB_REF_NAME=" + tc.refName,
				"VMX_DENY_BRANCHES=" + tc.denyBranches,
				"VMX_ALLOW_PR_TARGET=" + tc.allowTarget,
			}
			err := cmd.Run()
			if tc.wantOK && err != nil {
				t.Errorf("expected hook to allow, got error: %v", err)
			}
			if !tc.wantOK && err == nil {
				t.Errorf("expected hook to block, but it exited 0")
			}
		})
	}
}
