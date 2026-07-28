package cloudflare

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
)

var cloudflareAPIBase = "https://api.cloudflare.com"
var cloudflareHTTPClient = &http.Client{Timeout: 15 * time.Second}

func cloudflareRequest(ctx context.Context, path string) ([]byte, error) {
	token, err := cloudflareToken()
	if err != nil {
		return nil, err
	}

	request, err := http.NewRequestWithContext(ctx, http.MethodGet, cloudflareAPIBase+path, nil)
	if err != nil {
		return nil, err
	}
	request.Header.Set("Authorization", "Bearer "+token)
	request.Header.Set("Accept", "application/json")

	response, err := cloudflareHTTPClient.Do(request)
	if err != nil {
		return nil, err
	}
	defer response.Body.Close()

	body, err := io.ReadAll(io.LimitReader(response.Body, 10<<20))
	if err != nil {
		return nil, err
	}
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		return nil, fmt.Errorf("Cloudflare API returned %s", response.Status)
	}
	return body, nil
}

func cloudflareToken() (string, error) {
	for _, name := range []string{"CLOUDFLARE_API_TOKEN", "CF_API_TOKEN"} {
		if value := strings.TrimSpace(os.Getenv(name)); value != "" {
			return value, nil
		}
	}

	for _, path := range wranglerProfilePaths() {
		token, err := readWranglerToken(path)
		if err == nil && token != "" {
			return token, nil
		}
		if err != nil && !errors.Is(err, os.ErrNotExist) {
			return "", err
		}
	}
	return "", errors.New("Cloudflare API token was not found in environment or Wrangler profile")
}

func wranglerProfilePaths() []string {
	var paths []string
	if value := strings.TrimSpace(os.Getenv("WRANGLER_CONFIG_PATH")); value != "" {
		paths = append(paths, value)
	}

	home, err := os.UserHomeDir()
	if err != nil {
		return paths
	}
	paths = append(paths,
		filepath.Join(home, "Library", "Preferences", ".wrangler", "config", "default.toml"),
		filepath.Join(home, ".wrangler", "config", "default.toml"),
		filepath.Join(home, ".config", ".wrangler", "config", "default.toml"),
	)
	return paths
}

func readWranglerToken(path string) (string, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	for _, line := range strings.Split(string(data), "\n") {
		key, value, ok := splitWranglerAssignment(line)
		if !ok {
			continue
		}
		switch key {
		case "oauth_token", "api_token", "token":
			if value != "" {
				return value, nil
			}
		}
	}
	return "", nil
}

func splitWranglerAssignment(line string) (string, string, bool) {
	line = strings.TrimSpace(line)
	if line == "" || strings.HasPrefix(line, "#") {
		return "", "", false
	}
	key, value, ok := strings.Cut(line, "=")
	if !ok {
		return "", "", false
	}
	key = strings.TrimSpace(key)
	value = strings.TrimSpace(value)
	value = strings.Trim(value, `"'`)
	return key, value, key != ""
}

func cloudflareErrorMessages(errors []struct {
	Message string `json:"message"`
}) string {
	var messages []string
	for _, item := range errors {
		if item.Message != "" {
			messages = append(messages, item.Message)
		}
	}
	if len(messages) == 0 {
		return "unknown error"
	}
	return strings.Join(messages, "; ")
}
