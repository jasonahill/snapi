package namespaces

import (
	"sort"
	"strings"
	"time"

	"github.com/authenticity-labs/snapi/internal/model"
	"github.com/authenticity-labs/snapi/internal/providers"
)

var reserved = []string{"organization", "application", "api", "agent", "architecture", "pipeline"}

func Reserved() []string { return append([]string(nil), reserved...) }

func IsReservedPrefix(value string) bool {
	value = strings.ToLower(strings.TrimSpace(value))
	for _, prefix := range reserved {
		if strings.HasPrefix(value, prefix) {
			return true
		}
	}
	return false
}

func IsCapability(value string) bool {
	value = strings.ToLower(strings.TrimSpace(value))
	for _, item := range reserved {
		if value == item {
			return true
		}
	}
	return false
}

func Graph() model.NamespaceGraph {
	var out []model.Namespace
	for _, name := range reserved {
		out = append(out, model.Namespace{Namespace: name, Type: "capability", Source: "auth-enti-city", Static: true, Available: true})
	}
	for _, provider := range providers.Graph().Providers {
		out = append(out, model.Namespace{Namespace: provider.Provider, Type: "provider", Aliases: provider.Aliases, Available: true})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Namespace < out[j].Namespace })
	return model.NamespaceGraph{GeneratedAt: time.Now().UTC(), Namespaces: out}
}

func CanonicalPrefixes() []string {
	graph := Graph()
	out := make([]string, 0, len(graph.Namespaces))
	for _, item := range graph.Namespaces {
		if item.Available {
			out = append(out, item.Namespace+":")
		}
	}
	sort.Strings(out)
	return out
}
