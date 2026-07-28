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
// something a server decides for itself at startup. Identity comes from the
// base/local/environment hierarchy rooted beside the runtime or the explicit
// base file, so configuration and registration resolve the same name.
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
	if envFile != "" && !filepath.IsAbs(envFile) {
		absolute, err := filepath.Abs(envFile)
		if err != nil {
			return err
		}
		envFile = absolute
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

	// An explicit environment file establishes the configuration root as well
	// as the identity source. Otherwise configuration is rooted beside the
	// runtime. A supervised process can therefore load the exact same hierarchy
	// registration used without inheriting exports from the caller's shell.
	workingDirectory := registrationWorkingDirectory(executable, envFile)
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
			"SERVER_NAME":     ref.Server,
			"SERVER_TYPE":     ref.Type,
			"ENVIRONMENT":     ref.Environment,
			"SERVER_INSTANCE": fmt.Sprintf("%02d", ref.Instance),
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

func registrationWorkingDirectory(executable, envFile string) string {
	if envFile != "" {
		return filepath.Dir(envFile)
	}
	return filepath.Dir(executable)
}

type serverIdentity struct {
	name        string
	serverType  string
	environment string
	instance    int
}

// loadIdentity reads the four identity values through the standard hierarchy:
// the selected base file, then .env.local, then .env.<environment>. The
// environment code is resolved after the base and local layers, so either may
// select sand, test, prev, or prod without a circular dependency.
func loadIdentity(directory, explicit string) (serverIdentity, error) {
	values := map[string]string{}
	basePath := filepath.Join(directory, ".env")
	configDirectory := directory
	if explicit != "" {
		basePath = explicit
		configDirectory = filepath.Dir(explicit)
	}
	merge := func(path string) error {
		parsed, err := readEnvFile(path)
		if err != nil {
			return err
		}
		for key, value := range parsed {
			values[key] = value
		}
		return nil
	}
	if err := merge(basePath); err != nil {
		return serverIdentity{}, err
	}
	if err := merge(filepath.Join(configDirectory, ".env.local")); err != nil {
		return serverIdentity{}, err
	}
	environment := strings.ToLower(strings.TrimSpace(values["ENVIRONMENT"]))
	if environment != "" {
		switch environment {
		case "sand", "test", "prev", "prod":
		default:
			return serverIdentity{}, fmt.Errorf("invalid ENVIRONMENT %q: expected sand, test, prev, or prod", values["ENVIRONMENT"])
		}
		overlay, err := readEnvFile(filepath.Join(configDirectory, ".env."+environment))
		if err != nil {
			return serverIdentity{}, err
		}
		if selected := strings.TrimSpace(overlay["ENVIRONMENT"]); selected != "" && !strings.EqualFold(selected, environment) {
			return serverIdentity{}, fmt.Errorf(".env.%s cannot change ENVIRONMENT to %q", environment, selected)
		}
		for key, value := range overlay {
			values[key] = value
		}
	}

	identity := serverIdentity{
		name:        values["SERVER_NAME"],
		serverType:  values["SERVER_TYPE"],
		environment: values["ENVIRONMENT"],
		instance:    1,
	}
	if raw := values["SERVER_INSTANCE"]; raw != "" {
		parsed, err := strconv.Atoi(raw)
		if err != nil {
			return serverIdentity{}, fmt.Errorf("SERVER_INSTANCE must be a positive integer, got %q", raw)
		}
		identity.instance = parsed
	}
	var missing []string
	if identity.name == "" {
		missing = append(missing, "SERVER_NAME")
	}
	if identity.serverType == "" {
		missing = append(missing, "SERVER_TYPE")
	}
	if identity.environment == "" {
		missing = append(missing, "ENVIRONMENT")
	}
	if len(missing) > 0 {
		return serverIdentity{}, fmt.Errorf(
			"%s does not name the server: set %s in the environment file beside the runtime",
			configDirectory, strings.Join(missing, ", "))
	}
	return identity, nil
}

// readEnvFile parses a dotenv-style file. A missing layer is not an error, but
// a present, unreadable layer is.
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
