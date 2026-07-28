package app

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestDefaultRegistryIsProduction(t *testing.T) {
	if defaultRegistry != "https://auth.enti.city" {
		t.Fatalf("defaultRegistry = %q", defaultRegistry)
	}
}

func TestLocalBuildCachesAbsolutePath(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("SHELL", "")
	script := filepath.Join(t.TempDir(), "build.sh")
	if err := os.WriteFile(script, []byte("#!/bin/sh\necho built\n"), 0o700); err != nil {
		t.Fatal(err)
	}

	var first bytes.Buffer
	if err := Run(context.Background(), []string{"local:heir-fair.sand.app", "build", "--path", script}, strings.NewReader(""), &first, &first); err != nil {
		t.Fatal(err)
	}
	if first.String() != "built\n" {
		t.Fatalf("first build output = %q", first.String())
	}

	var second bytes.Buffer
	if err := Run(context.Background(), []string{"local:heir-fair.sand.app", "build"}, strings.NewReader(""), &second, &second); err != nil {
		t.Fatal(err)
	}
	if second.String() != "built\n" {
		t.Fatalf("cached build output = %q", second.String())
	}

	cachePath := filepath.Join(home, ".cache", "snapi", "builds", "heir-fair.sand.app", "default.json")
	if _, err := os.Stat(cachePath); err != nil {
		t.Fatalf("build cache was not written: %v", err)
	}
}

func TestLocalBuildRequiresAbsolutePath(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("SHELL", "")
	err := Run(context.Background(), []string{"local:heir-fair.sand.db", "build", "--path", "build-db.sh"}, strings.NewReader(""), &bytes.Buffer{}, &bytes.Buffer{})
	if err == nil || !strings.Contains(err.Error(), "must be absolute") {
		t.Fatalf("Run() error = %v", err)
	}
}

func TestLocalBuildNonInteractiveFirstRunExplainsPathFlag(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("SHELL", "")
	err := Run(context.Background(), []string{"local:heir-fair.sand.db", "build"}, strings.NewReader(""), &bytes.Buffer{}, &bytes.Buffer{})
	if err == nil || !strings.Contains(err.Error(), "build --target default --path /absolute/path/to/build-script") {
		t.Fatalf("Run() error = %v", err)
	}
}

func TestLocalBuildTargetNormalizesToLowerDashCase(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("SHELL", "")
	script := filepath.Join(t.TempDir(), "build-ios.sh")
	if err := os.WriteFile(script, []byte("#!/bin/sh\necho ios\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	var output bytes.Buffer
	err := Run(context.Background(), []string{"local:heir-fair.sand.app", "build", "--target", "IOS-Simulator", "--path", script}, strings.NewReader(""), &output, &output)
	if err != nil {
		t.Fatal(err)
	}
	if output.String() != "ios\n" {
		t.Fatalf("output = %q", output.String())
	}
	cachePath := filepath.Join(home, ".cache", "snapi", "builds", "heir-fair.sand.app", "ios-simulator.json")
	if _, err := os.Stat(cachePath); err != nil {
		t.Fatalf("normalized target cache was not written: %v", err)
	}
}
