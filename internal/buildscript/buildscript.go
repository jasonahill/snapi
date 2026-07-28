package buildscript

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/authenticity-labs/snapi/internal/reference"
)

type Record struct {
	Reference  string                        `json:"reference"`
	Server     reference.LocalBuildReference `json:"server"`
	Target     string                        `json:"target"`
	ScriptPath string                        `json:"scriptPath"`
	UpdatedAt  time.Time                     `json:"updatedAt"`
}

type Store struct{ Root string }

var ErrNotConfigured = errors.New("build script is not configured")

func (s Store) Path(ref reference.LocalBuildReference, target string) string {
	return filepath.Join(s.Root, "builds", ref.Identity(), target+".json")
}

func (s Store) Load(ref reference.LocalBuildReference, target string) (Record, error) {
	target, err := NormalizeTarget(target)
	if err != nil {
		return Record{}, err
	}
	data, err := os.ReadFile(s.Path(ref, target))
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return Record{}, fmt.Errorf("%w for %s", ErrNotConfigured, ref)
		}
		return Record{}, err
	}
	var record Record
	if err := json.Unmarshal(data, &record); err != nil {
		return Record{}, fmt.Errorf("decode build configuration for %s: %w", ref, err)
	}
	if record.Reference != ref.String() || record.Server != ref || record.Target != target {
		return Record{}, fmt.Errorf("cached build configuration does not match %s target %s", ref, target)
	}
	if _, err := ValidatePath(record.ScriptPath); err != nil {
		return Record{}, fmt.Errorf("cached build script for %s: %w", ref, err)
	}
	return record, nil
}

func (s Store) Save(ref reference.LocalBuildReference, target, path string) (Record, error) {
	target, err := NormalizeTarget(target)
	if err != nil {
		return Record{}, err
	}
	validated, err := ValidatePath(path)
	if err != nil {
		return Record{}, err
	}
	record := Record{
		Reference:  ref.String(),
		Server:     ref,
		Target:     target,
		ScriptPath: validated,
		UpdatedAt:  time.Now().UTC(),
	}
	data, err := json.MarshalIndent(record, "", "  ")
	if err != nil {
		return Record{}, err
	}
	if err := atomicWrite(s.Path(ref, target), append(data, '\n'), 0o600); err != nil {
		return Record{}, err
	}
	return record, nil
}

func (s Store) List() ([]Record, error) {
	paths, err := filepath.Glob(filepath.Join(s.Root, "builds", "*", "*.json"))
	if err != nil {
		return nil, err
	}
	records := make([]Record, 0, len(paths))
	for _, path := range paths {
		data, err := os.ReadFile(path)
		if err != nil {
			return nil, err
		}
		var record Record
		if err := json.Unmarshal(data, &record); err != nil {
			return nil, fmt.Errorf("decode build configuration %s: %w", path, err)
		}
		records = append(records, record)
	}
	sort.Slice(records, func(i, j int) bool { return records[i].Reference < records[j].Reference })
	return records, nil
}

func NormalizeTarget(value string) (string, error) {
	if strings.TrimSpace(value) == "" {
		return "default", nil
	}
	return reference.NormalizeName("build target", value)
}

func ValidatePath(value string) (string, error) {
	if value == "" {
		return "", fmt.Errorf("build script path cannot be empty")
	}
	if !filepath.IsAbs(value) {
		return "", fmt.Errorf("build script path must be absolute: %q", value)
	}
	path := filepath.Clean(value)
	info, err := os.Stat(path)
	if err != nil {
		return "", fmt.Errorf("build script %q: %w", path, err)
	}
	if !info.Mode().IsRegular() {
		return "", fmt.Errorf("build script %q is not a regular file", path)
	}
	if info.Mode().Perm()&0o111 == 0 {
		return "", fmt.Errorf("build script %q is not executable", path)
	}
	return path, nil
}

type Runner interface {
	Run(context.Context, Record, io.Reader, io.Writer, io.Writer) error
}

type ExecRunner struct{}

func (ExecRunner) Run(ctx context.Context, record Record, stdin io.Reader, stdout, stderr io.Writer) error {
	command := exec.CommandContext(ctx, record.ScriptPath)
	command.Dir = filepath.Dir(record.ScriptPath)
	command.Env = os.Environ()
	command.Stdin = stdin
	command.Stdout = stdout
	command.Stderr = stderr
	if err := command.Run(); err != nil {
		return fmt.Errorf("build %s target %s: %w", record.Reference, record.Target, err)
	}
	return nil
}

func atomicWrite(path string, data []byte, mode os.FileMode) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	temp, err := os.CreateTemp(filepath.Dir(path), ".build-*.tmp")
	if err != nil {
		return err
	}
	name := temp.Name()
	defer os.Remove(name)
	if err := temp.Chmod(mode); err != nil {
		_ = temp.Close()
		return err
	}
	if _, err := temp.Write(data); err != nil {
		_ = temp.Close()
		return err
	}
	if err := temp.Sync(); err != nil {
		_ = temp.Close()
		return err
	}
	if err := temp.Close(); err != nil {
		return err
	}
	return os.Rename(name, path)
}
