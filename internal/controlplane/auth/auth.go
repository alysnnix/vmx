package auth

import (
	"crypto/hmac"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"regexp"
	"strings"
)

var (
	validLoginRe = regexp.MustCompile(`^[a-z0-9](?:[a-z0-9-]{0,38})$`)
	validRepoRe  = regexp.MustCompile(`^[A-Za-z0-9._-]+/[A-Za-z0-9._-]+$`)
)

// VerifySignature validates GitHub's X-Hub-Signature-256 HMAC header.
func VerifySignature(secret string, payload []byte, signatureHeader string) bool {
	if secret == "" || !strings.HasPrefix(signatureHeader, "sha256=") {
		return false
	}
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write(payload)
	expected := "sha256=" + hex.EncodeToString(mac.Sum(nil))
	return hmac.Equal([]byte(expected), []byte(signatureHeader))
}

// BearerMatch compares a Bearer Authorization header in constant time.
func BearerMatch(authHeader, wantToken string) bool {
	got, ok := strings.CutPrefix(authHeader, "Bearer ")
	if !ok || wantToken == "" {
		return false
	}
	return subtle.ConstantTimeCompare([]byte(got), []byte(wantToken)) == 1
}

// IsValidLogin validates a lowercase GitHub/Git username.
func IsValidLogin(login string) bool {
	return validLoginRe.MatchString(login)
}

// IsValidRepo validates an owner/repo identifier against path traversal.
func IsValidRepo(fullRepo string) bool {
	if !validRepoRe.MatchString(fullRepo) {
		return false
	}
	return !strings.Contains(fullRepo, "..")
}

// IsManagedRepo reports whether fullRepo is allowed by the managed allowlist.
func IsManagedRepo(managed []string, fullRepo string) bool {
	if len(managed) == 0 {
		return true
	}
	for _, r := range managed {
		if strings.EqualFold(strings.TrimSpace(r), fullRepo) {
			return true
		}
	}
	return false
}

// ExtractVMXActorLabel extracts <actor> from a "vmx-<actor>" runner label.
func ExtractVMXActorLabel(labels []string) string {
	for _, l := range labels {
		low := strings.ToLower(strings.TrimSpace(l))
		if strings.HasPrefix(low, "vmx-") && len(low) > 4 {
			return strings.TrimPrefix(low, "vmx-")
		}
	}
	return ""
}
