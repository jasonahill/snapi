package cache

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/authenticity-labs/snapi/internal/model"
)

const Freshness = 5 * time.Minute

func Directory() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, ".cache", "snapi"), nil
}

func Load() (model.Cache, error) {
	dir, err := Directory()
	if err != nil {
		return model.Cache{}, err
	}
	data, err := os.ReadFile(filepath.Join(dir, "objects.json"))
	if err != nil {
		return model.Cache{}, err
	}
	var value model.Cache
	if err := json.Unmarshal(data, &value); err != nil {
		return model.Cache{}, err
	}
	return value, nil
}

func Save(value model.Cache) error {
	dir, err := Directory()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	value.GeneratedAt = time.Now().UTC()
	data, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	tmp, err := os.CreateTemp(dir, "objects-*.json")
	if err != nil {
		return err
	}
	name := tmp.Name()
	defer os.Remove(name)
	_ = tmp.Chmod(0o600)
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Rename(name, filepath.Join(dir, "objects.json")); err != nil {
		return fmt.Errorf("replace cache: %w", err)
	}
	return nil
}

func Fresh(value model.Cache) bool {
	return !value.GeneratedAt.IsZero() && time.Since(value.GeneratedAt) <= Freshness
}

func Path(parts ...string) (string, error) {
	directory, err := Directory()
	if err != nil {
		return "", err
	}
	return filepath.Join(append([]string{directory}, parts...)...), nil
}
