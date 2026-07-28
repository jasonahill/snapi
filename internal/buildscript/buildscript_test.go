package buildscript

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/authenticity-labs/snapi/internal/reference"
)

func executableScript(t *testing.T, content string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "build.sh")
	if err := os.WriteFile(path, []byte(content), 0o700); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestStoreCachesAndReplacesAbsoluteScript(t *testing.T) {
	ref, _ := reference.NewLocalBuildReference("heir-fair", "sand", "app")
	store := Store{Root: t.TempDir()}
	first := executableScript(t, "#!/bin/sh\n")
	second := executableScript(t, "#!/bin/sh\n")
	if _, err := store.Save(ref, "default", first); err != nil {
		t.Fatal(err)
	}
	if _, err := store.Save(ref, "default", second); err != nil {
		t.Fatal(err)
	}
	record, err := store.Load(ref, "default")
	if err != nil {
		t.Fatal(err)
	}
	if record.ScriptPath != second {
		t.Fatalf("cached path = %q, want %q", record.ScriptPath, second)
	}
}

func TestValidatePathRejectsRelativeAndNonExecutable(t *testing.T) {
	if _, err := ValidatePath("build.sh"); err == nil {
		t.Fatal("relative path unexpectedly accepted")
	}
	path := filepath.Join(t.TempDir(), "build.sh")
	if err := os.WriteFile(path, []byte("#!/bin/sh\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := ValidatePath(path); err == nil {
		t.Fatal("non-executable path unexpectedly accepted")
	}
}

func TestExecRunnerRunsFromScriptDirectory(t *testing.T) {
	path := executableScript(t, "#!/bin/sh\npwd\n")
	ref, _ := reference.NewLocalBuildReference("heir-fair", "sand", "db")
	record := Record{Reference: ref.String(), Server: ref, Target: "default", ScriptPath: path}
	var output bytes.Buffer
	if err := (ExecRunner{}).Run(context.Background(), record, nil, &output, &output); err != nil {
		t.Fatal(err)
	}
	wantDirectory, err := filepath.EvalSymlinks(filepath.Dir(path))
	if err != nil {
		t.Fatal(err)
	}
	want := wantDirectory + "\n"
	if output.String() != want {
		t.Fatalf("output = %q, want %q", output.String(), want)
	}
}

func TestBuildTargetsNormalizeAndRemainIndependent(t *testing.T) {
	ref, _ := reference.NewLocalBuildReference("heir-fair", "sand", "app")
	store := Store{Root: t.TempDir()}
	ios := executableScript(t, "#!/bin/sh\n")
	android := executableScript(t, "#!/bin/sh\n")
	if _, err := store.Save(ref, "IOS-Simulator", ios); err != nil {
		t.Fatal(err)
	}
	if _, err := store.Save(ref, "android", android); err != nil {
		t.Fatal(err)
	}
	iosRecord, err := store.Load(ref, "ios-simulator")
	if err != nil {
		t.Fatal(err)
	}
	androidRecord, err := store.Load(ref, "ANDROID")
	if err != nil {
		t.Fatal(err)
	}
	if iosRecord.ScriptPath != ios || androidRecord.ScriptPath != android {
		t.Fatalf("target paths crossed: ios=%q android=%q", iosRecord.ScriptPath, androidRecord.ScriptPath)
	}
	if _, err := store.Save(ref, "ios.simulator", ios); err == nil {
		t.Fatal("dotted target unexpectedly accepted")
	}
}
