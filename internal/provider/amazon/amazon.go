package amazon

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"
)

type Request struct {
	Resource      string
	Port          uint16
	User          string
	PublicKeyPath string
	Stdin         io.Reader
	Stdout        io.Writer
	Stderr        io.Writer
}

type instance struct {
	ID               string
	AvailabilityZone string
}

func Proxy(ctx context.Context, request Request) error {
	if _, err := exec.LookPath("aws"); err != nil {
		return errors.New("AWS CLI was not found in PATH")
	}

	region, err := resolveRegion(ctx)
	if err != nil {
		return err
	}

	target, err := resolveInstance(ctx, region, request.Resource)
	if err != nil {
		return err
	}

	if err := publishPublicKey(ctx, region, target, request.User, request.PublicKeyPath); err != nil {
		return err
	}

	return openTunnel(
		ctx,
		region,
		target.ID,
		request.Port,
		request.Stdin,
		request.Stdout,
		request.Stderr,
	)
}

func resolveRegion(ctx context.Context) (string, error) {
	for _, name := range []string{"AWS_REGION", "AWS_DEFAULT_REGION"} {
		if value := strings.TrimSpace(os.Getenv(name)); value != "" {
			return value, nil
		}
	}

	output, err := runAWS(ctx, "configure", "get", "region")
	if err != nil {
		return "", fmt.Errorf("resolve AWS region: %w", err)
	}

	region := strings.TrimSpace(string(output))
	if region == "" {
		return "", errors.New(
			"AWS region is not configured; set AWS_REGION, AWS_DEFAULT_REGION, or configure a default AWS CLI region",
		)
	}

	return region, nil
}

func resolveInstance(ctx context.Context, region, resource string) (instance, error) {
	query := `Reservations[].Instances[].{id:InstanceId,availabilityZone:Placement.AvailabilityZone}`

	output, err := runAWS(
		ctx,
		"ec2", "describe-instances",
		"--region", region,
		"--filters",
		"Name=tag:Name,Values="+resource,
		"Name=instance-state-name,Values=running",
		"--query", query,
		"--output", "json",
	)
	if err != nil {
		return instance{}, fmt.Errorf("resolve instance %q: %w", resource, err)
	}

	var matches []struct {
		ID               string `json:"id"`
		AvailabilityZone string `json:"availabilityZone"`
	}

	if err := json.Unmarshal(output, &matches); err != nil {
		return instance{}, fmt.Errorf("decode AWS instance lookup: %w", err)
	}

	switch len(matches) {
	case 0:
		return instance{}, fmt.Errorf("no running EC2 instance found with Name=%q", resource)
	case 1:
		return instance{
			ID:               matches[0].ID,
			AvailabilityZone: matches[0].AvailabilityZone,
		}, nil
	default:
		var ids []string
		for _, match := range matches {
			ids = append(ids, match.ID)
		}
		return instance{}, fmt.Errorf(
			"multiple running EC2 instances found with Name=%q: %s",
			resource,
			strings.Join(ids, ", "),
		)
	}
}

func publishPublicKey(
	ctx context.Context,
	region string,
	target instance,
	user, publicKeyPath string,
) error {
	_, err := runAWS(
		ctx,
		"ec2-instance-connect", "send-ssh-public-key",
		"--region", region,
		"--instance-id", target.ID,
		"--availability-zone", target.AvailabilityZone,
		"--instance-os-user", user,
		"--ssh-public-key", "file://"+publicKeyPath,
	)
	if err != nil {
		return fmt.Errorf("publish SSH public key: %w", err)
	}

	return nil
}

func openTunnel(
	ctx context.Context,
	region, instanceID string,
	port uint16,
	stdin io.Reader,
	stdout, stderr io.Writer,
) error {
	command := exec.CommandContext(
		ctx,
		"aws",
		"ec2-instance-connect", "open-tunnel",
		"--region", region,
		"--instance-id", instanceID,
		"--remote-port", fmt.Sprintf("%d", port),
	)

	command.Stdin = stdin
	command.Stdout = stdout
	command.Stderr = stderr
	command.Env = os.Environ()

	if err := command.Run(); err != nil {
		return fmt.Errorf("open EICE tunnel: %w", err)
	}

	return nil
}

func runAWS(ctx context.Context, arguments ...string) ([]byte, error) {
	command := exec.CommandContext(ctx, "aws", arguments...)
	command.Env = os.Environ()

	var stdout bytes.Buffer
	var stderr bytes.Buffer
	command.Stdout = &stdout
	command.Stderr = &stderr

	if err := command.Run(); err != nil {
		message := strings.TrimSpace(stderr.String())
		if message == "" {
			message = err.Error()
		}
		return nil, errors.New(message)
	}

	return stdout.Bytes(), nil
}
