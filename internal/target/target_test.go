package target

import "testing"

func TestParseAliases(t *testing.T) {
	tests := []struct {
		input    string
		provider string
		resource string
	}{
		{"aws:auth-01", "amazon", "auth-01"},
		{"amazon:identity", "amazon", "identity"},
		{"gcp:auth-01", "google", "auth-01"},
		{"google:auth-01", "google", "auth-01"},
		{"cf:tunnel", "cloudflare", "tunnel"},
		{"cloudflare:tunnel", "cloudflare", "tunnel"},
	}

	for _, test := range tests {
		got, err := Parse(test.input)
		if err != nil {
			t.Fatalf("Parse(%q): %v", test.input, err)
		}
		if got.Provider != test.provider || got.Resource != test.resource {
			t.Fatalf("Parse(%q) = %#v", test.input, got)
		}
	}
}

func TestParseRejectsInvalidTargets(t *testing.T) {
	for _, input := range []string{"", "auth-01", ":auth-01", "amazon:", "azure:auth-01"} {
		if _, err := Parse(input); err == nil {
			t.Fatalf("Parse(%q) unexpectedly succeeded", input)
		}
	}
}
