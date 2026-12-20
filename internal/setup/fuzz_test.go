package setup

import (
	"strings"
	"testing"
)

func FuzzParseRepoURL(f *testing.F) {
	f.Add("https://github.com/alysnnix/vmx")
	f.Add("git@gitlab.com:alysnnix/vmx.git")
	f.Add("alysnnix/vmx")
	f.Add("../../etc/passwd")
	f.Add("https://git.internal.corp/org/repo")

	f.Fuzz(func(t *testing.T, input string) {
		owner, repo, err := ParseRepoURL(input)
		if err != nil {
			return
		}
		if owner == "" || repo == "" {
			t.Fatalf("empty owner/repo for %q", input)
		}
		if strings.Contains(owner, "..") || strings.Contains(repo, "..") || strings.Contains(owner, "/") || strings.Contains(repo, "/") {
			t.Fatalf("unsafe owner=%q repo=%q for %q", owner, repo, input)
		}
	})
}
