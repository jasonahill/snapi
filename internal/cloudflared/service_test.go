package cloudflared

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/authenticity-labs/snapi/internal/registration"
)

func TestParseReferenceRequiresTunnelSuffix(t *testing.T) {
	name, err := ParseReference("cloudflare:sand-lot.tunnel")
	if err != nil {
		t.Fatal(err)
	}
	if name != "sand-lot" {
		t.Fatalf("name = %q", name)
	}
	for _, value := range []string{"cloudflare:sand-lot", "local:sand-lot.tunnel", "cloudflare:bad_name.tunnel"} {
		if _, err := ParseReference(value); err == nil {
			t.Fatalf("ParseReference(%q) unexpectedly succeeded", value)
		}
	}
}

func TestInstallTokenUsesPrivateStableFile(t *testing.T) {
	store := Store{Root: t.TempDir()}
	path, err := store.InstallToken("sand-lot", strings.NewReader(" secret-token \n"))
	if err != nil {
		t.Fatal(err)
	}
	if path != store.TokenPath("sand-lot") {
		t.Fatalf("token path = %q", path)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != "secret-token\n" {
		t.Fatalf("token contents = %q", data)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Fatalf("token mode = %o", info.Mode().Perm())
	}
}

func TestSpecUsesPublicReferenceAndTokenFile(t *testing.T) {
	tokenFile := filepath.Join(t.TempDir(), "sand-lot.token")
	spec, err := Spec("sand-lot", "/usr/local/bin/cloudflared", tokenFile)
	if err != nil {
		t.Fatal(err)
	}
	if spec.Reference() != "cloudflare:sand-lot.tunnel" {
		t.Fatalf("reference = %q", spec.Reference())
	}
	if spec.ServiceLabel != "snapi.cloudflare.sand-lot.tunnel" {
		t.Fatalf("label = %q", spec.ServiceLabel)
	}
	if got := strings.Join(spec.Arguments, " "); got != "tunnel run --token-file "+tokenFile {
		t.Fatalf("arguments = %q", got)
	}
	if len(spec.Environment) != 0 {
		t.Fatalf("environment = %#v", spec.Environment)
	}
	if spec.Server.Server != "" || spec.Server.Environment != "" || spec.Server.Type != "" || spec.Server.Instance != 0 {
		t.Fatalf("cloud tunnel spec invented a local server identity: %#v", spec.Server)
	}
}

func TestStoreRoundTrip(t *testing.T) {
	store := Store{Root: t.TempDir()}
	spec, _ := Spec("sand-lot", "/usr/local/bin/cloudflared", store.TokenPath("sand-lot"))
	record := Record{
		Reference: spec.Reference(),
		Name:      "sand-lot",
		TokenFile: store.TokenPath("sand-lot"),
		Provider:  registration.Provider{Kind: "launchd", Label: spec.ServiceLabel, Unit: "/tmp/unit"},
	}
	if err := store.Save(record); err != nil {
		t.Fatal(err)
	}
	loaded, err := store.Load("sand-lot")
	if err != nil {
		t.Fatal(err)
	}
	if loaded.Reference != record.Reference || loaded.Provider.Label != spec.ServiceLabel {
		t.Fatalf("loaded = %#v", loaded)
	}
	supervisor, err := loaded.SupervisorRecord()
	if err != nil {
		t.Fatal(err)
	}
	if supervisor.Reference != record.Reference || supervisor.Provider != record.Provider {
		t.Fatalf("supervisor record = %#v", supervisor)
	}
}
