package provider

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"testing"
)

func hmacHex(secret string, body []byte) string {
	m := hmac.New(sha256.New, []byte(secret))
	m.Write(body)
	return hex.EncodeToString(m.Sum(nil))
}

func TestDetectFromURL(t *testing.T) {
	cases := []struct {
		in       string
		wantName string
		wantHost string
	}{
		{"https://github.com/alysnnix/vmx", "github", "https://github.com"},
		{"https://gitlab.com/org/app", "gitlab", "https://gitlab.com"},
		{"git@bitbucket.org:team/svc.git", "bitbucket", "https://bitbucket.org"},
		{"https://git.mycompany.internal/dev/api", "gitea", "https://git.mycompany.internal"},
	}
	for _, tc := range cases {
		name, host := DetectFromURL(tc.in)
		if name != tc.wantName || host != tc.wantHost {
			t.Errorf("DetectFromURL(%q) = (%q, %q), want (%q, %q)", tc.in, name, host, tc.wantName, tc.wantHost)
		}
	}
}

func TestWebhookSignaturesAcrossProviders(t *testing.T) {
	body := []byte(`{"action":"queued"}`)
	sec := "supersecret"

	gh := &GitHub{}
	hGH := http.Header{"X-Hub-Signature-256": {"sha256=" + hmacHex(sec, body)}}
	if !gh.VerifyWebhook(sec, body, hGH) || gh.VerifyWebhook("wrong", body, hGH) {
		t.Fatal("github HMAC verification failed")
	}

	gl := &GitLab{}
	hGL := http.Header{"X-Gitlab-Token": {sec}}
	if !gl.VerifyWebhook(sec, body, hGL) || gl.VerifyWebhook("wrong", body, hGL) {
		t.Fatal("gitlab token verification failed")
	}

	gt := &Gitea{}
	hGT := http.Header{"X-Gitea-Signature": {hmacHex(sec, body)}}
	if !gt.VerifyWebhook(sec, body, hGT) || gt.VerifyWebhook("wrong", body, hGT) {
		t.Fatal("gitea HMAC verification failed")
	}

	bb := &Bitbucket{}
	hBB := http.Header{"X-Hub-Signature": {"sha256=" + hmacHex(sec, body)}}
	if !bb.VerifyWebhook(sec, body, hBB) || bb.VerifyWebhook("wrong", body, hBB) {
		t.Fatal("bitbucket HMAC verification failed")
	}
}
