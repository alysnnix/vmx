package main

import "testing"

func TestEnvOr(t *testing.T) {
	t.Setenv("VMX_TEST_ENVOR", "custom")
	if got := envOr("VMX_TEST_ENVOR", "default"); got != "custom" {
		t.Fatalf("envOr set = %q", got)
	}
	t.Setenv("VMX_TEST_ENVOR", "")
	if got := envOr("VMX_TEST_ENVOR", "default"); got != "default" {
		t.Fatalf("envOr fallback = %q", got)
	}
}
