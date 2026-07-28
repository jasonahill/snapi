package platformauth

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/authenticity-labs/snapi/internal/registration"
)

type Credentials struct {
	Registry     string    `json:"registry"`
	ClientID     string    `json:"clientId"`
	AccessToken  string    `json:"accessToken"`
	RefreshToken string    `json:"refreshToken"`
	TokenType    string    `json:"tokenType"`
	Scope        string    `json:"scope"`
	ExpiresAt    time.Time `json:"expiresAt"`
	SessionID    string    `json:"sessionId,omitempty"`
	PrivateKey   string    `json:"privateKey"`
	AuthorizedAt time.Time `json:"authorizedAt"`
}

type Store struct{ Root string }

func DefaultStore() (Store, error) {
	root, err := registration.DefaultRoot()
	return Store{Root: root}, err
}

func (s Store) Path(registry string) (string, error) {
	parsed, err := url.Parse(registry)
	if err != nil || parsed.Host == "" {
		return "", fmt.Errorf("registry must be an absolute URL")
	}
	name := strings.ReplaceAll(strings.ToLower(parsed.Host), ":", "-")
	return filepath.Join(s.Root, "credentials", name+".json"), nil
}

func (s Store) Save(credentials Credentials) error {
	path, err := s.Path(credentials.Registry)
	if err != nil {
		return err
	}
	data, err := json.MarshalIndent(credentials, "", "  ")
	if err != nil {
		return err
	}
	return atomicWrite(path, append(data, '\n'), 0o600)
}

func (s Store) Load(registry string) (Credentials, error) {
	path, err := s.Path(registry)
	if err != nil {
		return Credentials{}, err
	}
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return Credentials{}, fmt.Errorf("SNAPI is not logged on to %s", registry)
	}
	if err != nil {
		return Credentials{}, err
	}
	var credentials Credentials
	if err := json.Unmarshal(data, &credentials); err != nil {
		return Credentials{}, fmt.Errorf("decode SNAPI credentials: %w", err)
	}
	return credentials, nil
}

func (s Store) Remove(registry string) error {
	path, err := s.Path(registry)
	if err != nil {
		return err
	}
	err = os.Remove(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	return err
}

func atomicWrite(path string, data []byte, mode os.FileMode) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	temp, err := os.CreateTemp(filepath.Dir(path), ".credentials-*.tmp")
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
