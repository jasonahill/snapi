package systemd

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/authenticity-labs/snapi/internal/cloudflared"
)

func TestCloudflareTunnelUnitUsesTokenFileWithoutTokenEnvironment(t *testing.T) {
	tokenFile := filepath.Join(t.TempDir(), "sand-lot.token")
	spec, err := cloudflared.Spec("sand-lot", "/usr/local/bin/cloudflared", tokenFile)
	if err != nil {
		t.Fatal(err)
	}
	data, err := Unit(spec, "")
	if err != nil {
		t.Fatal(err)
	}
	content := string(data)
	if !strings.Contains(content, "Description=snapi cloudflare:tunnel sand-lot") {
		t.Fatalf("unit has wrong reference:\n%s", content)
	}
	if !strings.Contains(content, "ExecStart=/usr/local/bin/cloudflared tunnel run --token-file "+tokenFile) {
		t.Fatalf("unit has wrong command:\n%s", content)
	}
	if strings.Contains(content, "TUNNEL_TOKEN") || strings.Contains(content, "SERVER_NAME") {
		t.Fatalf("unit contains secret or server identity environment:\n%s", content)
	}
}
