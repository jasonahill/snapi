package local

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Rotation must run between lifetimes, so these exercise the file mechanics
// directly rather than through a supervisor.
func TestRotateLeavesSmallLogAlone(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "stdout.log")
	if err := os.WriteFile(path, []byte("short"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := rotate(dir, "stdout"); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, "stdout.1.log")); !os.IsNotExist(err) {
		t.Fatalf("a log under the cap must not be rolled")
	}
	data, _ := os.ReadFile(path)
	if string(data) != "short" {
		t.Fatalf("contents changed: %q", data)
	}
}

func TestRotateRollsOversizedLogAndCapsGenerations(t *testing.T) {
	dir := t.TempDir()
	write := func(name, body string) {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	// Oversized current log, plus a full set of generations.
	write("stdout.log", strings.Repeat("x", MaxLogBytes+1))
	for i := 1; i <= LogGenerations; i++ {
		write(fmt.Sprintf("stdout.%d.log", i), fmt.Sprintf("gen%d", i))
	}
	if err := rotate(dir, "stdout"); err != nil {
		t.Fatal(err)
	}
	// The current log becomes generation 1.
	first, err := os.ReadFile(filepath.Join(dir, "stdout.1.log"))
	if err != nil || len(first) != MaxLogBytes+1 {
		t.Fatalf("current log was not rolled into generation 1: %v", err)
	}
	// The previous generation 1 shifted down.
	second, err := os.ReadFile(filepath.Join(dir, "stdout.2.log"))
	if err != nil || string(second) != "gen1" {
		t.Fatalf("generation 1 did not shift to 2: %v %q", err, second)
	}
	// Nothing beyond the cap survives.
	if _, err := os.Stat(filepath.Join(dir, fmt.Sprintf("stdout.%d.log", LogGenerations+1))); !os.IsNotExist(err) {
		t.Fatalf("generations beyond the cap must be discarded")
	}
	// A fresh run starts at the top of an empty file.
	if _, err := os.Stat(filepath.Join(dir, "stdout.log")); !os.IsNotExist(err) {
		t.Fatalf("the rolled log must not remain in place")
	}
}

func TestRotateIsSafeWhenNoLogExists(t *testing.T) {
	if err := rotate(t.TempDir(), "stdout"); err != nil {
		t.Fatalf("a first run has no log to roll: %v", err)
	}
}

func TestLogRootIsNotTheCacheDirectory(t *testing.T) {
	root, err := LogRoot()
	if err != nil {
		t.Fatal(err)
	}
	// Cache is defined as deletable at any time; logs must outlive it.
	if strings.Contains(root, ".cache") {
		t.Fatalf("logs must not live under a cache directory: %s", root)
	}
}
