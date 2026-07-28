package cloudflare

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/authenticity-labs/snapi/internal/model"
)

func TestDiscoverWranglerResources(t *testing.T) {
	binDir := t.TempDir()
	wranglerPath := filepath.Join(binDir, "wrangler")
	script := `#!/bin/sh
if [ "$1" = "kv" ] && [ "$2" = "namespace" ] && [ "$3" = "list" ]; then
  printf '%s\n' '[{"id":"kv-123","title":"sessions"}]'
  exit 0
fi

if [ "$1" = "d1" ] && [ "$2" = "list" ] && [ "$3" = "--json" ]; then
  printf '%s\n' '[{"uuid":"d1-123","name":"identity-db"}]'
  exit 0
fi

if [ "$1" = "r2" ] && [ "$2" = "bucket" ] && [ "$3" = "list" ]; then
  printf '%s\n' '[{"name":"assets"}]'
  exit 0
fi

if [ "$1" = "pages" ] && [ "$2" = "project" ] && [ "$3" = "list" ] && [ "$4" = "--json" ]; then
  printf '%s\n' '[{"Project Name":"site","Project Domains":"site.pages.dev"}]'
  exit 0
fi

if [ "$1" = "tunnel" ] && [ "$2" = "list" ]; then
  printf '%s\n' 'Listing Cloudflare Tunnels'
  printf '%s\n' '┌──────────────────────────────────────┬──────────────┬─────────┬──────────────────────┬────────────┐'
  printf '%s\n' '│ id                                   │ name         │ status  │ created_at           │ tun_type   │'
  printf '%s\n' '├──────────────────────────────────────┼──────────────┼─────────┼──────────────────────┼────────────┤'
  printf '%s\n' '│ 581f6f7f-91b1-47c0-84ad-d945f218ec57 │ private-edge │ healthy │ 7/5/2026, 8:22:23 AM │ cfd_tunnel │'
  printf '%s\n' '└──────────────────────────────────────┴──────────────┴─────────┴──────────────────────┴────────────┘'
  exit 0
fi

printf 'unexpected wrangler invocation: %s\n' "$*" >&2
exit 2
`
	if err := os.WriteFile(wranglerPath, []byte(script), 0o700); err != nil {
		t.Fatalf("write fake wrangler: %v", err)
	}
	t.Setenv("PATH", binDir)
	t.Setenv("HOME", t.TempDir())

	objects, err := Discover(context.Background())
	if err != nil {
		t.Fatalf("Discover: %v", err)
	}

	assertObject(t, objects, "sessions", "storage.kv", "kv-123")
	assertObject(t, objects, "identity-db", "data.database", "d1-123")
	assertObject(t, objects, "assets", "storage.object", "assets")
	assertObject(t, objects, "site", "application.static", "site")
	assertObject(t, objects, "private-edge", "network.tunnel", "581f6f7f-91b1-47c0-84ad-d945f218ec57")
}

func TestParseR2BucketTable(t *testing.T) {
	names, err := parseR2Buckets([]byte("\n ⛅️ wrangler 4.108.0\n────────────────────\nListing buckets...\n\nassets    2026-01-01\nuploads   2026-01-02\n"))
	if err != nil {
		t.Fatalf("parseR2Buckets: %v", err)
	}
	if len(names) != 2 || names[0] != "assets" || names[1] != "uploads" {
		t.Fatalf("unexpected bucket names: %#v", names)
	}
}

func TestParseR2EmptyBucketList(t *testing.T) {
	names, err := parseR2Buckets([]byte("\n ⛅️ wrangler 4.108.0\n────────────────────\nListing buckets...\n"))
	if err != nil {
		t.Fatalf("parseR2Buckets: %v", err)
	}
	if len(names) != 0 {
		t.Fatalf("expected no bucket names, got %#v", names)
	}
}

func TestParseUnicodeTable(t *testing.T) {
	rows := parseUnicodeTable([]byte("Listing Cloudflare Tunnels\n┌──┬──┐\n│ id │ name │ status │\n├──┼──┤\n│ abc │ edge │ healthy │\n└──┴──┘\n"))
	if len(rows) != 2 {
		t.Fatalf("unexpected rows: %#v", rows)
	}
	if rows[1][0] != "abc" || rows[1][1] != "edge" || rows[1][2] != "healthy" {
		t.Fatalf("unexpected parsed row: %#v", rows[1])
	}
}

func assertObject(t *testing.T, objects []model.Object, id, kind, reference string) {
	t.Helper()
	for _, object := range objects {
		if object.ID == id {
			entityType, entityClass := splitExpectedKind(kind)
			if object.EntityType != entityType || object.EntityClass != entityClass || object.Reference != reference || object.Namespace != "cloudflare" || object.Provider != "cloudflare" {
				t.Fatalf("bad object: %#v", object)
			}
			return
		}
	}
	t.Fatalf("missing %s in %#v", id, objects)
}

func splitExpectedKind(kind string) (string, string) {
	switch kind {
	case "storage.kv":
		return "storage", "kv"
	case "data.database":
		return "data", "database"
	case "storage.object":
		return "storage", "object"
	case "application.static":
		return "application", "static"
	case "network.tunnel":
		return "network", "tunnel"
	default:
		return "", ""
	}
}
