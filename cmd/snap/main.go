package main

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"strconv"
	"syscall"

	"github.com/authenticity-labs/snap/internal/provider/amazon"
	"github.com/authenticity-labs/snap/internal/sshconfig"
	"github.com/authenticity-labs/snap/internal/target"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "snap:", err)
		os.Exit(1)
	}
}

func run() error {
	if len(os.Args) != 4 {
		return fmt.Errorf("usage: snap <provider:resource> <port> <user>")
	}

	rawTarget := os.Args[1]

	t, err := target.Parse(rawTarget)
	if err != nil {
		return err
	}

	port, err := strconv.ParseUint(os.Args[2], 10, 16)
	if err != nil || port == 0 {
		return fmt.Errorf("invalid port %q", os.Args[2])
	}

	user := os.Args[3]
	if user == "" {
		return fmt.Errorf("SSH user cannot be empty")
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	identity, cleanup, err := sshconfig.ResolveIdentity(ctx, rawTarget)
	if err != nil {
		return err
	}
	defer cleanup()

	switch t.Provider {
	case "amazon":
		return amazon.Proxy(ctx, amazon.Request{
			Resource:      t.Resource,
			Port:          uint16(port),
			User:          user,
			PublicKeyPath: identity.PublicKeyPath,
			Stdin:         os.Stdin,
			Stdout:        os.Stdout,
			Stderr:        os.Stderr,
		})
	case "google":
		return fmt.Errorf("google SSH proxy is not implemented")
	case "cloudflare":
		return fmt.Errorf("cloudflare SSH proxy is not implemented")
	default:
		return fmt.Errorf("unsupported provider %q", t.Provider)
	}
}
