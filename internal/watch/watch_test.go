package watch

import (
	"reflect"
	"testing"
)

func TestMergeOnline(t *testing.T) {
	got := mergeOnline([]string{"guilherme"}, "alysnnix", true)
	want := []string{"alysnnix", "guilherme"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("add: got %v, want %v", got, want)
	}

	got = mergeOnline(got, "alysnnix", false)
	want = []string{"guilherme"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("remove: got %v, want %v", got, want)
	}
}

func TestRunMatchesActor(t *testing.T) {
	var r ghRun
	r.Actor.Login = "alysnnix"
	r.TriggeringActor.Login = "alysnnix"
	if !runMatchesActor(r, "alysnnix") {
		t.Fatal("expected matching actor to be allowed")
	}

	r.TriggeringActor.Login = "guilherme"
	if runMatchesActor(r, "alysnnix") {
		t.Fatal("expected mismatched triggering_actor to be rejected")
	}
}

func TestHasLabel(t *testing.T) {
	if !hasLabel([]string{"self-hosted", "vmx-alysnnix"}, "vmx-alysnnix") {
		t.Fatal("expected label match")
	}
	if hasLabel([]string{"ubuntu-latest"}, "vmx-alysnnix") {
		t.Fatal("unexpected label match")
	}
}
