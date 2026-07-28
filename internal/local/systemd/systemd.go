// Package systemd supervises local instances on Linux through systemd user
// units, the closest analogue to a macOS LaunchAgent: per-user, no root, starts
// with the session, and restarts on failure.
//
// User units are deliberate. A system unit would need root to install and would
// outlive the operator's session, which is the wrong lifetime for a development
// instance. `loginctl enable-linger` is the operator's choice to make if they
// want a user unit to survive logout; snapi does not make it for them.
package systemd

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/authenticity-labs/snapi/internal/local"
	"github.com/authenticity-labs/snapi/internal/registration"
)

type Runner interface {
	Run(ctx context.Context, name string, args ...string) ([]byte, error)
}

type Provider struct {
	Runner    Runner
	CacheRoot string
}

func New(cacheRoot string) Provider {
	return Provider{Runner: local.ExecRunner{}, CacheRoot: cacheRoot}
}

// unitName is the systemd unit filename for a reference. systemd reserves "@"
// for template units and treats "/" as a path separator, so the reference's
// dots are kept and nothing else is introduced.
func unitName(ref string) string {
	return "snapi-" + strings.ReplaceAll(ref, "/", "-") + ".service"
}

func (p Provider) systemctl(ctx context.Context, args ...string) ([]byte, error) {
	return p.Runner.Run(ctx, "systemctl", append([]string{"--user"}, args...)...)
}

func (p Provider) Register(ctx context.Context, spec registration.Spec) (registration.Record, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return registration.Record{}, err
	}
	name := spec.Label(strings.TrimSuffix(unitName(spec.Reference()), ".service"))
	if !strings.HasSuffix(name, ".service") {
		name += ".service"
	}
	unit := filepath.Join(home, ".config", "systemd", "user", name)
	record := registration.Record{
		Reference: spec.Reference(),
		Server:    spec.Server,
		Provider: registration.Provider{
			Kind:  "systemd",
			Label: name,
			Unit:  unit,
		},
	}
	data, err := Unit(spec, p.CacheRoot)
	if err != nil {
		return registration.Record{}, err
	}
	if err := os.MkdirAll(filepath.Dir(unit), 0o700); err != nil {
		return registration.Record{}, err
	}
	if err := local.RotateLogs(spec.Reference()); err != nil {
		return registration.Record{}, err
	}
	if err := atomicWrite(unit, data, 0o600); err != nil {
		return registration.Record{}, err
	}
	if _, err := p.systemctl(ctx, "daemon-reload"); err != nil {
		_ = os.Remove(unit)
		return registration.Record{}, err
	}
	if _, err := p.systemctl(ctx, "enable", "--now", name); err != nil {
		_ = os.Remove(unit)
		_, _ = p.systemctl(ctx, "daemon-reload")
		return registration.Record{}, err
	}
	return record, nil
}

func (p Provider) Unregister(ctx context.Context, record registration.Record) error {
	// Best effort: a unit already stopped or already gone must not block
	// removing the registration, or a half-removed service becomes unremovable.
	_, _ = p.systemctl(ctx, "disable", "--now", record.Provider.Label)
	if err := os.Remove(record.Provider.Unit); err != nil && !os.IsNotExist(err) {
		return err
	}
	_, err := p.systemctl(ctx, "daemon-reload")
	return err
}

func (p Provider) Start(ctx context.Context, record registration.Record) error {
	if err := local.RotateLogs(record.Reference); err != nil {
		return err
	}
	_, err := p.systemctl(ctx, "start", record.Provider.Label)
	return err
}

func (p Provider) Stop(ctx context.Context, record registration.Record) error {
	_, err := p.systemctl(ctx, "stop", record.Provider.Label)
	return err
}

func (p Provider) Restart(ctx context.Context, record registration.Record) error {
	if err := local.RotateLogs(record.Reference); err != nil {
		return err
	}
	_, err := p.systemctl(ctx, "restart", record.Provider.Label)
	return err
}

func (p Provider) Status(ctx context.Context, record registration.Record) (*local.Status, error) {
	status := &local.Status{Registered: true, Label: record.Provider.Label, Reference: record.Reference}
	// show exits non-zero for an unknown unit; an absent unit is "not loaded",
	// not an error worth failing the command over.
	output, err := p.systemctl(ctx, "show", record.Provider.Label,
		"--property=LoadState,ActiveState,MainPID,ExecMainStatus")
	if err != nil {
		return status, nil
	}
	for _, line := range strings.Split(string(output), "\n") {
		key, value, found := strings.Cut(strings.TrimSpace(line), "=")
		if !found {
			continue
		}
		switch key {
		case "LoadState":
			status.Loaded = value == "loaded"
		case "ActiveState":
			status.Running = value == "active"
		case "MainPID":
			status.PID, _ = strconv.Atoi(value)
		case "ExecMainStatus":
			if code, parseErr := strconv.Atoi(value); parseErr == nil {
				status.ExitStatus = &code
			}
		}
	}
	if status.PID == 0 {
		status.PID = 0
	}
	return status, nil
}

func (p Provider) Logs(ctx context.Context, record registration.Record, options local.LogOptions) error {
	args := []string{"--user-unit", record.Provider.Label, "--no-pager"}
	if options.Follow {
		args = append(args, "--follow")
	}
	output, err := p.Runner.Run(ctx, "journalctl", args...)
	if err != nil {
		return err
	}
	if options.Output != nil {
		_, err = options.Output.Write(output)
	}
	return err
}

// Unit renders the systemd user unit. Restart=on-failure with a delay is the
// analogue of launchd's KeepAlive; a crash loop backs off rather than spinning.
func Unit(spec registration.Spec, _ string) ([]byte, error) {
	if spec.Executable == "" || spec.WorkingDirectory == "" {
		return nil, fmt.Errorf("systemd registration is incomplete")
	}
	var b bytes.Buffer
	b.WriteString("[Unit]\n")
	fmt.Fprintf(&b, "Description=snapi %s\n", spec.Reference())
	b.WriteString("After=network.target\n\n[Service]\n")
	fmt.Fprintf(&b, "WorkingDirectory=%s\n", spec.WorkingDirectory)
	command := append([]string{spec.Executable}, spec.Arguments...)
	fmt.Fprintf(&b, "ExecStart=%s\n", strings.Join(quoteAll(command), " "))
	for _, key := range sortedKeys(spec.Environment) {
		fmt.Fprintf(&b, "Environment=%s=%s\n", key, quote(spec.Environment[key]))
	}
	b.WriteString("Restart=on-failure\nRestartSec=3\n")
	b.WriteString("\n[Install]\nWantedBy=default.target\n")
	return b.Bytes(), nil
}

func quoteAll(values []string) []string {
	out := make([]string, 0, len(values))
	for _, value := range values {
		out = append(out, quote(value))
	}
	return out
}

// quote wraps a value systemd would otherwise split on whitespace.
func quote(value string) string {
	if value == "" || strings.ContainsAny(value, " \t\"\\") {
		return `"` + strings.NewReplacer(`\`, `\\`, `"`, `\"`).Replace(value) + `"`
	}
	return value
}

func sortedKeys(m map[string]string) []string {
	keys := make([]string, 0, len(m))
	for key := range m {
		keys = append(keys, key)
	}
	for i := 1; i < len(keys); i++ {
		for j := i; j > 0 && keys[j] < keys[j-1]; j-- {
			keys[j], keys[j-1] = keys[j-1], keys[j]
		}
	}
	return keys
}

func atomicWrite(path string, data []byte, mode os.FileMode) error {
	temp := path + ".tmp"
	if err := os.WriteFile(temp, data, mode); err != nil {
		return err
	}
	return os.Rename(temp, path)
}
