package registration

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"

	"github.com/authenticity-labs/snapi/internal/reference"
)

// Provider is the handle a platform supervisor needs to act on an already
// registered instance: which supervisor owns it, the domain it lives in, the
// label it answers to, and the unit file backing it. Nothing more is persisted,
// because nothing more is needed to start, stop, inspect, or remove it.
type Provider struct {
	Kind         string `json:"kind"`             // launchd | systemd | schtasks
	Domain       string `json:"domain,omitempty"` // launchd: gui/<uid>
	Label        string `json:"label"`
	Unit         string `json:"unit"` // plist, .service, or task path
	RuntimeAlias string `json:"runtimeAlias,omitempty"`
}

// Record is the persisted registration. It deliberately holds only the
// identity and the supervisor handle.
//
// The executable, arguments, and working directory are inputs to *writing* the
// unit file, not to operating the instance afterwards -- the supervisor already
// has them baked into the unit it owns. Caching a second copy would let the
// cache and the unit disagree about what a service actually runs, and the cache
// would silently win the next time anyone read it. Re-registering re-derives
// them from the runtime path.
type Record struct {
	Reference string                   `json:"reference"`
	Server    reference.LocalReference `json:"server"`
	Provider  Provider                 `json:"provider"`
}

// Spec is the input to supervisor registration: everything required to write a
// unit file, none of which is persisted afterwards. Server is populated for a
// local server; other supervised resource types provide explicit public
// reference, label, and runtime identity values.
type Spec struct {
	Server           reference.LocalReference
	PublicReference  string
	ServiceLabel     string
	RuntimeName      string
	Executable       string
	Arguments        []string
	WorkingDirectory string
	// Environment contains only values explicitly handed to the supervised
	// process. A supervised agent inherits nothing else.
	Environment map[string]string
}

// Reference returns the spec's canonical public reference.
func (s Spec) Reference() string {
	if s.PublicReference != "" {
		return s.PublicReference
	}
	return s.Server.String()
}

// Label returns an explicit supervisor label or the provider's default.
func (s Spec) Label(defaultLabel string) string {
	if s.ServiceLabel != "" {
		return s.ServiceLabel
	}
	return defaultLabel
}

// RuntimeIdentity returns the safe filename identity used for runtime aliases
// and supervisor definition state.
func (s Spec) RuntimeIdentity() string {
	if s.RuntimeName != "" {
		return s.RuntimeName
	}
	return s.Server.Identity()
}

type Store struct{ Root string }

func DefaultRoot() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, ".cache", "snapi"), nil
}

func DefaultStore() (Store, error) {
	root, err := DefaultRoot()
	return Store{Root: root}, err
}

func (s Store) Path(ref reference.LocalReference) string {
	return filepath.Join(s.Root, "registrations", ref.Identity()+".json")
}

func (s Store) Exists(ref reference.LocalReference) (bool, error) {
	_, err := os.Stat(s.Path(ref))
	if err == nil {
		return true, nil
	}
	if errors.Is(err, os.ErrNotExist) {
		return false, nil
	}
	return false, err
}

func (s Store) Load(ref reference.LocalReference) (Record, error) {
	data, err := os.ReadFile(s.Path(ref))
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return Record{}, fmt.Errorf("%s is not registered", ref.String())
		}
		return Record{}, err
	}
	var record Record
	if err := json.Unmarshal(data, &record); err != nil {
		return Record{}, fmt.Errorf("decode registration for %s: %w", ref, err)
	}
	if record.Reference != ref.String() || record.Server != ref {
		return Record{}, fmt.Errorf("registration record does not match %s", ref)
	}
	return record, nil
}

func (s Store) Save(record Record) error {
	if err := record.Server.Validate(); err != nil {
		return err
	}
	if record.Reference != record.Server.String() {
		return fmt.Errorf("registration reference does not match server identity")
	}
	data, err := json.MarshalIndent(record, "", "  ")
	if err != nil {
		return err
	}
	return atomicWrite(s.Path(record.Server), append(data, '\n'), 0o600)
}

func (s Store) Remove(ref reference.LocalReference) error {
	err := os.Remove(s.Path(ref))
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	return err
}

func (s Store) List() ([]Record, error) {
	paths, err := filepath.Glob(filepath.Join(s.Root, "registrations", "*.json"))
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
			return nil, fmt.Errorf("decode registration %s: %w", path, err)
		}
		records = append(records, record)
	}
	sort.Slice(records, func(i, j int) bool { return records[i].Reference < records[j].Reference })
	return records, nil
}

func atomicWrite(path string, data []byte, mode os.FileMode) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	temp, err := os.CreateTemp(filepath.Dir(path), ".registration-*.tmp")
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
