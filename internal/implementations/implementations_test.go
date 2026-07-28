package implementations

import (
	"testing"

	"github.com/authenticity-labs/snapi/internal/model"
)

func TestGraphContainsAmazonAndCloudflareImplementations(t *testing.T) {
	graph := Graph()
	assertImplementation(t, graph, "amazon", "compute", "instance", "connect")
	assertImplementation(t, graph, "amazon", "compute", "instance", "status")
	assertImplementation(t, graph, "amazon", "compute", "instance", "logs")
	assertImplementation(t, graph, "amazon", "compute", "instance", "diagnostics")
	assertImplementation(t, graph, "amazon", "dns", "domain", "describe")
	assertImplementation(t, graph, "cloudflare", "application", "application", "deploy")
	assertImplementation(t, graph, "cloudflare", "storage", "object", "list")
	assertImplementation(t, graph, "cloudflare", "storage", "kv", "describe")
	assertImplementation(t, graph, "cloudflare", "data", "database", "query")
	assertImplementation(t, graph, "cloudflare", "dns", "domain", "describe")
}

func assertImplementation(t *testing.T, graph model.ImplementationGraph, provider, entityType, entityClass, action string) {
	t.Helper()
	for _, implementation := range graph.Implementations {
		if implementation.Provider == provider && implementation.EntityType == entityType && implementation.EntityClass == entityClass && implementation.Action == action {
			return
		}
	}
	t.Fatalf("missing implementation %s %s.%s %s in %#v", provider, entityType, entityClass, action, graph.Implementations)
}
