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
		name      string
		expected  string
		actor     string
		trigActor string
		wantOK    bool
	}{
		{"matching actor allowed", "alysnnix", "alysnnix", "alysnnix", true},
		{"matching actor with empty triggering", "alysnnix", "alysnnix", "", true},
		{"different actor blocked", "alysnnix", "guilherme", "guilherme", false},
		{"rerun by other actor blocked", "alysnnix", "alysnnix", "guilherme", false},
		{"missing expected actor blocked", "", "alysnnix", "alysnnix", false},
		{"empty github actor blocked", "alysnnix", "", "", false},
		{"actor suffix injection blocked", "alysnnix", "alysnnix ", "alysnnix", false},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			cmd := exec.Command("bash", hookPath)
			cmd.Env = []string{
				"PATH=" + os.Getenv("PATH"),
				"VMX_EXPECTED_ACTOR=" + tc.expected,
				"GITHUB_ACTOR=" + tc.actor,
				"GITHUB_TRIGGERING_ACTOR=" + tc.trigActor,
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
