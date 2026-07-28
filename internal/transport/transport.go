package transport

import (
	"context"
	"fmt"
	"io"
	"strconv"

	"github.com/authenticity-labs/snapi/internal/actions"
	"github.com/authenticity-labs/snapi/internal/discovery"
	"github.com/authenticity-labs/snapi/internal/provider/amazon"
	"github.com/authenticity-labs/snapi/internal/sshconfig"
	"github.com/authenticity-labs/snapi/internal/target"
)

func Run(
	ctx context.Context,
	args []string,
	stdin io.Reader,
	stdout io.Writer,
	stderr io.Writer,
) error {
	if len(args) < 2 {
		return fmt.Errorf("internal transport invocation is incomplete")
	}

	rawTarget := args[0]
	action := args[1]
	if action != actions.Connect {
		return fmt.Errorf("internal action %q is not implemented", action)
	}

	flavor, port, user, err := parseArguments(args[2:])
	if err != nil {
		return err
	}
	if flavor == "" {
		flavor = "eice"
	}

	targetValue, err := target.Parse(rawTarget)
	if err != nil {
		return err
	}

	object, err := discovery.Find(ctx, targetValue.Namespace, targetValue.Resource)
	if err != nil {
		return err
	}

	identity, cleanup, err := sshconfig.ResolveIdentity(ctx, rawTarget)
	if err != nil {
		return err
	}
	defer cleanup()

	if targetValue.Provider == "amazon" && flavor == "eice" {
		return amazon.Connect(
			ctx,
			object,
			user,
			identity.PublicKeyPath,
			port,
			stdin,
			stdout,
			stderr,
		)
	}

	return fmt.Errorf(
		"connect transport is not implemented for provider %q and flavor %q",
		targetValue.Provider,
		flavor,
	)
}

func parseArguments(args []string) (string, uint16, string, error) {
	var flavor string
	var user string
	var port uint16

	for index := 0; index < len(args); index++ {
		switch args[index] {
		case "--flavor":
			index++
			if index >= len(args) {
				return "", 0, "", fmt.Errorf("--flavor requires a value")
			}
			flavor = args[index]

		case "--port":
			index++
			if index >= len(args) {
				return "", 0, "", fmt.Errorf("--port requires a value")
			}
			value, err := strconv.ParseUint(args[index], 10, 16)
			if err != nil || value == 0 {
				return "", 0, "", fmt.Errorf("invalid port %q", args[index])
			}
			port = uint16(value)

		case "--user":
			index++
			if index >= len(args) {
				return "", 0, "", fmt.Errorf("--user requires a value")
			}
			user = args[index]

		default:
			return "", 0, "", fmt.Errorf("unknown internal transport argument %q", args[index])
		}
	}

	if port == 0 {
		return "", 0, "", fmt.Errorf("internal transport port is required")
	}
	if user == "" {
		return "", 0, "", fmt.Errorf("internal transport user is required")
	}

	return flavor, port, user, nil
}
