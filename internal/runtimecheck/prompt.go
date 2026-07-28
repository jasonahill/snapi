package runtimecheck

import (
	"errors"
	"os"
	"path/filepath"

	"github.com/authenticity-labs/snapi/internal/reference"
)

type PromptState struct {
	Interactive  bool
	Registered   bool
	UnderLaunchd bool
	CI           bool
	Container    bool
	Suppressed   bool
	Dismissed    bool
}

func (s PromptState) Eligible() bool {
	return s.Interactive && !s.Registered && !s.UnderLaunchd && !s.CI && !s.Container && !s.Suppressed && !s.Dismissed
}

type Dismissals struct{ Root string }

func (d Dismissals) path(ref reference.LocalReference) string {
	return filepath.Join(d.Root, "state", "registration-prompts", ref.Identity())
}

func (d Dismissals) IsDismissed(ref reference.LocalReference) (bool, error) {
	_, err := os.Stat(d.path(ref))
	if err == nil {
		return true, nil
	}
	if errors.Is(err, os.ErrNotExist) {
		return false, nil
	}
	return false, err
}

func (d Dismissals) Dismiss(ref reference.LocalReference) error {
	path := d.path(ref)
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	return os.WriteFile(path, []byte("dismissed\n"), 0o600)
}

func (d Dismissals) Clear(ref reference.LocalReference) error {
	err := os.Remove(d.path(ref))
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	return err
}

func IsInteractive(file *os.File) bool {
	info, err := file.Stat()
	return err == nil && info.Mode()&os.ModeCharDevice != 0
}

func InContainer() bool {
	if os.Getenv("container") != "" || os.Getenv("CONTAINER") != "" {
		return true
	}
	_, err := os.Stat("/.dockerenv")
	return err == nil
}
