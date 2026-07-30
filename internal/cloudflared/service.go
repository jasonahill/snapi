// Package cloudflared models remotely managed Cloudflare Tunnel processes
// supervised by the host operating system through SNAPI.
package cloudflared

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/authenticity-labs/snapi/internal/reference"
	"github.com/authenticity-labs/snapi/internal/registration"
)

const resourceKind = "tunnel"

type Record struct {
	Reference string                `json:"reference"`
	Name      string                `json:"name"`
	TokenFile string                `json:"tokenFile"`
	Provider  registration.Provider `json:"provider"`
}

type Store struct{ Root string }

// ParseReference recognises the tunnel resource selector. The grammar is
//
//	snapi cloudflare:tunnel <name> <action>
//
// so the selector names the *kind* of resource and the name is a separate
// argument. It previously encoded both -- cloudflare:<name>.tunnel -- which
// made the reference a compound string callers had to assemble, and read
// backwards against every other command in the CLI.
func ParseReference(value string) error {
	const prefix = "cloudflare:"
	lowered := strings.ToLower(strings.TrimSpace(value))
	if !strings.HasPrefix(lowered, prefix) {
		return fmt.Errorf("invalid Cloudflare reference %q", value)
	}
	resource := strings.TrimSpace(lowered[len(prefix):])
	if resource != resourceKind {
		return fmt.Errorf("invalid Cloudflare reference %q: expected cloudflare:%s", value, resourceKind)
	}
	return nil
}

// ParseName validates the tunnel name supplied as its own argument.
func ParseName(value string) (string, error) {
	return reference.NormalizeName("Cloudflare tunnel name", value)
}

func Reference(name string) string { return "cloudflare:" + resourceKind + " " + name }

func (s Store) Path(name string) string {
	return filepath.Join(s.Root, "cloudflared", "registrations", name+".json")
}

func (s Store) TokenPath(name string) string {
	return filepath.Join(s.Root, "secrets", "cloudflare", "tunnels", name+".token")
}

func (s Store) Exists(name string) (bool, error) {
	_, err := os.Stat(s.Path(name))
	if err == nil {
		return true, nil
	}
	if errors.Is(err, os.ErrNotExist) {
		return false, nil
	}
	return false, err
}

func (s Store) Load(name string) (Record, error) {
	data, err := os.ReadFile(s.Path(name))
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return Record{}, fmt.Errorf("%s is not registered", Reference(name))
		}
		return Record{}, err
	}
	var record Record
	if err := json.Unmarshal(data, &record); err != nil {
		return Record{}, fmt.Errorf("decode %s registration: %w", Reference(name), err)
	}
	if record.Name != name || record.Reference != Reference(name) {
		return Record{}, fmt.Errorf("registration record does not match %s", Reference(name))
	}
	return record, nil
}

func (s Store) Save(record Record) error {
	if err := ParseReference(referenceSelector(record.Reference)); err != nil {
		return err
	}
	if record.Name == "" || record.Provider.Kind == "" || record.Provider.Label == "" || record.Provider.Unit == "" {
		return fmt.Errorf("registration record does not match %s", record.Reference)
	}
	data, err := json.MarshalIndent(record, "", "  ")
	if err != nil {
		return err
	}
	return atomicWrite(s.Path(record.Name), append(data, '\n'), 0o600)
}

func (s Store) Remove(name string) error {
	err := os.Remove(s.Path(name))
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	return err
}

func (s Store) List() ([]Record, error) {
	paths, err := filepath.Glob(filepath.Join(s.Root, "cloudflared", "registrations", "*.json"))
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
			return nil, fmt.Errorf("decode Cloudflare tunnel registration %s: %w", path, err)
		}
		records = append(records, record)
	}
	sort.Slice(records, func(i, j int) bool { return records[i].Reference < records[j].Reference })
	return records, nil
}

func (s Store) InstallToken(name string, source io.Reader) (string, error) {
	token, err := io.ReadAll(io.LimitReader(source, 64*1024))
	if err != nil {
		return "", err
	}
	token = []byte(strings.TrimSpace(string(token)))
	if len(token) == 0 {
		return "", fmt.Errorf("Cloudflare tunnel token is empty")
	}
	path := s.TokenPath(name)
	if err := atomicWrite(path, append(token, '\n'), 0o600); err != nil {
		return "", err
	}
	return path, nil
}

func (s Store) RemoveToken(name string) error {
	err := os.Remove(s.TokenPath(name))
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	return err
}

func (r Record) SupervisorRecord() (registration.Record, error) {
	if _, err := reference.NormalizeName("Cloudflare tunnel name", r.Name); err != nil {
		return registration.Record{}, err
	}
	return registration.Record{
		Reference: r.Reference,
		Provider:  r.Provider,
	}, nil
}

func Spec(name, executable, tokenFile string) (registration.Spec, error) {
	name, err := reference.NormalizeName("Cloudflare tunnel name", name)
	if err != nil {
		return registration.Spec{}, err
	}
	return registration.Spec{
		PublicReference:  Reference(name),
		ServiceLabel:     "snapi.cloudflare." + resourceKind + "." + name,
		RuntimeName:      "cloudflare." + resourceKind + "." + name,
		Executable:       executable,
		Arguments:        []string{"tunnel", "run", "--token-file", tokenFile},
		WorkingDirectory: filepath.Dir(tokenFile),
		Environment:      map[string]string{},
	}, nil
}

func atomicWrite(path string, data []byte, mode os.FileMode) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	temp, err := os.CreateTemp(filepath.Dir(path), "."+filepath.Base(path)+".tmp-*")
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

// referenceSelector returns just the "cloudflare:tunnel" selector from a stored
// reference, which is "cloudflare:tunnel <name>".
func referenceSelector(value string) string {
	if i := strings.IndexByte(value, ' '); i >= 0 {
		return value[:i]
	}
	return value
}
