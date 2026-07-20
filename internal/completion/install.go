package completion

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/authenticity-labs/snapi/internal/cache"
)

const beginMarker = "# >>> snapi completion >>>"
const endMarker = "# <<< snapi completion <<<"

type State struct {
	Shell       string    `json:"shell"`
	Status      string    `json:"status"`
	InstalledAt time.Time `json:"installed_at"`
	Script      string    `json:"script"`
	Profile     string    `json:"profile,omitempty"`
}

func EnsureInstalled() error {
	strategy := Detect()
	if strategy == nil {
		return nil
	}

	home, err := os.UserHomeDir()
	if err != nil {
		return err
	}

	statePath, err := cache.Path("completion", "state.json")
	if err != nil {
		return err
	}

	if current, err := loadState(statePath); err == nil &&
		current.Status == "installed" &&
		current.Shell == strategy.Name() &&
		fileExists(current.Script) {
		return nil
	}

	scriptPath := strategy.ScriptPath(home)
	if err := os.MkdirAll(filepath.Dir(scriptPath), 0o700); err != nil {
		return err
	}
	if err := atomicWrite(scriptPath, []byte(strategy.Script()), 0o600); err != nil {
		return err
	}

	profilePath := strategy.ProfilePath(home)
	if profilePath != "" {
		if err := injectManagedBlock(profilePath, strategy.ManagedBlock(scriptPath)); err != nil {
			return err
		}
	}

	state := State{
		Shell:       strategy.Name(),
		Status:      "installed",
		InstalledAt: time.Now().UTC(),
		Script:      scriptPath,
		Profile:     profilePath,
	}

	data, err := json.MarshalIndent(state, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')

	if err := os.MkdirAll(filepath.Dir(statePath), 0o700); err != nil {
		return err
	}

	return atomicWrite(statePath, data, 0o600)
}

func injectManagedBlock(profilePath, block string) error {
	data, err := os.ReadFile(profilePath)
	if err != nil && !os.IsNotExist(err) {
		return err
	}

	content := string(data)
	start := strings.Index(content, beginMarker)
	end := strings.Index(content, endMarker)

	switch {
	case start >= 0 && end >= 0 && end > start:
		end += len(endMarker)
		content = content[:start] + strings.TrimSpace(block) + content[end:]
	case start >= 0 || end >= 0:
		return fmt.Errorf("malformed snapi completion block in %s", profilePath)
	default:
		if content != "" && !strings.HasSuffix(content, "\n") {
			content += "\n"
		}
		if content != "" {
			content += "\n"
		}
		content += block
	}

	if info, err := os.Stat(profilePath); err == nil {
		backup := fmt.Sprintf("%s.snapi-backup-%d", profilePath, time.Now().Unix())
		if err := os.WriteFile(backup, data, info.Mode().Perm()); err != nil {
			return err
		}
	}

	return atomicWrite(profilePath, []byte(content), 0o600)
}

func loadState(path string) (State, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return State{}, err
	}

	var state State
	if err := json.Unmarshal(data, &state); err != nil {
		return State{}, err
	}
	return state, nil
}

func atomicWrite(path string, data []byte, mode os.FileMode) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}

	temp, err := os.CreateTemp(filepath.Dir(path), filepath.Base(path)+".tmp-*")
	if err != nil {
		return err
	}
	tempName := temp.Name()
	defer os.Remove(tempName)

	if err := temp.Chmod(mode); err != nil {
		_ = temp.Close()
		return err
	}
	if _, err := temp.Write(data); err != nil {
		_ = temp.Close()
		return err
	}
	if err := temp.Close(); err != nil {
		return err
	}

	return os.Rename(tempName, path)
}

func fileExists(path string) bool {
	info, err := os.Stat(path)
	return err == nil && !info.IsDir()
}
