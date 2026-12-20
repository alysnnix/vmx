package setup

import (
	"strings"
	"testing"
)

func TestParseRepoURL(t *testing.T) {
	cases := []struct {
		in        string
		wantOwner string
		wantRepo  string
		wantErr   bool
	}{
		{"https://github.com/alysnnix/vmx", "alysnnix", "vmx", false},
		{"https://github.com/alysnnix/vmx.git", "alysnnix", "vmx", false},
		{"git@github.com:alysnnix/vmx.git", "alysnnix", "vmx", false},
		{"https://gitlab.com/org/app", "org", "app", false},
		{"git@git.company.internal:team/api.git", "team", "api", false},
		{"alysnnix/vmx", "alysnnix", "vmx", false},
		{"../etc/passwd", "", "", true},
		{"owner/repo/extra", "", "", true},
		{"invalid", "", "", true},
	}
	for _, tc := range cases {
		o, r, err := ParseRepoURL(tc.in)
		if (err != nil) != tc.wantErr {
			t.Errorf("ParseRepoURL(%q) err=%v wantErr=%v", tc.in, err, tc.wantErr)
			continue
		}
		if o != tc.wantOwner || r != tc.wantRepo {
			t.Errorf("ParseRepoURL(%q) = (%q, %q), want (%q, %q)", tc.in, o, r, tc.wantOwner, tc.wantRepo)
		}
	}
}

func TestDetectStack(t *testing.T) {
	st := DetectStack(
		[]string{"go.mod", "package.json", "pnpm-lock.yaml", "Dockerfile"},
		[]string{"steps:\n  - run: pytest\n"},
	)
	if !st.Go || !st.Node || !st.Pnpm || !st.Docker || !st.Python {
		t.Fatalf("unexpected stack: %+v", st)
	}
	script := ProvisionScript("alysnnix/vmx", st)
	if !strings.Contains(script, "VMX_SETUP_OK repo=alysnnix/vmx") {
		t.Errorf("missing completion marker in script")
	}
}
