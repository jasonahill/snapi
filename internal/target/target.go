package target

import (
	"fmt"
	"github.com/authenticity-labs/snapi/internal/namespaces"
	"github.com/authenticity-labs/snapi/internal/providers"
	"strings"
)

type Target struct {
	Original  string
	Namespace string
	Resource  string
	Provider  string
}

func Parse(value string) (Target, error) {
	parts := strings.SplitN(value, ":", 2)
	if len(parts) != 2 {
		return Target{}, fmt.Errorf("invalid target %q: expected provider:instance", value)
	}
	ns := strings.ToLower(strings.TrimSpace(parts[0]))
	resource := strings.TrimSpace(parts[1])
	if ns == "" || resource == "" {
		return Target{}, fmt.Errorf("invalid target %q", value)
	}
	if providers.IsProvider(ns) {
		provider, _ := providers.Normalize(ns)
		return Target{Original: value, Namespace: provider, Resource: resource, Provider: provider}, nil
	}
	if namespaces.IsCapability(ns) {
		return Target{Original: value, Namespace: ns, Resource: resource}, nil
	}
	return Target{}, fmt.Errorf("unsupported namespace %q", ns)
}
