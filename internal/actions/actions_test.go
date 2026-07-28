package actions

import "testing"

func TestComputeInstanceActions(t *testing.T) {
	actual := ForKind("compute.instance")
	expected := []string{Connect, Describe, Status, Diagnostics, Start, Stop, Restart}
	if len(actual) != len(expected) {
		t.Fatalf("unexpected compute.instance actions: %#v", actual)
	}
	for index := range expected {
		if actual[index] != expected[index] {
			t.Fatalf("unexpected compute.instance actions: %#v", actual)
		}
	}
	if DefaultForKind("compute.instance") != Connect {
		t.Fatalf("unexpected compute.instance default action")
	}
}

func TestComputeGroupActions(t *testing.T) {
	actual := ForKind("compute.group")
	expected := []string{Describe, Logs}
	if len(actual) != len(expected) {
		t.Fatalf("unexpected compute.group actions: %#v", actual)
	}
	for index := range expected {
		if actual[index] != expected[index] {
			t.Fatalf("unexpected compute.group actions: %#v", actual)
		}
	}
	if DefaultForKind("compute.group") != Describe {
		t.Fatalf("unexpected compute.group default action")
	}
}

func TestForKindReturnsCopy(t *testing.T) {
	actions := ForKind("compute.instance")
	actions[0] = "mutated"

	next := ForKind("compute.instance")
	if next[0] != Connect {
		t.Fatalf("action set was mutated: %#v", next)
	}
}
