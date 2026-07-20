package proxy

import (
	"context"
	"fmt"
	"io"
	"strconv"

	"github.com/authenticity-labs/snapi/internal/discovery"
	"github.com/authenticity-labs/snapi/internal/provider/amazon"
	"github.com/authenticity-labs/snapi/internal/sshconfig"
	"github.com/authenticity-labs/snapi/internal/target"
)

func Run(ctx context.Context, args []string, stdin io.Reader, stdout, stderr io.Writer) error {
	if len(args) < 2 {
		return fmt.Errorf("internal transport invocation is incomplete")
	}
	rawTarget := args[0]
	if args[1] != "connect" {
		return fmt.Errorf("internal action %q is not implemented", args[1])
	}
	flavor, port, user, err := parse(args[2:])
	if err != nil {
		return err
	}
	if flavor == "" {
		flavor = "eice"
	}
	if flavor != "eice" {
		return fmt.Errorf("transport flavor %q is not implemented", flavor)
	}

	t, err := target.Parse(rawTarget)
	if err != nil {
		return err
	}
	object, err := discovery.Find(ctx, t.Provider, t.Resource)
	if err != nil {
		return err
	}
	identity, cleanup, err := sshconfig.ResolveIdentity(ctx, rawTarget)
	if err != nil {
		return err
	}
	defer cleanup()

	switch t.Provider {
	case "amazon":
		return amazon.Proxy(ctx, amazon.Request{Resource: object.ID, Port: port, User: user, PublicKeyPath: identity.PublicKeyPath, Stdin: stdin, Stdout: stdout, Stderr: stderr})
	default:
		return fmt.Errorf("provider %q connect transport is not implemented", t.Provider)
	}
}

func parse(args []string) (string, uint16, string, error) {
	var flavor, user string
	var port uint16
	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "--flavor":
			i++
			if i >= len(args) {
				return "", 0, "", fmt.Errorf("--flavor requires a value")
			}
			flavor = args[i]
		case "--port":
			i++
			if i >= len(args) {
				return "", 0, "", fmt.Errorf("--port requires a value")
			}
			v, err := strconv.ParseUint(args[i], 10, 16)
			if err != nil || v == 0 {
				return "", 0, "", fmt.Errorf("invalid port %q", args[i])
			}
			port = uint16(v)
		case "--user":
			i++
			if i >= len(args) {
				return "", 0, "", fmt.Errorf("--user requires a value")
			}
			user = args[i]
		default:
			return "", 0, "", fmt.Errorf("unknown internal parameter %q", args[i])
		}
	}
	if port == 0 || user == "" {
		return "", 0, "", fmt.Errorf("internal transport requires port and user")
	}
	return flavor, port, user, nil
}
