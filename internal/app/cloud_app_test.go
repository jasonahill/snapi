package app

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/authenticity-labs/snapi/internal/actions"
	"github.com/authenticity-labs/snapi/internal/cache"
	"github.com/authenticity-labs/snapi/internal/model"
)

func TestRunGroupLogsFansOutToMembers(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("SHELL", "/bin/zsh")

	binDir := t.TempDir()
	awsPath := filepath.Join(binDir, "aws")
	script := `#!/bin/sh
if [ "$1" = "--profile" ]; then
  shift 2
fi
if [ "$1" = "ec2" ] && [ "$2" = "get-console-output" ]; then
  instance=""
  while [ "$#" -gt 0 ]; do
    if [ "$1" = "--instance-id" ]; then
      instance="$2"
      break
    fi
    shift
  done
  printf '{"InstanceId":"%s","Timestamp":"2026-07-11T08:45:34Z","Output":"boot %s"}\n' "$instance" "$instance"
  exit 0
fi
printf 'unexpected aws invocation: %s\n' "$*" >&2
exit 2
`
	if err := os.WriteFile(awsPath, []byte(script), 0o700); err != nil {
		t.Fatalf("write fake aws: %v", err)
	}
	t.Setenv("PATH", binDir)

	if err := cache.SaveObjectGraph(model.ObjectGraph{Objects: []model.Object{
		{
			ID:            "region.us-east-1",
			Namespace:     "amazon",
			Provider:      "amazon",
			EntityType:    actions.EntityCompute,
			EntityClass:   actions.ClassGroup,
			Actions:       []string{actions.Describe, actions.Logs},
			DefaultAction: actions.Describe,
			LogChannels:   []string{"boot"},
			Members:       []string{"auth-01", "identity"},
		},
		{
			ID:          "auth-01",
			Namespace:   "amazon",
			Provider:    "amazon",
			EntityType:  actions.EntityCompute,
			EntityClass: actions.ClassInstance,
			Reference:   "i-auth",
			Profile:     "prod",
			Region:      "us-east-1",
			Actions:     []string{actions.Logs},
			LogChannels: []string{"boot"},
		},
		{
			ID:          "identity",
			Namespace:   "amazon",
			Provider:    "amazon",
			EntityType:  actions.EntityCompute,
			EntityClass: actions.ClassInstance,
			Reference:   "i-identity",
			Profile:     "prod",
			Region:      "us-east-1",
			Actions:     []string{actions.Logs},
			LogChannels: []string{"boot"},
		},
	}}); err != nil {
		t.Fatalf("seed cache: %v", err)
	}

	var stdout strings.Builder
	var stderr strings.Builder
	err := Run(context.Background(), []string{"amazon:region.us-east-1", "logs", "boot", "--output", "jsonl"}, nil, &stdout, &stderr)
	if err != nil {
		t.Fatalf("Run: %v stderr=%s", err, stderr.String())
	}

	output := stdout.String()
	if !strings.Contains(output, `"instance":"auth-01"`) || !strings.Contains(output, `"instance":"identity"`) {
		t.Fatalf("missing grouped log records:\n%s", output)
	}
	if stderr.String() != "" {
		t.Fatalf("unexpected stderr: %s", stderr.String())
	}
}
