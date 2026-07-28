package launchd

import (
	"context"
	"encoding/xml"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/authenticity-labs/snapi/internal/local"
	"github.com/authenticity-labs/snapi/internal/reference"
	"github.com/authenticity-labs/snapi/internal/registration"
)

type invocation struct {
	name string
	args []string
}

type fakeRunner struct {
	calls  []invocation
	prints [][]byte
	errors []error
}

func (r *fakeRunner) Run(_ context.Context, name string, args ...string) ([]byte, error) {
	r.calls = append(r.calls, invocation{name: name, args: append([]string(nil), args...)})
	var output []byte
	if len(r.prints) != 0 {
		output = r.prints[0]
		r.prints = r.prints[1:]
	}
	var err error
	if len(r.errors) != 0 {
		err = r.errors[0]
		r.errors = r.errors[1:]
	}
	return output, err
}

func testRecord(t *testing.T) (registration.Spec, registration.Record, string) {
	t.Helper()
	root := t.TempDir()
	ref, err := reference.NewLocalReference("heir-fair", "sand", "app", 1)
	if err != nil {
		t.Fatal(err)
	}
	runtimeDirectory := filepath.Join(root, "Heir & Fair")
	return registration.Spec{
			Server:           ref,
			Executable:       filepath.Join(runtimeDirectory, "heir-fair"),
			Arguments:        []string{"serve", "--message=<ready>"},
			WorkingDirectory: runtimeDirectory,
			Environment: map[string]string{
				"SERVER_NAME":     "heir-fair",
				"SERVER_TYPE":     "app",
				"ENVIRONMENT":     "sand",
				"SERVER_INSTANCE": "01",
			},
		}, registration.Record{
			Reference: ref.String(),
			Server:    ref,
			Provider: registration.Provider{
				Kind:   "launchd",
				Domain: "gui/501",
				Label:  ref.LaunchdLabel(),
				Unit:   filepath.Join(root, "LaunchAgents", ref.LaunchdLabel()+".plist"),
			},
		}, root
}

func TestPlistContainsReproducibleRuntime(t *testing.T) {
	spec, record, root := testRecord(t)
	data, err := Plist(spec, record, root)
	if err != nil {
		t.Fatal(err)
	}
	var decoded any
	if err := xml.Unmarshal(data, &decoded); err != nil {
		t.Fatalf("plist is not valid XML: %v", err)
	}
	content := string(data)
	for _, expected := range []string{
		"Heir &amp; Fair/heir-fair",
		"--message=&lt;ready&gt;",
		"SERVER_NAME",
		"SERVER_TYPE",
		"ENVIRONMENT",
		"SERVER_INSTANCE",
		"<string>01</string>",
		"<key>RunAtLoad</key>",
		"<key>KeepAlive</key>",
	} {
		if !strings.Contains(content, expected) {
			t.Errorf("plist does not contain %q", expected)
		}
	}
	if strings.Contains(content, "PATH") || strings.Contains(content, "HOME") {
		t.Fatal("plist copied an undeclared interactive environment value")
	}
}

func TestRegisterWritesPlistAndBootstraps(t *testing.T) {
	spec, record, root := testRecord(t)
	if err := os.MkdirAll(filepath.Dir(spec.Executable), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(spec.Executable, []byte("#!/bin/sh\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	runner := &fakeRunner{}
	provider := Provider{Runner: runner, UID: 501, CacheRoot: root, AgentsDir: filepath.Join(root, "LaunchAgents")}
	if _, err := provider.Register(context.Background(), spec); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(record.Provider.Unit); err != nil {
		t.Fatal(err)
	}
	want := []invocation{{name: "launchctl", args: []string{"bootstrap", "gui/501", record.Provider.Unit}}}
	if !reflect.DeepEqual(runner.calls, want) {
		t.Fatalf("calls = %#v, want %#v", runner.calls, want)
	}
	alias := filepath.Join(root, "runtimes", spec.Server.Identity())
	target, err := os.Readlink(alias)
	if err != nil {
		t.Fatal(err)
	}
	if target != spec.Executable {
		t.Fatalf("runtime alias target = %q, want %q", target, spec.Executable)
	}
	data, err := os.ReadFile(record.Provider.Unit)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), "<string>"+alias+"</string>") {
		t.Fatalf("plist does not execute canonical runtime alias %q", alias)
	}
}

func TestRegisterUsesCloudflareTunnelIdentityWithoutServerEnvironment(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	spec, _, root := testRecord(t)
	spec.PublicReference = "cloudflare:sand-lot.tunnel"
	spec.ServiceLabel = "snapi.cloudflare.sand-lot.tunnel"
	spec.RuntimeName = "cloudflare.sand-lot.tunnel"
	spec.Arguments = []string{"tunnel", "run", "--token-file", filepath.Join(root, "sand-lot.token")}
	spec.Environment = map[string]string{}
	if err := os.MkdirAll(filepath.Dir(spec.Executable), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(spec.Executable, []byte("#!/bin/sh\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	runner := &fakeRunner{}
	provider := Provider{Runner: runner, UID: 501, CacheRoot: root, AgentsDir: filepath.Join(root, "LaunchAgents")}
	record, err := provider.Register(context.Background(), spec)
	if err != nil {
		t.Fatal(err)
	}
	if record.Reference != "cloudflare:sand-lot.tunnel" {
		t.Fatalf("reference = %q", record.Reference)
	}
	if record.Provider.Label != "snapi.cloudflare.sand-lot.tunnel" {
		t.Fatalf("label = %q", record.Provider.Label)
	}
	wantAlias := filepath.Join(root, "runtimes", "cloudflare.sand-lot.tunnel")
	if record.Provider.RuntimeAlias != wantAlias {
		t.Fatalf("runtime alias = %q, want %q", record.Provider.RuntimeAlias, wantAlias)
	}
	data, err := os.ReadFile(record.Provider.Unit)
	if err != nil {
		t.Fatal(err)
	}
	content := string(data)
	for _, expected := range []string{"<string>tunnel</string>", "<string>run</string>", "<string>--token-file</string>"} {
		if !strings.Contains(content, expected) {
			t.Errorf("plist does not contain %q", expected)
		}
	}
	if strings.Contains(content, "SERVER_NAME") || strings.Contains(content, "TUNNEL_TOKEN") {
		t.Fatal("plist contains server identity or tunnel token environment")
	}
}

func TestUnregisterRemovesCanonicalRuntimeAlias(t *testing.T) {
	spec, record, root := testRecord(t)
	alias := filepath.Join(root, "runtimes", spec.Server.Identity())
	if err := os.MkdirAll(filepath.Dir(alias), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(spec.Executable, alias); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(record.Provider.Unit), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(record.Provider.Unit, []byte("plist"), 0o600); err != nil {
		t.Fatal(err)
	}
	runner := &fakeRunner{errors: []error{errors.New("not loaded")}}
	provider := Provider{Runner: runner, UID: 501, CacheRoot: root, AgentsDir: filepath.Join(root, "LaunchAgents")}
	if err := provider.Unregister(context.Background(), record); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Lstat(alias); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("runtime alias still exists: %v", err)
	}
}

func TestRestartUsesKickstartWhenLoaded(t *testing.T) {
	_, record, root := testRecord(t)
	runner := &fakeRunner{prints: [][]byte{[]byte("loaded")}}
	provider := Provider{Runner: runner, UID: 501, CacheRoot: root, AgentsDir: filepath.Join(root, "LaunchAgents")}
	if err := provider.Restart(context.Background(), record); err != nil {
		t.Fatal(err)
	}
	want := []invocation{
		{name: "launchctl", args: []string{"print", "gui/501/" + record.Provider.Label}},
		{name: "launchctl", args: []string{"kickstart", "-k", "gui/501/" + record.Provider.Label}},
	}
	if !reflect.DeepEqual(runner.calls, want) {
		t.Fatalf("calls = %#v, want %#v", runner.calls, want)
	}
}

func TestRestartBootstrapsWhenUnloaded(t *testing.T) {
	_, record, root := testRecord(t)
	runner := &fakeRunner{errors: []error{errors.New("not found"), nil}}
	provider := Provider{Runner: runner, UID: 501, CacheRoot: root, AgentsDir: filepath.Join(root, "LaunchAgents")}
	if err := provider.Restart(context.Background(), record); err != nil {
		t.Fatal(err)
	}
	want := invocation{name: "launchctl", args: []string{"bootstrap", "gui/501", record.Provider.Unit}}
	if got := runner.calls[len(runner.calls)-1]; !reflect.DeepEqual(got, want) {
		t.Fatalf("last call = %#v, want %#v", got, want)
	}
}

func TestStatusNormalizesLaunchctlOutput(t *testing.T) {
	_, record, root := testRecord(t)
	runner := &fakeRunner{prints: [][]byte{[]byte("state = running\npid = 431\nlast exit code = 0\n")}}
	provider := Provider{Runner: runner, UID: 501, CacheRoot: root, AgentsDir: filepath.Join(root, "LaunchAgents")}
	status, err := provider.Status(context.Background(), record)
	if err != nil {
		t.Fatal(err)
	}
	if !status.Registered || !status.Loaded || !status.Running || status.PID != 431 || status.ExitStatus == nil || *status.ExitStatus != 0 {
		t.Fatalf("Status() = %#v", status)
	}
}

func TestLogsReadsBothStreams(t *testing.T) {
	_, record, root := testRecord(t)
	directory := filepath.Join(root, "logs", record.Reference)
	if err := os.MkdirAll(directory, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(directory, "stdout.log"), []byte("ready\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(directory, "stderr.log"), []byte("warning\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	var output strings.Builder
	provider := Provider{Runner: &fakeRunner{}, UID: 501, CacheRoot: root}
	if err := provider.Logs(context.Background(), record, local.LogOptions{Output: &output}); err != nil {
		t.Fatal(err)
	}
	if got, want := output.String(), "ready\nwarning\n"; got != want {
		t.Fatalf("logs = %q, want %q", got, want)
	}
}
