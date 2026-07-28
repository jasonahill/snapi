// Package schtasks supervises local instances on Windows through Task
// Scheduler.
//
// Task Scheduler rather than a true Windows service: creating a service with
// sc.exe requires administrator rights, and a development instance should not
// demand elevation. A scheduled task registered under the current user runs at
// logon, restarts on failure, and can be started, stopped, and inspected
// without elevation -- the same lifetime a LaunchAgent or a systemd user unit
// provides on the other platforms.
//
// The trade-off worth knowing: Task Scheduler does not capture stdout the way
// launchd's StandardOutPath or the journal do, so the task redirects its own
// streams into %LOCALAPPDATA%\snapi\Logs and Logs reads those. Because Windows
// keeps that handle open for the life of the task, rotation can only happen
// between runs -- see local.RotateLogs.
package schtasks

import (
	"bytes"
	"context"
	"encoding/xml"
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

// taskName is the Task Scheduler path. Backslash is the folder separator, so
// registrations live in their own folder rather than the root.
func taskName(ref string) string { return `\snapi\` + ref }

func (p Provider) Register(ctx context.Context, spec registration.Spec) (registration.Record, error) {
	name := taskName(spec.Reference())
	if spec.ServiceLabel != "" {
		name = `\snapi\` + spec.ServiceLabel
	}
	definition := filepath.Join(p.CacheRoot, "tasks", spec.RuntimeIdentity()+".xml")
	record := registration.Record{
		Reference: spec.Reference(),
		Server:    spec.Server,
		Provider: registration.Provider{
			Kind:  "schtasks",
			Label: name,
			Unit:  definition,
		},
	}
	logDirectory, err := local.LogDirectory(spec.Reference())
	if err != nil {
		return registration.Record{}, err
	}
	if err := local.RotateLogs(spec.Reference()); err != nil {
		return registration.Record{}, err
	}
	data, err := Definition(spec, logDirectory)
	if err != nil {
		return registration.Record{}, err
	}
	if err := os.MkdirAll(filepath.Dir(definition), 0o700); err != nil {
		return registration.Record{}, err
	}
	if err := atomicWrite(definition, data, 0o600); err != nil {
		return registration.Record{}, err
	}
	// /F replaces an existing task of the same name so re-registering is
	// idempotent rather than failing on the second run.
	if _, err := p.Runner.Run(ctx, "schtasks", "/Create", "/TN", name, "/XML", definition, "/F"); err != nil {
		_ = os.Remove(definition)
		return registration.Record{}, err
	}
	if _, err := p.Runner.Run(ctx, "schtasks", "/Run", "/TN", name); err != nil {
		_, _ = p.Runner.Run(ctx, "schtasks", "/Delete", "/TN", name, "/F")
		_ = os.Remove(definition)
		return registration.Record{}, err
	}
	return record, nil
}

func (p Provider) Unregister(ctx context.Context, record registration.Record) error {
	// Best effort, as elsewhere: an already-deleted task must not prevent the
	// registration from being cleaned up.
	_, _ = p.Runner.Run(ctx, "schtasks", "/End", "/TN", record.Provider.Label)
	_, _ = p.Runner.Run(ctx, "schtasks", "/Delete", "/TN", record.Provider.Label, "/F")
	if err := os.Remove(record.Provider.Unit); err != nil && !os.IsNotExist(err) {
		return err
	}
	return nil
}

func (p Provider) Start(ctx context.Context, record registration.Record) error {
	// Windows holds the redirected handle open while the task runs, so this is
	// the only safe moment to roll the file.
	if err := local.RotateLogs(record.Reference); err != nil {
		return err
	}
	_, err := p.Runner.Run(ctx, "schtasks", "/Run", "/TN", record.Provider.Label)
	return err
}

func (p Provider) Stop(ctx context.Context, record registration.Record) error {
	_, err := p.Runner.Run(ctx, "schtasks", "/End", "/TN", record.Provider.Label)
	return err
}

func (p Provider) Restart(ctx context.Context, record registration.Record) error {
	// End is not guaranteed to have completed before Run, but Task Scheduler
	// refuses to start an already-running task, so a failed End surfaces as a
	// failed Run rather than silently leaving the old process in place.
	_, _ = p.Runner.Run(ctx, "schtasks", "/End", "/TN", record.Provider.Label)
	if err := local.RotateLogs(record.Reference); err != nil {
		return err
	}
	_, err := p.Runner.Run(ctx, "schtasks", "/Run", "/TN", record.Provider.Label)
	return err
}

func (p Provider) Status(ctx context.Context, record registration.Record) (*local.Status, error) {
	status := &local.Status{Registered: true, Label: record.Provider.Label, Reference: record.Reference}
	output, err := p.Runner.Run(ctx, "schtasks", "/Query", "/TN", record.Provider.Label, "/FO", "LIST", "/V")
	if err != nil {
		return status, nil
	}
	status.Loaded = true
	for _, line := range strings.Split(string(output), "\n") {
		key, value, found := strings.Cut(line, ":")
		if !found {
			continue
		}
		key = strings.TrimSpace(key)
		value = strings.TrimSpace(value)
		switch key {
		case "Status":
			status.Running = value == "Running"
		case "Last Result":
			if code, parseErr := strconv.Atoi(value); parseErr == nil {
				status.ExitStatus = &code
			}
		}
	}
	return status, nil
}

// Logs reads the files the task redirects into. Task Scheduler has no log
// stream of its own, so the redirection in the task definition is what makes
// this possible at all.
func (p Provider) Logs(ctx context.Context, record registration.Record, options local.LogOptions) error {
	if options.Output == nil {
		return nil
	}
	files, err := local.LogFiles(record.Reference)
	if err != nil {
		return err
	}
	for _, file := range files {
		data, readErr := os.ReadFile(file)
		if readErr != nil {
			if os.IsNotExist(readErr) {
				continue
			}
			return readErr
		}
		if _, err := options.Output.Write(data); err != nil {
			return err
		}
	}
	return nil
}

// Task Scheduler XML. Only the elements that matter are modelled; the schema
// is large and most of it is defaulted.
type task struct {
	XMLName    xml.Name `xml:"Task"`
	Namespace  string   `xml:"xmlns,attr"`
	Version    string   `xml:"version,attr"`
	Triggers   triggers `xml:"Triggers"`
	Principals struct {
		Principal struct {
			ID        string `xml:"id,attr"`
			UserID    string `xml:"UserId"`
			LogonType string `xml:"LogonType"`
			RunLevel  string `xml:"RunLevel"`
		} `xml:"Principal"`
	} `xml:"Principals"`
	Settings settings `xml:"Settings"`
	Actions  actions  `xml:"Actions"`
}

type triggers struct {
	Logon struct {
		Enabled bool `xml:"Enabled"`
	} `xml:"LogonTrigger"`
}

type settings struct {
	MultipleInstancesPolicy    string `xml:"MultipleInstancesPolicy"`
	DisallowStartIfOnBatteries bool   `xml:"DisallowStartIfOnBatteries"`
	StopIfGoingOnBatteries     bool   `xml:"StopIfGoingOnBatteries"`
	StartWhenAvailable         bool   `xml:"StartWhenAvailable"`
	RestartOnFailure           struct {
		Interval string `xml:"Interval"`
		Count    int    `xml:"Count"`
	} `xml:"RestartOnFailure"`
	ExecutionTimeLimit string `xml:"ExecutionTimeLimit"`
}

type actions struct {
	Context string `xml:"Context,attr"`
	Exec    struct {
		Command   string `xml:"Command"`
		Arguments string `xml:"Arguments"`
		Directory string `xml:"WorkingDirectory"`
	} `xml:"Exec"`
}

// Definition renders the task XML. The command is wrapped in cmd.exe so stdout
// and stderr can be redirected to files, which is the only way Task Scheduler
// yields readable logs.
func Definition(spec registration.Spec, logDirectory string) ([]byte, error) {
	if spec.Executable == "" || spec.WorkingDirectory == "" {
		return nil, fmt.Errorf("schtasks registration is incomplete")
	}
	var t task
	t.Namespace = "http://schemas.microsoft.com/windows/2004/02/mit/task"
	t.Version = "1.2"
	t.Triggers.Logon.Enabled = true
	t.Principals.Principal.ID = "Author"
	t.Principals.Principal.UserID = os.Getenv("USERNAME")
	t.Principals.Principal.LogonType = "InteractiveToken"
	t.Principals.Principal.RunLevel = "LeastPrivilege"
	// IgnoreNew: a running instance is not replaced by a second one, matching
	// the single-instance expectation of the other supervisors.
	t.Settings.MultipleInstancesPolicy = "IgnoreNew"
	t.Settings.StartWhenAvailable = true
	t.Settings.RestartOnFailure.Interval = "PT10S"
	t.Settings.RestartOnFailure.Count = 3
	// A supervised server runs indefinitely; the default limit would kill it.
	t.Settings.ExecutionTimeLimit = "PT0S"
	t.Actions.Context = "Author"
	t.Actions.Exec.Command = "cmd.exe"
	t.Actions.Exec.Directory = spec.WorkingDirectory

	var command bytes.Buffer
	command.WriteString("/c ")
	for key, value := range spec.Environment {
		fmt.Fprintf(&command, `set "%s=%s" && `, key, value)
	}
	fmt.Fprintf(&command, `"%s"`, spec.Executable)
	for _, argument := range spec.Arguments {
		fmt.Fprintf(&command, ` "%s"`, argument)
	}
	fmt.Fprintf(&command, ` >> "%s" 2>> "%s"`,
		filepath.Join(logDirectory, "stdout.log"),
		filepath.Join(logDirectory, "stderr.log"))
	t.Actions.Exec.Arguments = command.String()

	body, err := xml.MarshalIndent(t, "", "  ")
	if err != nil {
		return nil, err
	}
	// Task Scheduler requires a UTF-16 declaration in practice; UTF-8 is
	// accepted by schtasks /XML on supported releases and keeps the file
	// readable.
	return append([]byte(xml.Header), body...), nil
}

func atomicWrite(path string, data []byte, mode os.FileMode) error {
	temp := path + ".tmp"
	if err := os.WriteFile(temp, data, mode); err != nil {
		return err
	}
	return os.Rename(temp, path)
}
