package snapi

import (
	"context"
	"strings"
	"testing"
)

func TestServerIdentityResolution(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("ENVIRONMENT", "sand")
	t.Setenv("SERVER_INSTANCE", "01")
	t.Setenv("SNAPI_NO_REGISTER_PROMPT", "1")
	server := NewServer(ServerName("heir-fair"), ServerType("app"))
	if err := server.Initialize(context.Background()); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = server.Close() })
	identity := server.Identity()
	if got, want := identity.Reference(), "local:heir-fair.sand.app-01"; got != want {
		t.Fatalf("Reference() = %q, want %q", got, want)
	}
}

func TestEnvironmentOverridesCodeIdentity(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("SERVER_NAME", "Identity")
	t.Setenv("SERVER_TYPE", "Worker")
	t.Setenv("ENVIRONMENT", "TEST")
	t.Setenv("SERVER_INSTANCE", "02")
	t.Setenv("SNAPI_NO_REGISTER_PROMPT", "1")
	server := NewServer(ServerName("heir-fair"), ServerType("app"))
	if err := server.Initialize(context.Background()); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = server.Close() })
	if got, want := server.Identity().Reference(), "local:identity.test.worker-02"; got != want {
		t.Fatalf("Reference() = %q, want %q", got, want)
	}
}

func TestServerRequiresRuntimeIdentity(t *testing.T) {
	t.Setenv("ENVIRONMENT", "")
	t.Setenv("SERVER_INSTANCE", "")
	server := NewServer(ServerName("heir-fair"), ServerType("app"))
	err := server.Initialize(context.Background())
	if err == nil || !strings.Contains(err.Error(), "ENVIRONMENT") || !strings.Contains(err.Error(), "SERVER_INSTANCE") {
		t.Fatalf("Initialize() error = %v", err)
	}
}
