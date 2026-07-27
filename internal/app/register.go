package app

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/authenticity-labs/snapi/internal/reference"
	"github.com/authenticity-labs/snapi/internal/registration"
)

// runLocalRegister implements `snapi local register <runtime> [--env <file>]`.
//
// Registration is an operator action taken against a built runtime, not
// something a server decides for itself at startup. The identity comes from the
// environment file beside the runtime, so the same file that configures a
// server also names it, and there is no second place for the two to disagree.
func runLocalRegister(ctx context.Context, args []string, stdout io.Writer) error {
	if len(args) < 3 {
		return fmt.Errorf("usage: snapi local register <absolute-path-to-runtime> [--env <file>]")
	}
	executable := args[2]
	envFile := ""
	for i := 3; i < len(args); i++ {
		if args[i] != "--env" || i+1 >= len(args) {
			return fmt.Errorf("usage: snapi local register <absolute-path-to-runtime> [--env <file>]")
		}
		i++
		envFile = args[i]
	}

	if !filepath.IsAbs(executable) {
		absolute, err := filepath.Abs(executable)
		if err != nil {
			return err
		}
		executable = absolute
	}
	info, err := os.Stat(executable)
	if err != nil {
		return fmt.Errorf("runtime not found: %w", err)
	}
	if info.IsDir() {
		return fmt.Errorf("%s is a directory, not a runtime", executable)
	}
	if info.Mode()&0o111 == 0 {
		return fmt.Errorf("%s is not executable", executable)
	}

	// The working directory is the runtime's own directory, and a supervised
	// process is given nothing but its identity -- so a server must load its
	// configuration from disk relative to here rather than inheriting exports
	// from whatever shell happened to start it.
	workingDirectory := filepath.Dir(executable)
	identity, err := loadIdentity(workingDirectory, envFile)
	if err != nil {
		return err
	}
	ref, err := reference.NewLocalReference(identity.name, identity.environment, identity.serverType, identity.instance)
	if err != nil {
		return err
	}

	store, err := registration.DefaultStore()
	if err != nil {
		return err
	}
	provider, kind, err := localProvider(store.Root)
	if err != nil {
		return err
	}
	if existing, loadErr := store.Load(ref); loadErr == nil {
		// Re-registering is how a moved or rebuilt runtime is corrected, so
		// remove the old unit first rather than leaving two definitions behind.
		if unregisterErr := provider.Unregister(ctx, existing); unregisterErr != nil {
			return fmt.Errorf("replace existing registration: %w", unregisterErr)
		}
	}

	spec := registration.Spec{
		Server:           ref,
		Executable:       executable,
		WorkingDirectory: workingDirectory,
		Environment: map[string]string{
			"SNAPI_SERVER_NAME": ref.Server,
			"SNAPI_SERVER_TYPE": ref.Type,
			"SNAPI_ENVIRONMENT": ref.Environment,
			"SNAPI_INSTANCE":    strconv.Itoa(ref.Instance),
		},
	}
	record, err := provider.Register(ctx, spec)
	if err != nil {
		return err
	}
	if err := store.Save(record); err != nil {
		// The unit exists but is unrecorded; remove it so the two never
		// disagree about what is registered.
		_ = provider.Unregister(ctx, record)
		return err
	}
	fmt.Fprintf(stdout, "Registered %s with %s.\n", record.Reference, kind)
	return json.NewEncoder(stdout).Encode(record)
}

type serverIdentity struct {
	name        string
	serverType  string
	environment string
	instance    int
}

// loadIdentity reads the four identity values from an environment file. An
// explicit --env wins; otherwise .env is read first and .env.<environment>
// layered over it, matching how a server resolves its own configuration.
func loadIdentity(directory, explicit string) (serverIdentity, error) {
	values := map[string]string{}
	if explicit != "" {
		parsed, err := readEnvFile(explicit)
		if err != nil {
			return serverIdentity{}, err
		}
		values = parsed
	} else {
		base, err := readEnvFile(filepath.Join(directory, ".env"))
		if err != nil {
			return serverIdentity{}, err
		}
		values = base
		if environment := values["SNAPI_ENVIRONMENT"]; environment != "" {
			overlay, err := readEnvFile(filepath.Join(directory, ".env."+environment))
			if err != nil {
				return serverIdentity{}, err
			}
			for key, value := range overlay {
				values[key] = value
			}
		}
	}

	identity := serverIdentity{
		name:        values["SNAPI_SERVER_NAME"],
		serverType:  values["SNAPI_SERVER_TYPE"],
		environment: values["SNAPI_ENVIRONMENT"],
		instance:    1,
	}
	if raw := values["SNAPI_INSTANCE"]; raw != "" {
		parsed, err := strconv.Atoi(raw)
		if err != nil {
			return serverIdentity{}, fmt.Errorf("SNAPI_INSTANCE must be a positive integer, got %q", raw)
		}
		identity.instance = parsed
	}
	var missing []string
	if identity.name == "" {
		missing = append(missing, "SNAPI_SERVER_NAME")
	}
	if identity.serverType == "" {
		missing = append(missing, "SNAPI_SERVER_TYPE")
	}
	if identity.environment == "" {
		missing = append(missing, "SNAPI_ENVIRONMENT")
	}
	if len(missing) > 0 {
		return serverIdentity{}, fmt.Errorf(
			"%s does not name the server: set %s in the environment file beside the runtime",
			directory, strings.Join(missing, ", "))
	}
	return identity, nil
}

// readEnvFile parses a dotenv-style file. A missing file is not an error --
// .env.<environment> is optional -- but a present, unreadable one is.
//
// Deliberately not a shell: no `source`, no interpolation, no command
// substitution. The file is read for four identity values, and executing it
// would let configuration run arbitrary code during registration.
func readEnvFile(path string) (map[string]string, error) {
	file, err := os.Open(path)
	if os.IsNotExist(err) {
		return map[string]string{}, nil
	}
	if err != nil {
		return nil, err
	}
	defer func() { _ = file.Close() }()

	values := map[string]string{}
	scanner := bufio.NewScanner(file)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		line = strings.TrimPrefix(line, "export ")
		key, value, found := strings.Cut(line, "=")
		if !found {
			continue
		}
		values[strings.TrimSpace(key)] = unquote(strings.TrimSpace(value))
	}
	return values, scanner.Err()
}

func unquote(value string) string {
	if len(value) >= 2 {
		first, last := value[0], value[len(value)-1]
		if (first == '"' && last == '"') || (first == '\'' && last == '\'') {
			return value[1 : len(value)-1]
		}
	}
	return value
}
