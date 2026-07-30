package app

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/authenticity-labs/snapi/internal/cloudflared"
	"github.com/authenticity-labs/snapi/internal/local"
	"github.com/authenticity-labs/snapi/internal/registration"
	"github.com/authenticity-labs/snapi/internal/runtimecheck"
	"github.com/charmbracelet/x/term"
)

func runCloudflaredService(ctx context.Context, args []string, stdin io.Reader, stdout, stderr io.Writer) error {
	// Grammar: cloudflare:tunnel <name> <action> [flags...]
	if err := cloudflared.ParseReference(args[0]); err != nil {
		return err
	}
	if len(args) < 3 {
		return cloudflaredUsage(args[0])
	}
	name, err := cloudflared.ParseName(args[1])
	if err != nil {
		return err
	}
	// Collapse the name out so the action sits at index 1 and its flags at 2+,
	// which is the shape the rest of this function and its helpers expect.
	args = append([]string{args[0]}, args[2:]...)
	root, err := registration.DefaultRoot()
	if err != nil {
		return err
	}
	store := cloudflared.Store{Root: root}
	provider, kind, err := localProvider(root)
	if err != nil {
		return err
	}

	switch args[1] {
	case "register":
		return registerCloudflaredService(ctx, args, name, store, provider, kind, stdin, stdout, stderr)
	case "start", "stop", "restart", "status", "logs", "unregister":
	default:
		return cloudflaredUsage(args[0])
	}

	record, err := store.Load(name)
	if err != nil {
		return err
	}
	supervisorRecord, err := record.SupervisorRecord()
	if err != nil {
		return err
	}
	if record.Provider.Kind != kind {
		return fmt.Errorf("%s was registered with %s and cannot be managed by %s on %s",
			record.Reference, record.Provider.Kind, kind, runtime.GOOS)
	}
	switch args[1] {
	case "start":
		if len(args) != 2 {
			return cloudflaredUsage(args[0])
		}
		if err := provider.Start(ctx, supervisorRecord); err != nil {
			return err
		}
		return writeStatus(ctx, stdout, provider, supervisorRecord)
	case "stop":
		if len(args) != 2 {
			return cloudflaredUsage(args[0])
		}
		if err := provider.Stop(ctx, supervisorRecord); err != nil {
			return err
		}
		return writeStatus(ctx, stdout, provider, supervisorRecord)
	case "restart":
		if len(args) != 2 {
			return cloudflaredUsage(args[0])
		}
		if err := provider.Restart(ctx, supervisorRecord); err != nil {
			return err
		}
		return writeStatus(ctx, stdout, provider, supervisorRecord)
	case "status":
		if len(args) != 2 {
			return cloudflaredUsage(args[0])
		}
		return writeStatus(ctx, stdout, provider, supervisorRecord)
	case "logs":
		follow := false
		if len(args) == 3 && args[2] == "--follow" {
			follow = true
		} else if len(args) != 2 {
			return cloudflaredUsage(args[0])
		}
		return provider.Logs(ctx, supervisorRecord, local.LogOptions{Follow: follow, Output: stdout})
	case "unregister":
		if len(args) != 2 {
			return cloudflaredUsage(args[0])
		}
		if err := provider.Unregister(ctx, supervisorRecord); err != nil {
			return err
		}
		if err := store.Remove(name); err != nil {
			return err
		}
		if err := store.RemoveToken(name); err != nil {
			return err
		}
		return json.NewEncoder(stdout).Encode(local.Status{
			Registered: false,
			Label:      record.Provider.Label,
			Reference:  record.Reference,
		})
	default:
		return cloudflaredUsage(args[0])
	}
}

func registerCloudflaredService(
	ctx context.Context,
	args []string,
	name string,
	store cloudflared.Store,
	provider local.Provider,
	kind string,
	stdin io.Reader,
	stdout io.Writer,
	stderr io.Writer,
) error {
	var tokenPath, executable string
	tokenPrompt := false
	for i := 2; i < len(args); i++ {
		switch args[i] {
		case "--token-prompt":
			if tokenPrompt || tokenPath != "" {
				return cloudflaredUsage(args[0])
			}
			tokenPrompt = true
		case "--token-file":
			if tokenPrompt || tokenPath != "" || i+1 >= len(args) {
				return cloudflaredUsage(args[0])
			}
			i++
			tokenPath = args[i]
			if strings.TrimSpace(tokenPath) == "" {
				return fmt.Errorf("--token-file requires a path")
			}
		case "--cloudflared":
			if executable != "" || i+1 >= len(args) {
				return cloudflaredUsage(args[0])
			}
			i++
			executable = args[i]
			if strings.TrimSpace(executable) == "" {
				return fmt.Errorf("--cloudflared requires a path")
			}
		default:
			return cloudflaredUsage(args[0])
		}
	}

	executable, err := resolveCloudflared(executable)
	if err != nil {
		return err
	}
	exists, err := store.Exists(name)
	if err != nil {
		return err
	}
	var existing cloudflared.Record
	if exists {
		existing, err = store.Load(name)
		if err != nil {
			return err
		}
		if existing.Provider.Kind != kind {
			return fmt.Errorf("%s was registered with %s and cannot be replaced by %s on %s",
				existing.Reference, existing.Provider.Kind, kind, runtime.GOOS)
		}
	}
	tokenSource, closeSource, err := tunnelTokenSource(tokenPrompt, tokenPath, stdin, stderr)
	if err != nil {
		return err
	}
	if closeSource != nil {
		defer closeSource()
	}
	installedToken, err := store.InstallToken(name, tokenSource)
	if err != nil {
		return err
	}
	spec, err := cloudflared.Spec(name, executable, installedToken)
	if err != nil {
		return err
	}

	if exists {
		existingSupervisor, recordErr := existing.SupervisorRecord()
		if recordErr != nil {
			return recordErr
		}
		if err := provider.Unregister(ctx, existingSupervisor); err != nil {
			return fmt.Errorf("replace existing registration: %w", err)
		}
	}
	supervisorRecord, err := provider.Register(ctx, spec)
	if err != nil {
		if !exists {
			_ = store.RemoveToken(name)
		}
		return err
	}
	record := cloudflared.Record{
		Reference: spec.Reference(),
		Name:      name,
		TokenFile: installedToken,
		Provider:  supervisorRecord.Provider,
	}
	if err := store.Save(record); err != nil {
		_ = provider.Unregister(ctx, supervisorRecord)
		return err
	}
	fmt.Fprintf(stdout, "Registered %s with %s.\n", record.Reference, kind)
	return json.NewEncoder(stdout).Encode(record)
}

func tunnelTokenSource(prompt bool, path string, stdin io.Reader, stderr io.Writer) (io.Reader, func() error, error) {
	if prompt {
		file, ok := stdin.(*os.File)
		if !ok || !runtimecheck.IsInteractive(file) {
			return nil, nil, fmt.Errorf("--token-prompt requires an interactive terminal")
		}
		return readTunnelTokenNoEcho(file, stderr)
	}
	if path != "" {
		absolute, err := filepath.Abs(path)
		if err != nil {
			return nil, nil, err
		}
		file, err := os.Open(absolute)
		if err != nil {
			return nil, nil, fmt.Errorf("open tunnel token file: %w", err)
		}
		return file, file.Close, nil
	}
	if token := strings.TrimSpace(os.Getenv("TUNNEL_TOKEN")); token != "" {
		return strings.NewReader(token), nil, nil
	}
	if file, ok := stdin.(*os.File); ok && runtimecheck.IsInteractive(file) {
		// An interactive terminal with no token source gets the no-echo prompt.
		// Requiring an explicit --token-prompt only made the common case fail
		// with an error that told you to retype the same command.
		return readTunnelTokenNoEcho(file, stderr)
	}
	return stdin, nil, nil
}

func resolveCloudflared(value string) (string, error) {
	if strings.TrimSpace(value) == "" {
		path, err := exec.LookPath("cloudflared")
		if err != nil {
			return "", fmt.Errorf("cloudflared is not installed or not on PATH")
		}
		value = path
	}
	absolute, err := filepath.Abs(value)
	if err != nil {
		return "", err
	}
	info, err := os.Stat(absolute)
	if err != nil {
		return "", fmt.Errorf("cloudflared executable not found: %w", err)
	}
	if info.IsDir() || info.Mode()&0o111 == 0 {
		return "", fmt.Errorf("%s is not an executable cloudflared runtime", absolute)
	}
	return absolute, nil
}

func cloudflaredUsage(ref string) error {
	return fmt.Errorf("usage: snapi %s <name> register [--token-file <path>] [--cloudflared <path>] | snapi %s <name> <start|stop|restart|status|logs [--follow]|unregister>", ref, ref)
}

// readTunnelTokenNoEcho reads the tunnel token from an interactive terminal
// without echoing it, so the credential never reaches shell history, the
// process arguments, or the terminal scrollback.
func readTunnelTokenNoEcho(file *os.File, stderr io.Writer) (io.Reader, func() error, error) {
	fmt.Fprint(stderr, "Cloudflare tunnel token: ")
	token, err := term.ReadPassword(file.Fd())
	fmt.Fprintln(stderr)
	if err != nil {
		return nil, nil, fmt.Errorf("read Cloudflare tunnel token: %w", err)
	}
	return bytes.NewReader(token), nil, nil
}
