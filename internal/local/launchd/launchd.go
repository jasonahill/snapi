package launchd

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/authenticity-labs/snapi/internal/local"
	"github.com/authenticity-labs/snapi/internal/registration"
)

type Provider struct {
	Runner    CommandRunner
	UID       int
	CacheRoot string
	// AgentsDir is where LaunchAgents are written. Empty resolves to
	// ~/Library/LaunchAgents; tests set it explicitly.
	AgentsDir string
}

func New(cacheRoot string) Provider {
	return Provider{Runner: ExecRunner{}, UID: os.Getuid(), CacheRoot: cacheRoot}
}

// agentsDirectory resolves where this provider writes LaunchAgents.
func (p Provider) agentsDirectory() (string, error) {
	if p.AgentsDir != "" {
		return p.AgentsDir, nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, "Library", "LaunchAgents"), nil
}

func (p Provider) domain() string { return fmt.Sprintf("gui/%d", p.UID) }

func (p Provider) target(record registration.Record) string {
	return p.domain() + "/" + record.Provider.Label
}

// runtimeAlias returns the executable path exposed to macOS. Background Items
// displays the executable basename rather than the launchd label, so the alias
// must carry the complete SNAPI identity instead of leaking an arbitrary build
// artifact or wrapper name into System Settings.
func (p Provider) runtimeAlias(spec registration.Spec) string {
	return filepath.Join(p.CacheRoot, "runtimes", spec.RuntimeIdentity())
}

func (p Provider) installRuntimeAlias(spec registration.Spec) (string, error) {
	alias := p.runtimeAlias(spec)
	if err := os.MkdirAll(filepath.Dir(alias), 0o700); err != nil {
		return "", err
	}
	temp := alias + ".new"
	_ = os.Remove(temp)
	if err := os.Symlink(spec.Executable, temp); err != nil {
		return "", err
	}
	if err := os.Rename(temp, alias); err != nil {
		_ = os.Remove(temp)
		return "", err
	}
	return alias, nil
}

// Register writes the LaunchAgent and bootstraps it, returning the handle
// worth persisting. The spec's executable and working directory live in the
// plist from here on; they are not carried in the record.
func (p Provider) Register(ctx context.Context, spec registration.Spec) (registration.Record, error) {
	agents, err := p.agentsDirectory()
	if err != nil {
		return registration.Record{}, err
	}
	label := spec.Label(spec.Server.LaunchdLabel())
	record := registration.Record{
		Reference: spec.Reference(),
		Server:    spec.Server,
		Provider: registration.Provider{
			Kind:   "launchd",
			Domain: p.domain(),
			Label:  label,
			Unit:   filepath.Join(agents, label+".plist"),
		},
	}
	alias, err := p.installRuntimeAlias(spec)
	if err != nil {
		return registration.Record{}, err
	}
	record.Provider.RuntimeAlias = alias
	registeredSpec := spec
	registeredSpec.Executable = alias
	data, err := Plist(registeredSpec, record, p.CacheRoot)
	if err != nil {
		_ = os.Remove(alias)
		return registration.Record{}, err
	}
	if err := os.MkdirAll(filepath.Dir(record.Provider.Unit), 0o700); err != nil {
		_ = os.Remove(alias)
		return registration.Record{}, err
	}
	if err := local.RotateLogs(record.Reference); err != nil {
		_ = os.Remove(alias)
		return registration.Record{}, err
	}
	if err := atomicWrite(record.Provider.Unit, data, 0o600); err != nil {
		_ = os.Remove(alias)
		return registration.Record{}, err
	}
	if _, err := p.Runner.Run(ctx, "launchctl", "bootstrap", p.domain(), record.Provider.Unit); err != nil {
		_ = os.Remove(record.Provider.Unit)
		_ = os.Remove(alias)
		return registration.Record{}, err
	}
	return record, nil
}

func (p Provider) Unregister(ctx context.Context, record registration.Record) error {
	loaded, err := p.isLoaded(ctx, record)
	if err != nil {
		return err
	}
	if loaded {
		if _, err := p.Runner.Run(ctx, "launchctl", "bootout", p.target(record)); err != nil {
			return err
		}
	}
	if err := os.Remove(record.Provider.Unit); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	alias := record.Provider.RuntimeAlias
	if alias == "" {
		alias = filepath.Join(p.CacheRoot, "runtimes", record.Server.Identity())
	}
	if err := os.Remove(alias); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return nil
}

func (p Provider) Start(ctx context.Context, record registration.Record) error {
	// Rotate while the supervisor definitively does not hold the file open.
	if err := local.RotateLogs(record.Reference); err != nil {
		return err
	}
	loaded, err := p.isLoaded(ctx, record)
	if err != nil {
		return err
	}
	if loaded {
		_, err = p.Runner.Run(ctx, "launchctl", "kickstart", p.target(record))
		return err
	}
	_, err = p.Runner.Run(ctx, "launchctl", "bootstrap", p.domain(), record.Provider.Unit)
	return err
}

func (p Provider) Stop(ctx context.Context, record registration.Record) error {
	loaded, err := p.isLoaded(ctx, record)
	if err != nil || !loaded {
		return err
	}
	_, err = p.Runner.Run(ctx, "launchctl", "bootout", p.target(record))
	return err
}

func (p Provider) Restart(ctx context.Context, record registration.Record) error {
	if err := local.RotateLogs(record.Reference); err != nil {
		return err
	}
	loaded, err := p.isLoaded(ctx, record)
	if err != nil {
		return err
	}
	if !loaded {
		_, err = p.Runner.Run(ctx, "launchctl", "bootstrap", p.domain(), record.Provider.Unit)
		return err
	}
	_, err = p.Runner.Run(ctx, "launchctl", "kickstart", "-k", p.target(record))
	return err
}

func (p Provider) Status(ctx context.Context, record registration.Record) (*local.Status, error) {
	status := &local.Status{Registered: true, Label: record.Provider.Label, Reference: record.Reference}
	output, err := p.Runner.Run(ctx, "launchctl", "print", p.target(record))
	if err != nil {
		return status, nil
	}
	status.Loaded = true
	scanner := bufio.NewScanner(strings.NewReader(string(output)))
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		key, value, found := strings.Cut(line, " = ")
		if !found {
			continue
		}
		switch key {
		case "state":
			status.Running = value == "running"
		case "pid":
			status.PID, _ = strconv.Atoi(value)
		case "last exit code":
			code, parseErr := strconv.Atoi(value)
			if parseErr == nil {
				status.ExitStatus = &code
			}
		}
	}
	return status, scanner.Err()
}

func (p Provider) Logs(ctx context.Context, record registration.Record, options local.LogOptions) error {
	if options.Output == nil {
		return fmt.Errorf("log output is required")
	}
	paths := []string{
		filepath.Join(p.CacheRoot, "logs", record.Reference, "stdout.log"),
		filepath.Join(p.CacheRoot, "logs", record.Reference, "stderr.log"),
	}
	positions := make(map[string]int64, len(paths))
	copyAvailable := func() error {
		for _, path := range paths {
			file, err := os.Open(path)
			if errors.Is(err, os.ErrNotExist) {
				continue
			}
			if err != nil {
				return err
			}
			if _, err := file.Seek(positions[path], io.SeekStart); err != nil {
				_ = file.Close()
				return err
			}
			written, err := io.Copy(options.Output, file)
			_ = file.Close()
			positions[path] += written
			if err != nil {
				return err
			}
		}
		return nil
	}
	if err := copyAvailable(); err != nil || !options.Follow {
		return err
	}
	ticker := time.NewTicker(250 * time.Millisecond)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return nil
		case <-ticker.C:
			if err := copyAvailable(); err != nil {
				return err
			}
		}
	}
}

func (p Provider) isLoaded(ctx context.Context, record registration.Record) (bool, error) {
	_, err := p.Runner.Run(ctx, "launchctl", "print", p.target(record))
	return err == nil, nil
}

func atomicWrite(path string, data []byte, mode os.FileMode) error {
	temp, err := os.CreateTemp(filepath.Dir(path), ".snapi-*.plist")
	if err != nil {
		return err
	}
	name := temp.Name()
	defer os.Remove(name)
	if err := temp.Chmod(mode); err != nil {
		_ = temp.Close()
		return err
	}
	if _, err := temp.Write(data); err != nil {
		_ = temp.Close()
		return err
	}
	if err := temp.Close(); err != nil {
		return err
	}
	return os.Rename(name, path)
}
