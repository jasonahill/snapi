package amazon

import (
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"

	"github.com/authenticity-labs/snapi/internal/model"
)

func Connect(
	ctx context.Context,
	object model.Object,
	user string,
	publicKeyPath string,
	port uint16,
	stdin io.Reader,
	stdout io.Writer,
	stderr io.Writer,
) error {
	if err := ensureRunning(ctx, object); err != nil {
		return err
	}

	if _, err := runAWS(
		ctx,
		appendProfile(object.Profile,
			"ec2-instance-connect", "send-ssh-public-key",
			"--region", object.Region,
			"--instance-id", object.Reference,
			"--availability-zone", object.Zone,
			"--instance-os-user", user,
			"--ssh-public-key", "file://"+publicKeyPath,
		)...,
	); err != nil {
		return fmt.Errorf("publish SSH public key: %w", err)
	}

	args := appendProfile(
		object.Profile,
		"ec2-instance-connect", "open-tunnel",
		"--region", object.Region,
		"--instance-id", object.Reference,
		"--remote-port", fmt.Sprintf("%d", port),
	)
	command := exec.CommandContext(
		ctx,
		"aws",
		args...,
	)
	command.Stdin = stdin
	command.Stdout = stdout
	command.Stderr = stderr
	command.Env = os.Environ()

	if err := command.Run(); err != nil {
		return fmt.Errorf("open EICE tunnel: %w", err)
	}
	return nil
}

func ensureRunning(ctx context.Context, object model.Object) error {
	status, err := instanceStatus(ctx, object)
	if err != nil {
		return fmt.Errorf("verify instance status: %w", err)
	}
	if status.State != "running" {
		return fmt.Errorf("instance %q is %s", object.ID, status.State)
	}
	return nil
}

func appendProfile(profile string, args ...string) []string {
	if profile == "" {
		return args
	}
	return append([]string{"--profile", profile}, args...)
}
