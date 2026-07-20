package launcher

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

func Connect(ctx context.Context, object model.Object, rawTarget, flavor string, stdin io.Reader, stdout, stderr io.Writer) error {
	if flavor == "" {
		flavor = "eice"
	}
	if flavor != "eice" {
		return fmt.Errorf("connect flavor %q is not supported", flavor)
	}
	if object.Status != "running" {
		return fmt.Errorf("%s is %s, not running", rawTarget, object.Status)
	}

	sshPath, err := exec.LookPath("ssh")
	if err != nil {
		return errors.New("OpenSSH client was not found in PATH")
	}
	snapiPath, err := os.Executable()
	if err != nil {
		return err
	}
	proxyCommand := strings.Join([]string{
		shellQuote(snapiPath), "_transport", shellQuote(rawTarget), "connect", "--flavor", shellQuote(flavor), "--port", "%p", "--user", "%r",
	}, " ")
	args := []string{
		"-o", "HostName=localhost",
		"-o", "HostKeyAlias=" + rawTarget,
		"-o", "ProxyCommand=" + proxyCommand,
		rawTarget,
	}
	cmd := exec.CommandContext(ctx, sshPath, args...)
	cmd.Stdin = stdin
	cmd.Stdout = stdout
	cmd.Stderr = stderr
	cmd.Env = os.Environ()
	if err := cmd.Run(); err != nil {
		var exitErr *exec.ExitError
		if errors.As(err, &exitErr) {
			return fmt.Errorf("connect exited with status %d", exitErr.ExitCode())
		}
		return err
	}
	return nil
}

func shellQuote(value string) string { return "'" + strings.ReplaceAll(value, "'", "'\"'\"'") + "'" }
