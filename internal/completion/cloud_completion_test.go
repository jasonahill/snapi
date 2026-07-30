package completion

import (
	"context"
	"path/filepath"
	"strings"
	"testing"

	"github.com/authenticity-labs/snapi/internal/cache"
	"github.com/authenticity-labs/snapi/internal/cloudflared"
	"github.com/authenticity-labs/snapi/internal/model"
	"github.com/authenticity-labs/snapi/internal/registration"
)

func TestCandidatesShowCanonicalProviderPrefixesOnly(t *testing.T) {
	t.Setenv("HOME", t.TempDir())

	values, err := Candidates(context.Background(), nil)
	if err != nil {
		t.Fatalf("Candidates: %v", err)
	}

	assertContains(t, values, "amazon:")
	assertNotContains(t, values, "aws:")
}

func TestCandidatesDoNotRequireObjectCache(t *testing.T) {
	t.Setenv("HOME", t.TempDir())

	values, err := Candidates(context.Background(), []string{"amazon:"})
	if err != nil {
		t.Fatalf("Candidates: %v", err)
	}
	if len(values) != 0 {
		t.Fatalf("expected no cached resources, got %#v", values)
	}
}

func TestCandidatesCompleteProviderResources(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	if err := cache.SaveObjectGraph(model.ObjectGraph{Objects: []model.Object{
		{ID: "auth-01", Namespace: "amazon", Provider: "amazon", Actions: []string{"connect"}},
		{ID: "identity", Namespace: "amazon", Provider: "amazon", Actions: []string{"connect"}},
	}}); err != nil {
		t.Fatalf("seed object cache: %v", err)
	}

	canonical, err := Candidates(context.Background(), []string{"amazon:"})
	if err != nil {
		t.Fatalf("Candidates canonical: %v", err)
	}
	assertContains(t, canonical, "amazon:auth-01")
	assertContains(t, canonical, "amazon:identity")
	assertNotContains(t, canonical, "amazon:")

	alias, err := Candidates(context.Background(), []string{"aws:"})
	if err != nil {
		t.Fatalf("Candidates alias: %v", err)
	}
	assertContains(t, alias, "aws:auth-01")
	assertContains(t, alias, "aws:identity")
	assertNotContains(t, alias, "amazon:auth-01")
}

func TestCandidatesCompleteCanonicalReferencesProgressively(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	if err := cache.SaveObjectGraph(model.ObjectGraph{Objects: []model.Object{
		{ID: "heirfair.prod.app", Namespace: "amazon", Provider: "amazon", Actions: []string{"logs"}},
		{ID: "heirfair.prod.app-01", Namespace: "amazon", Provider: "amazon", Actions: []string{"logs"}},
		{ID: "heirfair.prod.app-02", Namespace: "amazon", Provider: "amazon", Actions: []string{"logs"}},
		{ID: "heirfair.prev.app", Namespace: "amazon", Provider: "amazon", Actions: []string{"logs"}},
	}}); err != nil {
		t.Fatalf("seed object cache: %v", err)
	}

	apps, err := Candidates(context.Background(), []string{"amazon:hei"})
	if err != nil {
		t.Fatalf("Candidates apps: %v", err)
	}
	assertContains(t, apps, "amazon:heirfair.")
	assertNotContains(t, apps, "amazon:heirfair.prod.app-01")

	envs, err := Candidates(context.Background(), []string{"amazon:heirfair.p"})
	if err != nil {
		t.Fatalf("Candidates envs: %v", err)
	}
	assertContains(t, envs, "amazon:heirfair.prev.")
	assertContains(t, envs, "amazon:heirfair.prod.")

	terminal, err := Candidates(context.Background(), []string{"amazon:heirfair.prod.a"})
	if err != nil {
		t.Fatalf("Candidates terminal: %v", err)
	}
	assertContains(t, terminal, "amazon:heirfair.prod.app")
	assertContains(t, terminal, "amazon:heirfair.prod.app-01")
	assertContains(t, terminal, "amazon:heirfair.prod.app-02")
}

func TestCandidatesCompleteLogChannels(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	if err := cache.SaveObjectGraph(model.ObjectGraph{Objects: []model.Object{
		{ID: "auth-01", Namespace: "amazon", Provider: "amazon", Actions: []string{"logs"}, LogChannels: []string{"boot"}},
	}}); err != nil {
		t.Fatalf("seed object cache: %v", err)
	}

	values, err := Candidates(context.Background(), []string{"amazon:auth-01", "logs", ""})
	if err != nil {
		t.Fatalf("Candidates: %v", err)
	}
	assertContains(t, values, "boot")
	assertNotContains(t, values, "system")
}

func TestCandidatesCompleteFlavorOnlyAfterConnect(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	if err := cache.SaveObjectGraph(model.ObjectGraph{Objects: []model.Object{
		{ID: "auth-01", Namespace: "amazon", Provider: "amazon", Actions: []string{"connect", "describe"}, Flavors: []string{"eice"}},
	}}); err != nil {
		t.Fatalf("seed object cache: %v", err)
	}

	connectValues, err := Candidates(context.Background(), []string{"amazon:auth-01", "connect", ""})
	if err != nil {
		t.Fatalf("Candidates connect: %v", err)
	}
	assertContains(t, connectValues, "--flavor")

	describeValues, err := Candidates(context.Background(), []string{"amazon:auth-01", "describe", ""})
	if err != nil {
		t.Fatalf("Candidates describe: %v", err)
	}
	assertNotContains(t, describeValues, "--flavor")
}

func TestCandidatesCompleteRegisteredCloudflareTunnelLifecycle(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	root := filepath.Join(home, ".cache", "snapi")
	spec, err := cloudflared.Spec("sand-lot", "/usr/local/bin/cloudflared", filepath.Join(root, "sand-lot.token"))
	if err != nil {
		t.Fatal(err)
	}
	store := cloudflared.Store{Root: root}
	if err := store.Save(cloudflared.Record{
		Reference: spec.Reference(),
		Name:      "sand-lot",
		TokenFile: filepath.Join(root, "sand-lot.token"),
		Provider: registration.Provider{
			Kind:  "launchd",
			Label: spec.ServiceLabel,
			Unit:  "/tmp/sand-lot.plist",
		},
	}); err != nil {
		t.Fatal(err)
	}

	// The selector completes to the resource kind; the name is its own word.
	names, err := Candidates(context.Background(), []string{"cloudflare:tunnel", "sand"})
	if err != nil {
		t.Fatal(err)
	}
	assertContains(t, names, "sand-lot")

	actions, err := Candidates(context.Background(), []string{"cloudflare:tunnel", "sand-lot", "st"})
	if err != nil {
		t.Fatal(err)
	}
	assertContains(t, actions, "start")
	assertContains(t, actions, "status")
	assertContains(t, actions, "stop")

	flags, err := Candidates(context.Background(), []string{"cloudflare:tunnel", "sand-lot", "logs", "--"})
	if err != nil {
		t.Fatal(err)
	}
	assertContains(t, flags, "--follow")

	registerFlags, err := Candidates(context.Background(), []string{"cloudflare:tunnel", "sand-lot", "register", "--token"})
	if err != nil {
		t.Fatal(err)
	}
	assertContains(t, registerFlags, "--token-file")
	assertContains(t, registerFlags, "--token-file")
}

func TestZshStrategyIsColonAware(t *testing.T) {
	script := zshStrategy{}.Script()
	for _, fragment := range []string{
		`parsed=("${(z)LBUFFER}")`,
		`args=("${parsed[@]:1}")`,
		`args+=("")`,
		`[[ "$current" == *:* ]]`,
		`command snapi _complete "$current" ""`,
		`command snapi _complete "${args[@]}" ""`,
		`command snapi _complete "${parsed[@]:1}" ""`,
		`-p "$current "`,
		`if (( ${#candidates} == 1 )); then`,
		`-p "${current%:*}:"`,
		`"${candidates[@]#*:}"`,
		`_snap_expand_or_complete()`,
		`LBUFFER+=" ${next[1]}"`,
		`zle complete-word`,
		`bindkey '^I' snapi-expand-or-complete`,
	} {
		if !strings.Contains(script, fragment) {
			t.Fatalf("zsh script missing %q:\n%s", fragment, script)
		}
	}
}

func assertContains(t *testing.T, values []string, expected string) {
	t.Helper()
	for _, value := range values {
		if value == expected {
			return
		}
	}
	t.Fatalf("expected %q in %#v", expected, values)
}

func assertNotContains(t *testing.T, values []string, unexpected string) {
	t.Helper()
	for _, value := range values {
		if value == unexpected {
			t.Fatalf("did not expect %q in %#v", unexpected, values)
		}
	}
}
