package sshconfig

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"os/user"
	"path/filepath"
	"strings"
)

type Identity struct {
	PrivateKeyPath string
	PublicKeyPath  string
}

func ResolveIdentity(ctx context.Context, target string) (Identity, func(), error) {
	privateKeyPath, err := resolvePrivateKeyPath(ctx, target)
	if err != nil {
		return Identity{}, func() {}, err
	}

	publicKeyPath, cleanup, err := resolvePublicKeyPath(ctx, privateKeyPath)
	if err != nil {
		return Identity{}, func() {}, err
	}

	return Identity{
		PrivateKeyPath: privateKeyPath,
		PublicKeyPath:  publicKeyPath,
	}, cleanup, nil
}

func resolvePrivateKeyPath(ctx context.Context, target string) (string, error) {
	if _, err := exec.LookPath("ssh"); err != nil {
		return "", errors.New("OpenSSH client was not found in PATH")
	}

	command := exec.CommandContext(ctx, "ssh", "-G", target)
	command.Env = os.Environ()

	output, err := command.Output()
	if err != nil {
		return "", fmt.Errorf("resolve SSH configuration for %q: %w", target, err)
	}

	var candidates []string
	scanner := bufio.NewScanner(bytes.NewReader(output))

	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		key, value, found := strings.Cut(line, " ")
		if !found || key != "identityfile" {
			continue
		}

		expanded, err := expandIdentityPath(strings.TrimSpace(value))
		if err != nil {
			return "", err
		}
		candidates = append(candidates, expanded)
	}

	if err := scanner.Err(); err != nil {
		return "", fmt.Errorf("parse SSH configuration: %w", err)
	}

	for _, candidate := range candidates {
		if fileExists(candidate) {
			return candidate, nil
		}
	}

	if len(candidates) == 0 {
		return "", fmt.Errorf("SSH profile %q does not resolve an IdentityFile", target)
	}

	return "", fmt.Errorf(
		"none of the IdentityFile paths resolved for %q exist: %s",
		target,
		strings.Join(candidates, ", "),
	)
}

func resolvePublicKeyPath(ctx context.Context, privateKeyPath string) (string, func(), error) {
	candidates := []string{
		privateKeyPath + ".pub",
		strings.TrimSuffix(privateKeyPath, filepath.Ext(privateKeyPath)) + ".pub",
	}

	for _, candidate := range unique(candidates) {
		if fileExists(candidate) {
			return candidate, func() {}, nil
		}
	}

	if _, err := exec.LookPath("ssh-keygen"); err != nil {
		return "", func() {}, fmt.Errorf(
			"public key not found beside %s and ssh-keygen is unavailable",
			privateKeyPath,
		)
	}

	publicKey, err := derivePublicKey(ctx, privateKeyPath)
	if err != nil {
		return "", func() {}, fmt.Errorf(
			"public key not found beside %s and could not be derived: %w",
			privateKeyPath,
			err,
		)
	}

	file, err := os.CreateTemp("", "snapi-ssh-public-key-*.pub")
	if err != nil {
		return "", func() {}, fmt.Errorf("create temporary public key: %w", err)
	}

	path := file.Name()
	cleanup := func() {
		_ = os.Remove(path)
	}

	if err := file.Chmod(0o600); err != nil {
		_ = file.Close()
		cleanup()
		return "", func() {}, fmt.Errorf("protect temporary public key: %w", err)
	}

	if _, err := file.Write(publicKey); err != nil {
		_ = file.Close()
		cleanup()
		return "", func() {}, fmt.Errorf("write temporary public key: %w", err)
	}

	if len(publicKey) == 0 || publicKey[len(publicKey)-1] != '\n' {
		if _, err := file.WriteString("\n"); err != nil {
			_ = file.Close()
			cleanup()
			return "", func() {}, fmt.Errorf("finish temporary public key: %w", err)
		}
	}

	if err := file.Close(); err != nil {
		cleanup()
		return "", func() {}, fmt.Errorf("close temporary public key: %w", err)
	}

	return path, cleanup, nil
}

func derivePublicKey(ctx context.Context, privateKeyPath string) ([]byte, error) {
	command := exec.CommandContext(ctx, "ssh-keygen", "-y", "-f", privateKeyPath)
	command.Env = os.Environ()

	// If the key is encrypted, ssh-keygen may need a passphrase. Use the
	// controlling terminal instead of snapi's stdin/stdout, which belong to
	// the SSH proxy byte stream.
	tty, err := os.OpenFile("/dev/tty", os.O_RDWR, 0)
	if err == nil {
		defer tty.Close()
		command.Stdin = tty
		command.Stderr = tty
	}

	output, err := command.Output()
	if err != nil {
		return nil, err
	}

	return bytes.TrimSpace(output), nil
}

func expandIdentityPath(value string) (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("resolve home directory: %w", err)
	}

	currentUser, err := user.Current()
	if err != nil {
		return "", fmt.Errorf("resolve current user: %w", err)
	}

	host, _ := os.Hostname()

	replacer := strings.NewReplacer(
		"%d", home,
		"%u", currentUser.Username,
		"%l", host,
	)

	value = replacer.Replace(value)

	if value == "~" {
		return home, nil
	}
	if strings.HasPrefix(value, "~/") {
		return filepath.Join(home, strings.TrimPrefix(value, "~/")), nil
	}

	return value, nil
}

func fileExists(path string) bool {
	info, err := os.Stat(path)
	return err == nil && !info.IsDir()
}

func unique(values []string) []string {
	seen := make(map[string]struct{}, len(values))
	result := make([]string, 0, len(values))

	for _, value := range values {
		if _, ok := seen[value]; ok {
			continue
		}
		seen[value] = struct{}{}
		result = append(result, value)
	}

	return result
}
