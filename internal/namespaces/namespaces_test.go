package namespaces

import "testing"

func TestReservedPrefixes(t *testing.T) {
	for _, v := range []string{"organizationx", "applicationhub", "api-cloud", "agentbox", "architecture-tools", "pipelineworks"} {
		if !IsReservedPrefix(v) {
			t.Fatalf("expected %q reserved", v)
		}
	}
	for _, v := range []string{"amazon", "google", "cloudflare", "azure"} {
		if IsReservedPrefix(v) {
			t.Fatalf("did not expect %q reserved", v)
		}
	}
}
