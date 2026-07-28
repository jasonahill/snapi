package amazon

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/authenticity-labs/snapi/internal/actions"
	"github.com/authenticity-labs/snapi/internal/logstream"
	"github.com/authenticity-labs/snapi/internal/model"
)

func TestAmazonInstanceActionsUseCachedCoordinates(t *testing.T) {
	binDir := t.TempDir()
	awsPath := filepath.Join(binDir, "aws")
	logPath := filepath.Join(t.TempDir(), "aws.log")
	script := `#!/bin/sh
printf '%s\n' "$*" >> "$AWS_LOG"
if [ "$1" = "--profile" ]; then
  shift 2
fi
if [ "$1" = "ec2" ] && [ "$2" = "describe-instances" ]; then
  printf '%s\n' '{"Reservations":[]}'
  exit 0
fi
if [ "$1" = "ec2" ] && [ "$2" = "describe-instance-status" ]; then
  printf '%s\n' '{"InstanceStatuses":[{"InstanceState":{"Name":"running"},"InstanceStatus":{"Status":"ok"},"SystemStatus":{"Status":"ok"}}]}'
  exit 0
fi
if [ "$1" = "ec2" ] && [ "$2" = "start-instances" ]; then
  printf '%s\n' '{"StartingInstances":[]}'
  exit 0
fi
if [ "$1" = "ec2" ] && [ "$2" = "stop-instances" ]; then
  printf '%s\n' '{"StoppingInstances":[]}'
  exit 0
fi
if [ "$1" = "ec2" ] && [ "$2" = "reboot-instances" ]; then
  exit 0
fi
if [ "$1" = "ec2" ] && [ "$2" = "get-console-output" ]; then
  printf '%s\n' '{"InstanceId":"i-123","Timestamp":"2026-07-11T08:45:34Z","Output":"boot ok\nsystemd failed"}'
  exit 0
fi
if [ "$1" = "logs" ] && [ "$2" = "tail" ]; then
  printf '%s\n' 'INFO application ready'
  printf '%s\n' 'ERROR application failed'
  exit 0
fi
printf 'unexpected aws invocation: %s\n' "$*" >&2
exit 2
`
	if err := os.WriteFile(awsPath, []byte(script), 0o700); err != nil {
		t.Fatalf("write fake aws: %v", err)
	}
	t.Setenv("PATH", binDir)
	t.Setenv("AWS_LOG", logPath)

	object := model.Object{
		ID:          "auth-01",
		Provider:    "amazon",
		EntityType:  actions.EntityCompute,
		EntityClass: actions.ClassInstance,
		Reference:   "i-123",
		Profile:     "prod",
		Region:      "us-east-1",
	}

	var out strings.Builder
	if err := Describe(context.Background(), object, &out); err != nil {
		t.Fatalf("Describe: %v", err)
	}
	if err := Status(context.Background(), object, &out); err != nil {
		t.Fatalf("Status: %v", err)
	}
	if err := Diagnostics(context.Background(), object, &out); err != nil {
		t.Fatalf("Diagnostics: %v", err)
	}
	if err := Start(context.Background(), object, &out); err != nil {
		t.Fatalf("Start: %v", err)
	}
	if err := Stop(context.Background(), object, &out); err != nil {
		t.Fatalf("Stop: %v", err)
	}
	if err := Restart(context.Background(), object, &out); err != nil {
		t.Fatalf("Restart: %v", err)
	}
	if err := Logs(context.Background(), logstream.Request{Instance: object, Channel: logstream.Boot, Output: logstream.OutputJSONL}, &out); err != nil {
		t.Fatalf("Logs: %v", err)
	}
	logObject := model.Object{
		ID:           "auth-enti-city",
		Provider:     "amazon",
		EntityType:   actions.EntityApp,
		EntityClass:  actions.ClassApp,
		InstanceType: "cloudwatch.log-group",
		Reference:    "/ecs/auth-enti-city",
		Profile:      "prod",
		Region:       "us-east-1",
	}
	if err := Logs(context.Background(), logstream.Request{Instance: logObject, Channel: logstream.Application, Output: logstream.OutputJSONL, Limit: 2, Follow: true}, &out); err != nil {
		t.Fatalf("Tail Logs: %v", err)
	}

	log, err := os.ReadFile(logPath)
	if err != nil {
		t.Fatalf("read aws log: %v", err)
	}
	for _, expected := range []string{
		"--profile prod ec2 describe-instances --region us-east-1 --instance-ids i-123 --output json",
		"--profile prod ec2 describe-instance-status --region us-east-1 --instance-ids i-123 --include-all-instances --output json",
		"--profile prod ec2 start-instances --region us-east-1 --instance-ids i-123 --output json",
		"--profile prod ec2 stop-instances --region us-east-1 --instance-ids i-123 --output json",
		"--profile prod ec2 reboot-instances --region us-east-1 --instance-ids i-123 --output json",
		"--profile prod ec2 get-console-output --region us-east-1 --instance-id i-123 --latest --output json",
		"--profile prod logs tail /ecs/auth-enti-city --region us-east-1 --format detailed --follow",
	} {
		if !strings.Contains(string(log), expected) {
			t.Fatalf("missing %q in aws log:\n%s", expected, string(log))
		}
	}
	if !strings.Contains(out.String(), `"channel":"boot"`) || !strings.Contains(out.String(), `"level":"error"`) {
		t.Fatalf("missing normalized boot log output:\n%s", out.String())
	}
	if !strings.Contains(out.String(), `"channel":"application"`) || !strings.Contains(out.String(), `"source":"cloudwatch.logs-tail"`) {
		t.Fatalf("missing normalized logs tail output:\n%s", out.String())
	}
}

func TestEnsureRunningUsesLiveProviderState(t *testing.T) {
	binDir := t.TempDir()
	awsPath := filepath.Join(binDir, "aws")
	script := `#!/bin/sh
if [ "$1" = "--profile" ]; then
  shift 2
fi
if [ "$1" = "ec2" ] && [ "$2" = "describe-instance-status" ]; then
  printf '%s\n' '{"InstanceStatuses":[{"InstanceState":{"Name":"running"},"InstanceStatus":{"Status":"ok"},"SystemStatus":{"Status":"ok"}}]}'
  exit 0
fi
printf 'unexpected aws invocation: %s\n' "$*" >&2
exit 2
`
	if err := os.WriteFile(awsPath, []byte(script), 0o700); err != nil {
		t.Fatalf("write fake aws: %v", err)
	}
	t.Setenv("PATH", binDir)

	object := model.Object{
		ID:          "auth-01",
		Provider:    "amazon",
		EntityType:  actions.EntityCompute,
		EntityClass: actions.ClassInstance,
		Reference:   "i-123",
		Profile:     "prod",
		Region:      "us-east-1",
		Status:      "stopped",
	}

	if err := ensureRunning(context.Background(), object); err != nil {
		t.Fatalf("ensureRunning should trust live state over stale cache: %v", err)
	}
}

func TestEnsureRunningRejectsLiveStoppedState(t *testing.T) {
	binDir := t.TempDir()
	awsPath := filepath.Join(binDir, "aws")
	script := `#!/bin/sh
if [ "$1" = "--profile" ]; then
  shift 2
fi
if [ "$1" = "ec2" ] && [ "$2" = "describe-instance-status" ]; then
  printf '%s\n' '{"InstanceStatuses":[{"InstanceState":{"Name":"stopped"},"InstanceStatus":{"Status":"not-applicable"},"SystemStatus":{"Status":"not-applicable"}}]}'
  exit 0
fi
printf 'unexpected aws invocation: %s\n' "$*" >&2
exit 2
`
	if err := os.WriteFile(awsPath, []byte(script), 0o700); err != nil {
		t.Fatalf("write fake aws: %v", err)
	}
	t.Setenv("PATH", binDir)

	object := model.Object{
		ID:          "auth-01",
		Provider:    "amazon",
		EntityType:  actions.EntityCompute,
		EntityClass: actions.ClassInstance,
		Reference:   "i-123",
		Profile:     "prod",
		Region:      "us-east-1",
		Status:      "running",
	}

	err := ensureRunning(context.Background(), object)
	if err == nil || !strings.Contains(err.Error(), `instance "auth-01" is stopped`) {
		t.Fatalf("ensureRunning error=%v", err)
	}
}
