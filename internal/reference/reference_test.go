package reference

import "testing"

func TestParseCanonicalReferences(t *testing.T) {
	group, err := Parse("amazon:heirfair.prod.app")
	if err != nil {
		t.Fatalf("Parse group: %v", err)
	}
	if group.Provider != "amazon" || group.Application != "heirfair" || group.Environment != "prod" || group.Type != "app" || group.Kind != Type {
		t.Fatalf("bad group reference: %#v", group)
	}

	instance, err := Parse("amazon:heirfair.prod.app-01")
	if err != nil {
		t.Fatalf("Parse instance: %v", err)
	}
	if instance.Type != "app" || instance.Instance != "app-01" || instance.Kind != Instance {
		t.Fatalf("bad instance reference: %#v", instance)
	}
}

func TestParseRejectsUnsupportedEnvironment(t *testing.T) {
	if _, err := Parse("amazon:heirfair.dev.app-01"); err == nil {
		t.Fatalf("expected dev environment to be rejected")
	}
}
