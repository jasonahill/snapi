package amazon

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/authenticity-labs/snapi/internal/model"
)

func TestDiscoverUsesAWSProfilesAndRegions(t *testing.T) {
	binDir := t.TempDir()
	awsPath := filepath.Join(binDir, "aws")
	script := `#!/bin/sh
profile=""
if [ "$1" = "--profile" ]; then
  profile="$2"
  shift 2
fi

if [ "$1" = "configure" ] && [ "$2" = "list-profiles" ]; then
  printf '%s\n' default prod
  exit 0
fi

if [ "$1" = "configure" ] && [ "$2" = "get" ] && [ "$3" = "region" ]; then
  printf '%s\n' us-east-1
  exit 0
fi

if [ "$1" = "ec2" ] && [ "$2" = "describe-regions" ]; then
  printf '%s\n' '["us-east-1","us-west-2"]'
  exit 0
fi

if [ "$1" = "route53" ] && [ "$2" = "list-hosted-zones" ]; then
  if [ "$profile" = "default" ]; then
    printf '%s\n' '{"HostedZones":[{"Id":"/hostedzone/ZDEFAULT","Name":"Example.COM.","Config":{"PrivateZone":false}},{"Id":"/hostedzone/ZPRIVATE","Name":"internal.example.com.","Config":{"PrivateZone":true}}]}'
    exit 0
  fi
  printf '%s\n' '{"HostedZones":[]}'
  exit 0
fi

if [ "$1" = "logs" ] && [ "$2" = "describe-log-groups" ]; then
  region=""
  while [ "$#" -gt 0 ]; do
    if [ "$1" = "--region" ]; then
      region="$2"
      break
    fi
    shift
  done
  if [ "$profile" = "default" ] && [ "$region" = "us-east-1" ]; then
    printf '%s\n' '{"logGroups":[{"logGroupName":"/ecs/auth-enti-city","logGroupArn":"arn:aws:logs:us-east-1:123456789012:log-group:/ecs/auth-enti-city"}]}'
    exit 0
  fi
  printf '%s\n' '{"logGroups":[]}'
  exit 0
fi

if [ "$1" = "ec2" ] && [ "$2" = "describe-instances" ]; then
  region=""
  while [ "$#" -gt 0 ]; do
    if [ "$1" = "--region" ]; then
      region="$2"
      break
    fi
    shift
  done
  if [ "$profile" = "default" ] && [ "$region" = "us-east-1" ]; then
    printf '%s\n' '[{"id":"i-default","name":"heirfair.prod.app-01","application":"heirfair","environment":"prod","type":"app","instance":"app-01","group":"heirfair.prod.app","zone":"us-east-1a","status":"running","instanceType":"t3.micro"},{"id":"i-stopped","name":"heirfair.prod.app-02","application":"heirfair","environment":"prod","type":"app","instance":"app-02","group":"heirfair.prod.app","zone":"us-east-1a","status":"stopped","instanceType":"t3.nano"}]'
    exit 0
  fi
  if [ "$profile" = "prod" ] && [ "$region" = "us-west-2" ]; then
    printf '%s\n' '[{"id":"i-prod","name":"auth-01","zone":"us-west-2b","status":"running","instanceType":"t3.small"}]'
    exit 0
  fi
  printf '%s\n' '[]'
  exit 0
fi

printf 'unexpected aws invocation: profile=%s args=%s\n' "$profile" "$*" >&2
exit 2
`
	if err := os.WriteFile(awsPath, []byte(script), 0o700); err != nil {
		t.Fatalf("write fake aws: %v", err)
	}
	t.Setenv("PATH", binDir)

	objects, err := Discover(context.Background())
	if err != nil {
		t.Fatalf("Discover: %v", err)
	}

	auth := findObject(objects, "auth-01")
	if auth == nil {
		t.Fatalf("missing auth-01 in %#v", objects)
	}
	if auth.Profile != "prod" || auth.Region != "us-west-2" || auth.Reference != "i-prod" {
		t.Fatalf("bad auth-01 coordinates: %#v", auth)
	}
	if auth.EntityType != "compute" || auth.EntityClass != "instance" || auth.InstanceType != "ec2.instance" || auth.InstanceClass != "t3.small" {
		t.Fatalf("bad auth-01 classification: %#v", auth)
	}

	identity := findObject(objects, "heirfair.prod.app-01")
	if identity == nil {
		t.Fatalf("missing heirfair.prod.app-01 in %#v", objects)
	}
	if identity.Profile != "default" || identity.Region != "us-east-1" || identity.Reference != "i-default" {
		t.Fatalf("bad identity coordinates: %#v", identity)
	}
	if identity.Application != "heirfair" || identity.Environment != "prod" || identity.Type != "app" || identity.Instance != "app-01" || identity.Group != "heirfair.prod.app" {
		t.Fatalf("bad canonical identity: %#v", identity)
	}
	assertActions(t, identity.Actions, []string{"connect", "describe", "logs", "status", "diagnostics", "stop", "restart"})
	if identity.DefaultAction != "connect" {
		t.Fatalf("bad running default action: %#v", identity)
	}
	assertActions(t, identity.LogChannels, []string{"boot"})

	worker := findObject(objects, "heirfair.prod.app-02")
	if worker == nil {
		t.Fatalf("missing heirfair.prod.app-02 in %#v", objects)
	}
	assertActions(t, worker.Actions, []string{"describe", "logs", "status", "diagnostics", "start"})
	if worker.DefaultAction != "describe" {
		t.Fatalf("bad stopped default action: %#v", worker)
	}
	assertActions(t, worker.LogChannels, []string{"boot"})

	domain := findObject(objects, "example.com")
	if domain == nil {
		t.Fatalf("missing example.com in %#v", objects)
	}
	if domain.EntityType != "dns" || domain.EntityClass != "domain" || domain.InstanceType != "route53.hosted-zone" || domain.InstanceClass != "public" || domain.Reference != "ZDEFAULT" || domain.Profile != "default" {
		t.Fatalf("bad example.com classification: %#v", domain)
	}
	assertActions(t, domain.Actions, []string{"describe"})

	logApp := findObject(objects, "auth-enti-city")
	if logApp == nil {
		t.Fatalf("missing auth-enti-city log app in %#v", objects)
	}
	if logApp.EntityType != "application" || logApp.EntityClass != "application" || logApp.InstanceType != "cloudwatch.log-group" || logApp.Reference != "/ecs/auth-enti-city" {
		t.Fatalf("bad log app classification: %#v", logApp)
	}
	assertActions(t, logApp.Actions, []string{"describe", "logs"})
	assertActions(t, logApp.LogChannels, []string{"application"})

	privateDomain := findObject(objects, "internal.example.com")
	if privateDomain == nil {
		t.Fatalf("missing internal.example.com in %#v", objects)
	}
	if privateDomain.InstanceClass != "private" || privateDomain.Reference != "ZPRIVATE" {
		t.Fatalf("bad private domain classification: %#v", privateDomain)
	}

	regionGroup := findObject(objects, "region.us-east-1")
	if regionGroup == nil {
		t.Fatalf("missing region.us-east-1 in %#v", objects)
	}
	if regionGroup.EntityType != "compute" || regionGroup.EntityClass != "group" || regionGroup.InstanceType != "snapi.scope" || regionGroup.InstanceClass != "region" {
		t.Fatalf("bad region group classification: %#v", regionGroup)
	}
	assertActions(t, regionGroup.Actions, []string{"describe", "logs", "status", "diagnostics"})
	assertActions(t, regionGroup.LogChannels, []string{"boot"})
	assertActions(t, regionGroup.Members, []string{"heirfair.prod.app-01", "heirfair.prod.app-02"})

	logicalGroup := findObject(objects, "heirfair.prod.app")
	if logicalGroup == nil {
		t.Fatalf("missing heirfair.prod.app logical group in %#v", objects)
	}
	if logicalGroup.InstanceType != "snapi.logical-type" || logicalGroup.InstanceClass != "group" || logicalGroup.Application != "heirfair" || logicalGroup.Environment != "prod" || logicalGroup.Type != "app" {
		t.Fatalf("bad logical group classification: %#v", logicalGroup)
	}
	assertActions(t, logicalGroup.Members, []string{"heirfair.prod.app-01", "heirfair.prod.app-02"})

	zoneGroup := findObject(objects, "zone.us-west-2b")
	if zoneGroup == nil {
		t.Fatalf("missing zone.us-west-2b in %#v", objects)
	}
	if zoneGroup.InstanceClass != "zone" || zoneGroup.Region != "us-west-2" || zoneGroup.Zone != "us-west-2b" {
		t.Fatalf("bad zone group classification: %#v", zoneGroup)
	}
	assertActions(t, zoneGroup.Members, []string{"auth-01"})
}

func findObject(objects []model.Object, id string) *model.Object {
	for index := range objects {
		if objects[index].ID == id {
			return &objects[index]
		}
	}
	return nil
}

func assertActions(t *testing.T, actual, expected []string) {
	t.Helper()
	if len(actual) != len(expected) {
		t.Fatalf("actions=%#v expected %#v", actual, expected)
	}
	for index := range expected {
		if actual[index] != expected[index] {
			t.Fatalf("actions=%#v expected %#v", actual, expected)
		}
	}
}
