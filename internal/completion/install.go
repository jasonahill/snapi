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
	Version     string    `json:"version"`
	Status      string    `json:"status"`
	InstalledAt time.Time `json:"installed_at"`
	Script      string    `json:"script"`
	Profile     string    `json:"profile,omitempty"`
}

type InstallResult struct {
	Shell     string
	Version   string
	Changed   bool
	Installed bool
}

func EnsureInstalled() error {
	_, err := EnsureInstalledResult()
	return err
}

func EnsureInstalledResult() (InstallResult, error) {
	strategy := Detect()
	if strategy == nil {
		return InstallResult{}, nil
	}

	home, err := os.UserHomeDir()
	if err != nil {
		return InstallResult{}, err
	}

	statePath, err := cache.Path("completion", "state.json")
	if err != nil {
		return InstallResult{}, err
	}

	current, stateErr := loadState(statePath)
	result := InstallResult{Shell: strategy.Name(), Version: strategy.Version()}

	if stateErr == nil &&
		current.Status == "installed" &&
		current.Shell == strategy.Name() &&
		current.Version == strategy.Version() &&
		fileExists(current.Script) {
		return result, nil
	}

	scriptPath := strategy.ScriptPath(home)
	if err := cache.AtomicWrite(scriptPath, []byte(strategy.Script()), 0o600); err != nil {
		return InstallResult{}, err
	}

	profilePath := strategy.ProfilePath(home)
	if profilePath != "" {
		if err := injectManagedBlock(profilePath, strategy.ManagedBlock(scriptPath)); err != nil {
			return InstallResult{}, err
		}
	}

	state := State{
		Shell:       strategy.Name(),
		Version:     strategy.Version(),
		Status:      "installed",
		InstalledAt: time.Now().UTC(),
		Script:      scriptPath,
		Profile:     profilePath,
	}

	data, err := json.MarshalIndent(state, "", "  ")
	if err != nil {
		return InstallResult{}, err
	}
	data = append(data, '\n')

	if err := cache.AtomicWrite(statePath, data, 0o600); err != nil {
		return InstallResult{}, err
	}

	result.Changed = true
	result.Installed = stateErr != nil || current.Status != "installed" || !fileExists(current.Script)
	return result, nil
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
		return fmt.Errorf("malformed SNAPI completion block in %s", profilePath)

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

	mode := os.FileMode(0o600)
	if info, err := os.Stat(profilePath); err == nil {
		mode = info.Mode().Perm()
	}

	return cache.AtomicWrite(profilePath, []byte(content), mode)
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

func fileExists(path string) bool {
	info, err := os.Stat(path)
	return err == nil && !info.IsDir()
}

var _ = filepath.Separator
