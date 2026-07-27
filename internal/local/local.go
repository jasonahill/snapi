package local

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"

	"github.com/authenticity-labs/snapi/internal/registration"
)

type Status struct {
	Registered bool   `json:"registered"`
	Loaded     bool   `json:"loaded"`
	Running    bool   `json:"running"`
	PID        int    `json:"pid,omitempty"`
	ExitStatus *int   `json:"exitStatus,omitempty"`
	Label      string `json:"label"`
	Reference  string `json:"reference"`
}

type LogOptions struct {
	Follow bool
	Output io.Writer
}

// Provider supervises local instances. Register takes a Spec -- the inputs
// needed to write a unit file -- and returns the minimal Record worth keeping.
// Every other method operates on that Record alone, so a supervisor never
// depends on cached copies of what its own unit file already states.
type Provider interface {
	Register(context.Context, registration.Spec) (registration.Record, error)
	Unregister(context.Context, registration.Record) error
	Start(context.Context, registration.Record) error
	Stop(context.Context, registration.Record) error
	Restart(context.Context, registration.Record) error
	Status(context.Context, registration.Record) (*Status, error)
	Logs(context.Context, registration.Record, LogOptions) error
}

// ExecRunner runs a supervisor command. Shared by every provider so failure
// reporting is identical across platforms: the command line plus whatever the
// tool wrote to stderr, which is where launchctl, systemctl, and schtasks all
// put the reason.
type ExecRunner struct{}

func (ExecRunner) Run(ctx context.Context, name string, args ...string) ([]byte, error) {
	command := exec.CommandContext(ctx, name, args...)
	command.Env = os.Environ()
	var stdout, stderr bytes.Buffer
	command.Stdout = &stdout
	command.Stderr = &stderr
	if err := command.Run(); err != nil {
		message := strings.TrimSpace(stderr.String())
		if message == "" {
			message = err.Error()
		}
		return nil, fmt.Errorf("%s %s: %s", name, strings.Join(args, " "), message)
	}
	return stdout.Bytes(), nil
}
