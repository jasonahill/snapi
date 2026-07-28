package cloudflare

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/authenticity-labs/snapi/internal/cache"
)

func runWrangler(ctx context.Context, arguments ...string) ([]byte, error) {
	command := exec.CommandContext(ctx, "wrangler", arguments...)
	command.Env = wranglerEnv()

	var stdout bytes.Buffer
	var stderr bytes.Buffer
	command.Stdout = &stdout
	command.Stderr = &stderr

	if err := command.Run(); err != nil {
		message := strings.TrimSpace(stderr.String())
		if message == "" {
			message = err.Error()
		}
		return nil, errors.New(message)
	}
	return stdout.Bytes(), nil
}

func wranglerEnv() []string {
	env := os.Environ()
	if _, ok := lookupEnv(env, "WRANGLER_LOG_PATH"); ok {
		return env
	}

	path, err := cache.Path("cloudflare", "wrangler.log")
	if err != nil {
		return env
	}
	_ = os.MkdirAll(filepath.Dir(path), 0o700)
	return append(env, fmt.Sprintf("WRANGLER_LOG_PATH=%s", path))
}

func lookupEnv(env []string, name string) (string, bool) {
	prefix := name + "="
	for _, value := range env {
		if strings.HasPrefix(value, prefix) {
			return strings.TrimPrefix(value, prefix), true
		}
	}
	return "", false
}
