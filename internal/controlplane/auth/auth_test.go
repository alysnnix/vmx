package auth

import "testing"

func TestVerifySignatureAndBearer(t *testing.T) {
	if VerifySignature("", []byte("payload"), "sha256=abc") {
		t.Fatal("VerifySignature must reject empty secret")
	}
	if BearerMatch("tok123", "tok123") {
		t.Fatal("BearerMatch must require Bearer prefix")
	}
	if !BearerMatch("Bearer tok123", "tok123") {
		t.Fatal("BearerMatch should accept valid Bearer token")
	}
}

func TestRepoAndLoginValidation(t *testing.T) {
	if !IsValidRepo("alysnnix/vmx") || IsValidRepo("../../etc") {
		t.Fatal("unexpected IsValidRepo result")
	}
	if !IsManagedRepo([]string{"alysnnix/vmx"}, "ALYSNNIX/vmx") || IsManagedRepo([]string{"alysnnix/vmx"}, "evil/repo") {
		t.Fatal("unexpected IsManagedRepo result")
	}
	if !IsValidLogin("alysnnix") || IsValidLogin("../bad") {
		t.Fatal("unexpected IsValidLogin result")
	}
}
