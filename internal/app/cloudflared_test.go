package app

import (
	"context"
	"io"
	"strings"
	"testing"

	"github.com/authenticity-labs/snapi/internal/cloudflared"
)

func TestTunnelTokenPromptRequiresInteractiveTerminal(t *testing.T) {
	_, _, err := tunnelTokenSource(true, "", strings.NewReader("stdin-token"), io.Discard)
	if err == nil || !strings.Contains(err.Error(), "interactive terminal") {
		t.Fatalf("token source error = %v", err)
	}
}

func TestTunnelTokenSourceUsesStandardInputForAutomation(t *testing.T) {
	t.Setenv("TUNNEL_TOKEN", "")
	source, closeSource, err := tunnelTokenSource(false, "", strings.NewReader("stdin-token"), io.Discard)
	if err != nil {
		t.Fatal(err)
	}
	if closeSource != nil {
		t.Fatal("standard input unexpectedly returned a closer")
	}
	value, err := io.ReadAll(source)
	if err != nil {
		t.Fatal(err)
	}
	if string(value) != "stdin-token" {
		t.Fatalf("token source = %q", value)
	}
}

func TestRegisterRejectsTokenPromptAndTokenFileTogether(t *testing.T) {
	err := registerCloudflaredService(
		context.Background(),
		[]string{
			"cloudflare:sand-lot.tunnel",
			"register",
			"--token-prompt",
			"--token-file", "/tmp/token",
		},
		"sand-lot",
		cloudflared.Store{},
		nil,
		"launchd",
		strings.NewReader(""),
		io.Discard,
		io.Discard,
	)
	if err == nil || !strings.Contains(err.Error(), "usage:") {
		t.Fatalf("register error = %v", err)
	}
}
