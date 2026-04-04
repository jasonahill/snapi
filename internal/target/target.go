package target

import (
	"fmt"
	"strings"
)

type Target struct {
	Provider string
	Resource string
}

func Parse(value string) (Target, error) {
	parts := strings.SplitN(value, ":", 2)
	if len(parts) != 2 {
		return Target{}, fmt.Errorf("invalid target %q: expected provider:resource", value)
	}

	provider := normalizeProvider(strings.TrimSpace(parts[0]))
	resource := strings.TrimSpace(parts[1])

	if provider == "" {
		return Target{}, fmt.Errorf("target provider cannot be empty")
	}
	if resource == "" {
		return Target{}, fmt.Errorf("target resource cannot be empty")
	}

	switch provider {
	case "amazon", "google", "cloudflare":
	default:
		return Target{}, fmt.Errorf("unsupported provider %q", parts[0])
	}

	return Target{
		Provider: provider,
		Resource: resource,
	}, nil
}

func normalizeProvider(value string) string {
	switch strings.ToLower(value) {
	case "aws", "amazon":
		return "amazon"
	case "gcp", "google":
		return "google"
	case "cf", "cloudflare":
		return "cloudflare"
	default:
		return strings.ToLower(value)
	}
}
