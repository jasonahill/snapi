package sshconfig

import (
	"bufio"
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

type Identity struct {
	PrivateKeyPath string
	PublicKeyPath  string
}

func ResolveIdentity(ctx context.Context, target string) (Identity, func(), error) {
	command := exec.CommandContext(ctx, "ssh", "-G", target)
	command.Env = os.Environ()

	output, err := command.Output()
	if err != nil {
		return Identity{}, func() {}, fmt.Errorf("resolve SSH configuration: %w", err)
	}

	privateKeyPath := ""
	scanner := bufio.NewScanner(bytes.NewReader(output))
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		key, value, found := strings.Cut(line, " ")
		if !found || key != "identityfile" {
			continue
		}

		candidate := strings.TrimSpace(value)
		if strings.HasPrefix(candidate, "~/") {
			home, _ := os.UserHomeDir()
			candidate = filepath.Join(home, strings.TrimPrefix(candidate, "~/"))
		}

		if info, err := os.Stat(candidate); err == nil && !info.IsDir() {
			privateKeyPath = candidate
			break
		}
	}

	if privateKeyPath == "" {
		return Identity{}, func() {}, fmt.Errorf("SSH profile %q has no usable IdentityFile", target)
	}

	for _, candidate := range []string{
		privateKeyPath + ".pub",
		strings.TrimSuffix(privateKeyPath, filepath.Ext(privateKeyPath)) + ".pub",
	} {
		if info, err := os.Stat(candidate); err == nil && !info.IsDir() {
			return Identity{
				PrivateKeyPath: privateKeyPath,
				PublicKeyPath:  candidate,
			}, func() {}, nil
		}
	}

	keygen := exec.CommandContext(ctx, "ssh-keygen", "-y", "-f", privateKeyPath)
	keygen.Env = os.Environ()

	tty, ttyErr := os.OpenFile("/dev/tty", os.O_RDWR, 0)
	if ttyErr == nil {
		defer tty.Close()
		keygen.Stdin = tty
		keygen.Stderr = tty
	}

	publicKey, err := keygen.Output()
	if err != nil {
		return Identity{}, func() {}, fmt.Errorf("derive public key: %w", err)
	}

	file, err := os.CreateTemp("", "snapi-public-key-*.pub")
	if err != nil {
		return Identity{}, func() {}, err
	}

	path := file.Name()
	cleanup := func() {
		_ = os.Remove(path)
	}

	if err := file.Chmod(0o600); err != nil {
		_ = file.Close()
		cleanup()
		return Identity{}, func() {}, err
	}

	if _, err := file.Write(bytes.TrimSpace(publicKey)); err != nil {
		_ = file.Close()
		cleanup()
		return Identity{}, func() {}, err
	}
	if _, err := file.WriteString("\n"); err != nil {
		_ = file.Close()
		cleanup()
		return Identity{}, func() {}, err
	}
	if err := file.Close(); err != nil {
		cleanup()
		return Identity{}, func() {}, err
	}

	return Identity{
		PrivateKeyPath: privateKeyPath,
		PublicKeyPath:  path,
	}, cleanup, nil
}
