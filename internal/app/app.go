package app

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"strings"

	"github.com/authenticity-labs/snapi/internal/completion"
	"github.com/authenticity-labs/snapi/internal/discovery"
	"github.com/authenticity-labs/snapi/internal/launcher"
	"github.com/authenticity-labs/snapi/internal/proxy"
	"github.com/authenticity-labs/snapi/internal/target"
)

func Run(ctx context.Context, args []string, stdin io.Reader, stdout, stderr io.Writer) error {
	if len(args) == 0 {
		return fmt.Errorf("usage: snapi <provider>:<resource> [action] [--flavor <flavor>]")
	}

	if args[0] != "_transport" && args[0] != "_complete" {
		if err := completion.EnsureInstalled(); err != nil {
			fmt.Fprintln(stderr, "snapi: autocomplete installation warning:", err)
		}
	}

	switch args[0] {
	case "_transport":
		return proxy.Run(ctx, args[1:], stdin, stdout, stderr)
	case "_complete":
		values, err := completion.Candidates(ctx, args[1:])
		if err != nil {
			return err
		}
		for _, value := range values {
			fmt.Fprintln(stdout, value)
		}
		return nil
	case "completion":
		if len(args) != 2 {
			return fmt.Errorf("usage: snapi completion <zsh|bash>")
		}
		switch args[1] {
		case "zsh":
			fmt.Fprint(stdout, completion.Zsh())
		case "bash":
			fmt.Fprint(stdout, completion.Bash())
		default:
			return fmt.Errorf("unsupported shell %q", args[1])
		}
		return nil
	case "discover":
		state, err := discovery.All(ctx, true)
		if err != nil {
			return err
		}
		enc := json.NewEncoder(stdout)
		enc.SetIndent("", "  ")
		return enc.Encode(state)
	}

	t, err := target.Parse(args[0])
	if err != nil {
		return err
	}
	action, flavor := "", ""
	for i := 1; i < len(args); i++ {
		switch args[i] {
		case "--flavor":
			i++
			if i >= len(args) {
				return fmt.Errorf("--flavor requires a value")
			}
			flavor = args[i]
		default:
			if strings.HasPrefix(args[i], "-") {
				return fmt.Errorf("unknown parameter %q", args[i])
			}
			if action != "" {
				return fmt.Errorf("unexpected argument %q", args[i])
			}
			action = args[i]
		}
	}

	object, err := discovery.Find(ctx, t.Provider, t.Resource)
	if err != nil {
		return err
	}
	if action == "" {
		action = object.DefaultAction
	}
	if action != "connect" {
		return fmt.Errorf("action %q is not implemented", action)
	}
	return launcher.Connect(ctx, object, args[0], flavor, stdin, stdout, stderr)
}
