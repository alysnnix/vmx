package provider

import "testing"

func TestDetectFromURL(t *testing.T) {
	cases := []struct {
		url      string
		wantProv string
		wantHost string
	}{
		{"https://github.com/alysnnix/vmx", "github", "https://github.com"},
		{"git@github.com:alysnnix/vmx.git", "github", "https://github.com"},
		{"https://gitlab.com/org/repo", "gitlab", "https://gitlab.com"},
		{"https://gitlab.company.internal/org/repo", "gitlab", "https://gitlab.company.internal"},
		{"https://bitbucket.org/org/repo", "bitbucket", "https://bitbucket.org"},
		{"https://git.mycompany.dev/team/app", "gitea", "https://git.mycompany.dev"},
		{"alysnnix/vmx", "github", "https://github.com"},
	}
	for _, tc := range cases {
		prov, host := DetectFromURL(tc.url)
		if prov != tc.wantProv || host != tc.wantHost {
			t.Errorf("DetectFromURL(%q) = (%q, %q), want (%q, %q)", tc.url, prov, host, tc.wantProv, tc.wantHost)
		}
	}
}

func TestVerifyHMACSHA256FailClosed(t *testing.T) {
	if VerifyHMACSHA256("", []byte("payload"), "sha256=abc", "sha256=") {
		t.Fatal("VerifyHMACSHA256 must reject empty secret")
	}
	if VerifyHMACSHA256("sec", []byte("payload"), "bad-prefix", "sha256=") {
		t.Fatal("VerifyHMACSHA256 must reject wrong prefix")
	}
}
