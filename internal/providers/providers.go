package providers

import (
	"fmt"
	"strings"
	"time"

	"github.com/authenticity-labs/snapi/internal/model"
)

var reservedPrefixes = []string{"organization", "application", "api", "agent", "architecture", "pipeline"}

func Graph() model.ProviderGraph {
	graph := model.ProviderGraph{GeneratedAt: time.Now().UTC(), Providers: []model.Provider{
		{Provider: "amazon", Aliases: []string{"aws"}},
		{Provider: "google", Aliases: []string{"gcp"}},
		{Provider: "cloudflare", Aliases: []string{"cf"}},
	}}
	if err := Validate(graph); err != nil {
		panic(err)
	}
	return graph
}

func Normalize(value string) (string, error) {
	value = strings.ToLower(strings.TrimSpace(value))
	for _, p := range Graph().Providers {
		if value == p.Provider {
			return p.Provider, nil
		}
		for _, a := range p.Aliases {
			if value == a {
				return p.Provider, nil
			}
		}
	}
	return "", fmt.Errorf("unsupported provider %q", value)
}
func IsProvider(value string) bool { _, err := Normalize(value); return err == nil }

func Validate(graph model.ProviderGraph) error {
	seen := map[string]string{}
	for _, provider := range graph.Providers {
		name := strings.ToLower(strings.TrimSpace(provider.Provider))
		if name == "" {
			return fmt.Errorf("provider name cannot be empty")
		}
		if hasReservedPrefix(name) {
			return fmt.Errorf("provider %q uses reserved namespace prefix", provider.Provider)
		}
		if previous := seen[name]; previous != "" {
			return fmt.Errorf("provider name %q conflicts with %q", provider.Provider, previous)
		}
		seen[name] = provider.Provider

		for _, alias := range provider.Aliases {
			value := strings.ToLower(strings.TrimSpace(alias))
			if value == "" {
				return fmt.Errorf("provider %q has an empty alias", provider.Provider)
			}
			if hasReservedPrefix(value) {
				return fmt.Errorf("provider alias %q uses reserved namespace prefix", alias)
			}
			if previous := seen[value]; previous != "" {
				return fmt.Errorf("provider alias %q conflicts with %q", alias, previous)
			}
			seen[value] = provider.Provider
		}
	}
	return nil
}

func hasReservedPrefix(value string) bool {
	for _, prefix := range reservedPrefixes {
		if strings.HasPrefix(value, prefix) {
			return true
		}
	}
	return false
}
