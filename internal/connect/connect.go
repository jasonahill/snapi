package connect

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"

	"github.com/authenticity-labs/snapi/internal/model"
)

func Launch(
	ctx context.Context,
	object model.Object,
	logicalTarget string,
	flavor string,
	stdin io.Reader,
	stdout io.Writer,
	stderr io.Writer,
) error {
	if flavor == "" {
		flavor = "eice"
	}
	if flavor != "eice" {
		return fmt.Errorf("unsupported connect flavor %q", flavor)
	}

	sshPath, err := exec.LookPath("ssh")
	if err != nil {
		return errors.New("OpenSSH client was not found in PATH")
	}

	snapPath, err := os.Executable()
	if err != nil {
		return fmt.Errorf("resolve SNAP executable: %w", err)
	}

	proxyCommand := strings.Join([]string{
		shellQuote(snapPath),
		"_transport",
		shellQuote(logicalTarget),
		"connect",
		"--flavor",
		shellQuote(flavor),
		"--port",
		"%p",
		"--user",
		"%r",
	}, " ")

	command := exec.CommandContext(
		ctx,
		sshPath,
		"-o", "HostName=localhost",
		"-o", "HostKeyAlias="+logicalTarget,
		"-o", "ProxyCommand="+proxyCommand,
		logicalTarget,
	)
	command.Stdin = stdin
	command.Stdout = stdout
	command.Stderr = stderr
	command.Env = os.Environ()

	if err := command.Run(); err != nil {
		var exitError *exec.ExitError
		if errors.As(err, &exitError) {
			return fmt.Errorf("connect exited with status %d", exitError.ExitCode())
		}
		return err
	}
	return nil
}

func shellQuote(value string) string {
	return "'" + strings.ReplaceAll(value, "'", "'\"'\"'") + "'"
}
