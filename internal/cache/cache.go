package cache

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/authenticity-labs/snapi/internal/model"
)

const objectFreshness = 5 * time.Minute

func Directory() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("resolve home directory: %w", err)
	}
	return filepath.Join(home, ".cache", "snapi"), nil
}

func Path(parts ...string) (string, error) {
	directory, err := Directory()
	if err != nil {
		return "", err
	}
	return filepath.Join(append([]string{directory}, parts...)...), nil
}

func SaveNamespaceGraph(graph model.NamespaceGraph) error {
	graph.GeneratedAt = time.Now().UTC()
	return saveJSON("namespaces.json", graph)
}

func SaveProviderGraph(graph model.ProviderGraph) error {
	graph.GeneratedAt = time.Now().UTC()
	return saveJSON("providers.json", graph)
}

func SaveImplementationGraph(graph model.ImplementationGraph) error {
	graph.GeneratedAt = time.Now().UTC()
	if graph.Implementations == nil {
		graph.Implementations = []model.Implementation{}
	}
	return saveJSON("implementations.json", graph)
}

func SaveObjectGraph(graph model.ObjectGraph) error {
	graph.GeneratedAt = time.Now().UTC()
	if graph.Objects == nil {
		graph.Objects = []model.Object{}
	}
	return saveJSON("objects.json", graph)
}

func SaveBootstrapState(state model.BootstrapState) error {
	state.UpdatedAt = time.Now().UTC()
	return saveJSON("bootstrap.json", state)
}

func LoadBootstrapState() (model.BootstrapState, error) {
	path, err := Path("bootstrap.json")
	if err != nil {
		return model.BootstrapState{}, err
	}

	data, err := os.ReadFile(path)
	if err != nil {
		return model.BootstrapState{}, err
	}

	var state model.BootstrapState
	if err := json.Unmarshal(data, &state); err != nil {
		return model.BootstrapState{}, fmt.Errorf("decode bootstrap cache: %w", err)
	}
	return state, nil
}

func LoadObjectGraph() (model.ObjectGraph, error) {
	path, err := Path("objects.json")
	if err != nil {
		return model.ObjectGraph{}, err
	}

	data, err := os.ReadFile(path)
	if err != nil {
		return model.ObjectGraph{}, err
	}

	var graph model.ObjectGraph
	if err := json.Unmarshal(data, &graph); err != nil {
		return model.ObjectGraph{}, fmt.Errorf("decode object cache: %w", err)
	}
	return graph, nil
}

func ObjectGraphFresh(graph model.ObjectGraph) bool {
	return !graph.GeneratedAt.IsZero() && time.Since(graph.GeneratedAt) <= objectFreshness
}

func saveJSON(filename string, value any) error {
	directory, err := Directory()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(directory, 0o700); err != nil {
		return fmt.Errorf("create SNAPI cache: %w", err)
	}

	data, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')

	path := filepath.Join(directory, filename)
	return atomicWrite(path, data, 0o600)
}

func AtomicWrite(path string, data []byte, mode os.FileMode) error {
	return atomicWrite(path, data, mode)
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
