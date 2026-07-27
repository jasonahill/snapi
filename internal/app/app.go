package app

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"runtime"
	"strings"
	"time"

	"github.com/authenticity-labs/snapi/internal/buildscript"
	"github.com/authenticity-labs/snapi/internal/completion"
	"github.com/authenticity-labs/snapi/internal/discovery"
	"github.com/authenticity-labs/snapi/internal/launcher"
	"github.com/authenticity-labs/snapi/internal/local"
	"github.com/authenticity-labs/snapi/internal/platformauth"
	"github.com/authenticity-labs/snapi/internal/proxy"
	"github.com/authenticity-labs/snapi/internal/reference"
	"github.com/authenticity-labs/snapi/internal/registration"
	"github.com/authenticity-labs/snapi/internal/runtimecheck"
	"github.com/authenticity-labs/snapi/internal/target"
)

func Run(ctx context.Context, args []string, stdin io.Reader, stdout, stderr io.Writer) error {
	if len(args) == 0 {
		return fmt.Errorf("usage: snapi <logon|organizations|logoff> [--registry <url>] | snapi <provider>:<resource> [action] [--flavor <flavor>] | snapi local register <runtime> [--env <file>] | snapi local:<server>.<environment>.<type>-<instance> <action> | snapi local:<server>.<environment>.<type> build [--target <name>] [--path <absolute-script>]")
	}

	if args[0] != "_transport" && args[0] != "_complete" {
		if err := completion.EnsureInstalled(); err != nil {
			fmt.Fprintln(stderr, "snapi: autocomplete installation warning:", err)
		}
	}

	switch args[0] {
	case "logon", "organizations", "logoff", "logout":
		return runPlatform(ctx, args, stdout)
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

	// `local register` is a bare verb; `local:<ref> <action>` addresses an
	// existing registration.
	if strings.ToLower(args[0]) == "local" {
		if len(args) >= 2 && args[1] == "register" {
			return runLocalRegister(ctx, args, stdout)
		}
		return fmt.Errorf("usage: snapi local register <absolute-path-to-runtime> [--env <file>]")
	}
	if strings.HasPrefix(strings.ToLower(args[0]), "local:") {
		return runLocal(ctx, args, stdin, stdout, stderr)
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

const defaultRegistry = "https://auth.enti.city"

func runPlatform(ctx context.Context, args []string, stdout io.Writer) error {
	registry := strings.TrimSpace(os.Getenv("SNAPI_REGISTRY"))
	if registry == "" {
		registry = defaultRegistry
	}
	for i := 1; i < len(args); i++ {
		if args[i] != "--registry" || i+1 >= len(args) {
			return fmt.Errorf("usage: snapi %s [--registry <https-url>]", args[0])
		}
		i++
		registry = strings.TrimRight(strings.TrimSpace(args[i]), "/")
	}
	store, err := platformauth.DefaultStore()
	if err != nil {
		return err
	}
	switch args[0] {
	case "logon":
		logonCtx, cancel := context.WithTimeout(ctx, 6*time.Minute)
		defer cancel()
		credentials, err := platformauth.Logon(logonCtx, registry, store, platformauth.OpenBrowser)
		if err != nil {
			return err
		}
		fmt.Fprintf(stdout, "Logged on to %s.\n", credentials.Registry)
		return nil
	case "organizations":
		payload, err := platformauth.Organizations(ctx, registry, store)
		if err != nil {
			return err
		}
		var formatted any
		if err := json.Unmarshal(payload, &formatted); err != nil {
			return err
		}
		encoder := json.NewEncoder(stdout)
		encoder.SetIndent("", "  ")
		return encoder.Encode(formatted)
	case "logoff", "logout":
		if err := platformauth.Logout(ctx, registry, store); err != nil {
			return err
		}
		fmt.Fprintf(stdout, "Logged out of %s.\n", registry)
		return nil
	default:
		return fmt.Errorf("unknown platform command %q", args[0])
	}
}

func runLocal(ctx context.Context, args []string, stdin io.Reader, stdout, stderr io.Writer) error {
	if len(args) >= 2 && args[1] == "build" {
		return runLocalBuild(ctx, args, stdin, stdout, stderr)
	}
	// `snapi local register <runtime>` -- the reference is derived from the
	// runtime's environment file, so it is not supplied on the command line.
	if len(args) >= 2 && args[0] == "local" && args[1] == "register" {
		return runLocalRegister(ctx, args, stdout)
	}
	ref, err := reference.ParseLocalReference(args[0])
	if err != nil {
		return err
	}
	if len(args) < 2 {
		return fmt.Errorf("usage: snapi %s <start|stop|restart|status|logs|unregister>", ref)
	}
	store, err := registration.DefaultStore()
	if err != nil {
		return err
	}
	record, err := store.Load(ref)
	if err != nil {
		return err
	}
	provider, kind, err := localProvider(store.Root)
	if err != nil {
		return err
	}
	// A registration written on one platform cannot be operated by another's
	// tooling; say so rather than issuing a command that will fail obscurely.
	if record.Provider.Kind != kind {
		return fmt.Errorf("%s was registered with %s and cannot be managed by %s on %s",
			record.Reference, record.Provider.Kind, kind, runtime.GOOS)
	}
	action := args[1]
	switch action {
	case "start":
		if len(args) != 2 {
			return fmt.Errorf("usage: snapi %s start", ref)
		}
		if err := provider.Start(ctx, record); err != nil {
			return err
		}
		return writeStatus(ctx, stdout, provider, record)
	case "stop":
		if len(args) != 2 {
			return fmt.Errorf("usage: snapi %s stop", ref)
		}
		if err := provider.Stop(ctx, record); err != nil {
			return err
		}
		return writeStatus(ctx, stdout, provider, record)
	case "restart":
		if len(args) != 2 {
			return fmt.Errorf("usage: snapi %s restart", ref)
		}
		if err := provider.Restart(ctx, record); err != nil {
			return err
		}
		return writeStatus(ctx, stdout, provider, record)
	case "status":
		if len(args) != 2 {
			return fmt.Errorf("usage: snapi %s status", ref)
		}
		return writeStatus(ctx, stdout, provider, record)
	case "logs":
		follow := false
		if len(args) == 3 && args[2] == "--follow" {
			follow = true
		} else if len(args) != 2 {
			return fmt.Errorf("usage: snapi %s logs [--follow]", ref)
		}
		return provider.Logs(ctx, record, local.LogOptions{Follow: follow, Output: stdout})
	case "unregister":
		if len(args) != 2 {
			return fmt.Errorf("usage: snapi %s unregister", ref)
		}
		if err := provider.Unregister(ctx, record); err != nil {
			return err
		}
		if err := store.Remove(ref); err != nil {
			return err
		}
		return json.NewEncoder(stdout).Encode(local.Status{Registered: false, Label: record.Provider.Label, Reference: record.Reference})
	default:
		return fmt.Errorf("local action %q is not implemented", action)
	}
}

func runLocalBuild(ctx context.Context, args []string, stdin io.Reader, stdout, stderr io.Writer) error {
	ref, err := reference.ParseLocalBuildReference(args[0])
	if err != nil {
		return err
	}
	target := "default"
	var suppliedPath string
	pathProvided, targetProvided := false, false
	for i := 2; i < len(args); i++ {
		switch args[i] {
		case "--path":
			if pathProvided || i+1 >= len(args) {
				return localBuildUsage(ref)
			}
			i++
			pathProvided = true
			suppliedPath = strings.TrimSpace(args[i])
		case "--target":
			if targetProvided || i+1 >= len(args) {
				return localBuildUsage(ref)
			}
			i++
			targetProvided = true
			target = strings.TrimSpace(args[i])
			if target == "" {
				return fmt.Errorf("build target cannot be empty")
			}
		default:
			return localBuildUsage(ref)
		}
	}
	target, err = buildscript.NormalizeTarget(target)
	if err != nil {
		return err
	}
	root, err := registration.DefaultRoot()
	if err != nil {
		return err
	}
	store := buildscript.Store{Root: root}
	var record buildscript.Record
	if pathProvided {
		record, err = store.Save(ref, target, suppliedPath)
		if err != nil {
			return err
		}
	} else {
		record, err = store.Load(ref, target)
		if err != nil && !errors.Is(err, buildscript.ErrNotConfigured) {
			return err
		}
		if errors.Is(err, buildscript.ErrNotConfigured) {
			file, interactive := stdin.(*os.File)
			if !interactive || !runtimecheck.IsInteractive(file) {
				return fmt.Errorf("%w; configure it with: snapi %s build --target %s --path /absolute/path/to/build-script", err, ref, target)
			}
			fmt.Fprintf(stderr, "Build script path for %s target %s (absolute path): ", ref, target)
			path, readErr := bufio.NewReader(stdin).ReadString('\n')
			if readErr != nil && strings.TrimSpace(path) == "" {
				return readErr
			}
			record, err = store.Save(ref, target, strings.TrimSpace(path))
			if err != nil {
				return err
			}
		}
	}
	return (buildscript.ExecRunner{}).Run(ctx, record, stdin, stdout, stderr)
}

func localBuildUsage(ref reference.LocalBuildReference) error {
	return fmt.Errorf("usage: snapi %s build [--target <lower-dash-name>] [--path /absolute/path/to/build-script]", ref)
}

func writeStatus(ctx context.Context, output io.Writer, provider local.Provider, record registration.Record) error {
	status, err := provider.Status(ctx, record)
	if err != nil {
		return err
	}
	encoder := json.NewEncoder(output)
	encoder.SetIndent("", "  ")
	return encoder.Encode(status)
}
