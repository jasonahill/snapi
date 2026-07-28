package app

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeIdentityEnv(t *testing.T, path, content string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestLoadIdentityUsesBaseLocalEnvironmentHierarchy(t *testing.T) {
	directory := t.TempDir()
	writeIdentityEnv(t, filepath.Join(directory, ".env"), "SERVER_NAME=heir-fair\nSERVER_TYPE=app\nENVIRONMENT=sand\nSERVER_INSTANCE=01\n")
	writeIdentityEnv(t, filepath.Join(directory, ".env.local"), "SERVER_NAME=heir-fair-local\nSERVER_INSTANCE=02\n")
	writeIdentityEnv(t, filepath.Join(directory, ".env.sand"), "SERVER_TYPE=worker\nSERVER_INSTANCE=03\n")

	identity, err := loadIdentity(directory, "")
	if err != nil {
		t.Fatal(err)
	}
	if identity.name != "heir-fair-local" || identity.serverType != "worker" || identity.environment != "sand" || identity.instance != 3 {
		t.Fatalf("identity = %#v", identity)
	}
}

func TestLoadIdentityLocalLayerSelectsEnvironmentOverlay(t *testing.T) {
	directory := t.TempDir()
	writeIdentityEnv(t, filepath.Join(directory, ".env"), "SERVER_NAME=heir-fair\nSERVER_TYPE=app\nENVIRONMENT=sand\n")
	writeIdentityEnv(t, filepath.Join(directory, ".env.local"), "ENVIRONMENT=test\n")
	writeIdentityEnv(t, filepath.Join(directory, ".env.sand"), "SERVER_TYPE=wrong\n")
	writeIdentityEnv(t, filepath.Join(directory, ".env.test"), "SERVER_TYPE=worker\n")

	identity, err := loadIdentity(directory, "")
	if err != nil {
		t.Fatal(err)
	}
	if identity.environment != "test" || identity.serverType != "worker" {
		t.Fatalf("identity = %#v", identity)
	}
}

func TestLoadIdentityExplicitBaseStillUsesSiblingLayers(t *testing.T) {
	directory := t.TempDir()
	base := filepath.Join(directory, "identity.env")
	writeIdentityEnv(t, base, "SERVER_NAME=heir-fair\nSERVER_TYPE=app\nENVIRONMENT=sand\n")
	writeIdentityEnv(t, filepath.Join(directory, ".env.local"), "SERVER_INSTANCE=04\n")
	writeIdentityEnv(t, filepath.Join(directory, ".env.sand"), "SERVER_TYPE=worker\n")

	identity, err := loadIdentity("", base)
	if err != nil {
		t.Fatal(err)
	}
	if identity.serverType != "worker" || identity.instance != 4 {
		t.Fatalf("identity = %#v", identity)
	}
}

func TestLoadIdentityEnvironmentOverlayCannotRetargetHierarchy(t *testing.T) {
	directory := t.TempDir()
	writeIdentityEnv(t, filepath.Join(directory, ".env"), "SERVER_NAME=heir-fair\nSERVER_TYPE=app\nENVIRONMENT=sand\n")
	writeIdentityEnv(t, filepath.Join(directory, ".env.sand"), "ENVIRONMENT=prod\n")

	_, err := loadIdentity(directory, "")
	if err == nil || !strings.Contains(err.Error(), "cannot change ENVIRONMENT") {
		t.Fatalf("loadIdentity() error = %v", err)
	}
}

func TestRegistrationWorkingDirectoryUsesExplicitEnvironmentDirectory(t *testing.T) {
	if got, want := registrationWorkingDirectory("/opt/snapi/bin/api", "/srv/authenticity/.env"), "/srv/authenticity"; got != want {
		t.Fatalf("registrationWorkingDirectory() = %q, want %q", got, want)
	}
	if got, want := registrationWorkingDirectory("/opt/snapi/bin/api", ""), "/opt/snapi/bin"; got != want {
		t.Fatalf("registrationWorkingDirectory() without --env = %q, want %q", got, want)
	}
}
