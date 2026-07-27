package registration

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/authenticity-labs/snapi/internal/reference"
)

func TestStoreRoundTripAndReplace(t *testing.T) {
	ref, _ := reference.NewLocalReference("heir-fair", "sand", "app", 1)
	store := Store{Root: t.TempDir()}
	record := Record{Reference: ref.String(), Server: ref, Provider: Provider{Kind: "launchd", Label: ref.LaunchdLabel(), Unit: "/tmp/unit.plist"}}
	if err := store.Save(record); err != nil {
		t.Fatal(err)
	}
	record.Provider.Label = "city.enti.snapi.updated"
	if err := store.Save(record); err != nil {
		t.Fatal(err)
	}
	loaded, err := store.Load(ref)
	if err != nil {
		t.Fatal(err)
	}
	if loaded.Provider.Label != "city.enti.snapi.updated" {
		t.Fatalf("Load() = %#v", loaded)
	}
	info, err := os.Stat(store.Path(ref))
	if err != nil {
		t.Fatal(err)
	}
	if got := info.Mode().Perm(); got != 0o600 {
		t.Fatalf("registration mode = %o, want 600", got)
	}
	entries, _ := filepath.Glob(filepath.Join(store.Root, "registrations", ".registration-*.tmp"))
	if len(entries) != 0 {
		t.Fatalf("temporary files remain: %v", entries)
	}
}
