package target

import "testing"

func TestTargets(t *testing.T) {
	for _, input := range []string{"amazon:auth-01", "aws:auth-01", "application:auth-enti-city", "pipeline:prod-release"} {
		if _, err := Parse(input); err != nil {
			t.Fatalf("Parse(%q): %v", input, err)
		}
	}
	if got, _ := Parse("aws:auth-01"); got.Namespace != "amazon" || got.Provider != "amazon" {
		t.Fatalf("bad alias normalization: %#v", got)
	}
}
