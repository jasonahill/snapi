package schtasks

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/authenticity-labs/snapi/internal/cloudflared"
)

func TestCloudflareTunnelDefinitionUsesTokenFileWithoutTokenEnvironment(t *testing.T) {
	tokenFile := filepath.Join(t.TempDir(), "sand-lot.token")
	spec, err := cloudflared.Spec("sand-lot", `C:\Program Files\cloudflared.exe`, tokenFile)
	if err != nil {
		t.Fatal(err)
	}
	data, err := Definition(spec, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	content := string(data)
	for _, expected := range []string{"tunnel", "run", "--token-file", tokenFile} {
		if !strings.Contains(content, expected) {
			t.Fatalf("task definition does not contain %q:\n%s", expected, content)
		}
	}
	if strings.Contains(content, "TUNNEL_TOKEN") || strings.Contains(content, "SERVER_NAME") {
		t.Fatalf("task contains secret or server identity environment:\n%s", content)
	}
}
