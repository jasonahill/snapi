package runtimecheck

import (
	"testing"

	"github.com/authenticity-labs/snapi/internal/reference"
)

func TestPromptEligibility(t *testing.T) {
	base := PromptState{Interactive: true}
	if !base.Eligible() {
		t.Fatal("interactive unregistered process should be eligible")
	}
	states := []PromptState{
		{Interactive: false},
		{Interactive: true, Registered: true},
		{Interactive: true, UnderLaunchd: true},
		{Interactive: true, CI: true},
		{Interactive: true, Container: true},
		{Interactive: true, Suppressed: true},
		{Interactive: true, Dismissed: true},
	}
	for _, state := range states {
		if state.Eligible() {
			t.Fatalf("state unexpectedly eligible: %#v", state)
		}
	}
}

func TestDismissals(t *testing.T) {
	ref, _ := reference.NewLocalReference("heir-fair", "sand", "app", 1)
	dismissals := Dismissals{Root: t.TempDir()}
	if dismissed, err := dismissals.IsDismissed(ref); err != nil || dismissed {
		t.Fatalf("IsDismissed() = %v, %v", dismissed, err)
	}
	if err := dismissals.Dismiss(ref); err != nil {
		t.Fatal(err)
	}
	if dismissed, err := dismissals.IsDismissed(ref); err != nil || !dismissed {
		t.Fatalf("IsDismissed() = %v, %v", dismissed, err)
	}
	if err := dismissals.Clear(ref); err != nil {
		t.Fatal(err)
	}
}
