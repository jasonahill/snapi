package reference

import "testing"

func TestLocalReferenceRoundTrip(t *testing.T) {
	ref, err := NewLocalReference("Heir-Fair", "SAND", "APP", 1)
	if err != nil {
		t.Fatal(err)
	}
	if got, want := ref.String(), "local:heir-fair.sand.app-01"; got != want {
		t.Fatalf("String() = %q, want %q", got, want)
	}
	parsed, err := ParseLocalReference(ref.String())
	if err != nil {
		t.Fatal(err)
	}
	if parsed != ref {
		t.Fatalf("ParseLocalReference() = %#v, want %#v", parsed, ref)
	}
}

func TestLocalReferencePreservesLargeInstance(t *testing.T) {
	ref, err := NewLocalReference("identity", "prod", "worker", 123)
	if err != nil {
		t.Fatal(err)
	}
	if got, want := ref.String(), "local:identity.prod.worker-123"; got != want {
		t.Fatalf("String() = %q, want %q", got, want)
	}
}

func TestLocalReferenceRejectsInvalidValues(t *testing.T) {
	values := []string{
		"heir-fair.sand.app-01",
		"local:heir.fair.sand.app-01",
		"local:heir_fair.sand.app-01",
		"local:heir--fair.sand.app-01",
		"local:heir-fair.sand.app-00",
		"local:heir-fair.sand.app-one",
	}
	for _, value := range values {
		if _, err := ParseLocalReference(value); err == nil {
			t.Errorf("ParseLocalReference(%q) unexpectedly succeeded", value)
		}
	}
}

func TestLocalBuildReferenceRoundTrip(t *testing.T) {
	ref, err := ParseLocalBuildReference("LOCAL:Heir-Fair.SAND.APP")
	if err != nil {
		t.Fatal(err)
	}
	if got, want := ref.String(), "local:heir-fair.sand.app"; got != want {
		t.Fatalf("String() = %q, want %q", got, want)
	}
	database, err := ParseLocalBuildReference("local:heir-fair.sand.db")
	if err != nil {
		t.Fatal(err)
	}
	if database.Type != "db" {
		t.Fatalf("database type = %q", database.Type)
	}
}

func TestLocalBuildReferenceRejectsInstance(t *testing.T) {
	if _, err := ParseLocalBuildReference("local:heir-fair.sand.app-01"); err == nil {
		t.Fatal("instance-specific build reference unexpectedly succeeded")
	}
}
