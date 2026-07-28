package providers

import (
	"testing"

	"github.com/authenticity-labs/snapi/internal/model"
)

func TestNormalizeAcceptsAliases(t *testing.T) {
	tests := map[string]string{
		"amazon":     "amazon",
		"aws":        "amazon",
		"google":     "google",
		"gcp":        "google",
		"cloudflare": "cloudflare",
		"cf":         "cloudflare",
	}
	for input, expected := range tests {
		actual, err := Normalize(input)
		if err != nil {
			t.Fatalf("Normalize(%q): %v", input, err)
		}
		if actual != expected {
			t.Fatalf("Normalize(%q)=%q expected %q", input, actual, expected)
		}
	}
}

func TestValidateRejectsReservedProviderPrefixes(t *testing.T) {
	tests := []model.ProviderGraph{
		{Providers: []model.Provider{{Provider: "applicationhub"}}},
		{Providers: []model.Provider{{Provider: "good", Aliases: []string{"api-gateway"}}}},
	}
	for _, graph := range tests {
		if err := Validate(graph); err == nil {
			t.Fatalf("expected reserved prefix validation error for %#v", graph)
		}
	}
}

func TestValidateRejectsProviderAliasConflicts(t *testing.T) {
	graph := model.ProviderGraph{Providers: []model.Provider{
		{Provider: "amazon", Aliases: []string{"aws"}},
		{Provider: "other", Aliases: []string{"aws"}},
	}}
	if err := Validate(graph); err == nil {
		t.Fatalf("expected alias conflict validation error")
	}
}
