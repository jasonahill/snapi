package amazon

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"time"

	"github.com/authenticity-labs/snapi/internal/actions"
	"github.com/authenticity-labs/snapi/internal/model"
)

func Describe(ctx context.Context, object model.Object, stdout io.Writer) error {
	output, err := runAWSForObject(
		ctx,
		object,
		"ec2", "describe-instances",
		"--region", object.Region,
		"--instance-ids", object.Reference,
		"--output", "json",
	)
	if err != nil {
		return fmt.Errorf("describe Amazon instance %q: %w", object.ID, err)
	}
	return writeAWSOutput(stdout, output)
}

func Status(ctx context.Context, object model.Object, stdout io.Writer) error {
	status, err := instanceStatus(ctx, object)
	if err != nil {
		return fmt.Errorf("status Amazon instance %q: %w", object.ID, err)
	}
	return writeJSON(stdout, status)
}

func Diagnostics(ctx context.Context, object model.Object, stdout io.Writer) error {
	output, err := describeInstanceStatus(ctx, object)
	if err != nil {
		return fmt.Errorf("diagnostics Amazon instance %q: %w", object.ID, err)
	}
	return writeAWSOutput(stdout, output)
}

func Start(ctx context.Context, object model.Object, stdout io.Writer) error {
	return instanceStateAction(ctx, object, stdout, actions.Start, "start-instances")
}

func Stop(ctx context.Context, object model.Object, stdout io.Writer) error {
	return instanceStateAction(ctx, object, stdout, actions.Stop, "stop-instances")
}

func Restart(ctx context.Context, object model.Object, stdout io.Writer) error {
	return instanceStateAction(ctx, object, stdout, actions.Restart, "reboot-instances")
}

type EC2Status struct {
	ID             string    `json:"id"`
	Provider       string    `json:"provider"`
	EntityType     string    `json:"entity_type"`
	EntityClass    string    `json:"entity_class"`
	InstanceType   string    `json:"instance_type,omitempty"`
	InstanceClass  string    `json:"instance_class,omitempty"`
	Reference      string    `json:"reference"`
	Region         string    `json:"region"`
	State          string    `json:"state"`
	InstanceStatus string    `json:"instance_status,omitempty"`
	SystemStatus   string    `json:"system_status,omitempty"`
	ObservedAt     time.Time `json:"observed_at"`
}

func instanceStatus(ctx context.Context, object model.Object) (EC2Status, error) {
	output, err := describeInstanceStatus(ctx, object)
	if err != nil {
		return EC2Status{}, err
	}

	var response struct {
		InstanceStatuses []struct {
			InstanceState struct {
				Name string `json:"Name"`
			} `json:"InstanceState"`
			InstanceStatus struct {
				Status string `json:"Status"`
			} `json:"InstanceStatus"`
			SystemStatus struct {
				Status string `json:"Status"`
			} `json:"SystemStatus"`
		} `json:"InstanceStatuses"`
	}
	if err := json.Unmarshal(output, &response); err != nil {
		return EC2Status{}, fmt.Errorf("decode Amazon instance status: %w", err)
	}

	status := EC2Status{
		ID:             object.ID,
		Provider:       object.Provider,
		EntityType:     object.EntityType,
		EntityClass:    object.EntityClass,
		InstanceType:   object.InstanceType,
		InstanceClass:  object.InstanceClass,
		Reference:      object.Reference,
		Region:         object.Region,
		State:          object.Status,
		InstanceStatus: "unknown",
		SystemStatus:   "unknown",
		ObservedAt:     time.Now().UTC(),
	}
	if len(response.InstanceStatuses) > 0 {
		row := response.InstanceStatuses[0]
		if row.InstanceState.Name != "" {
			status.State = row.InstanceState.Name
		}
		if row.InstanceStatus.Status != "" {
			status.InstanceStatus = row.InstanceStatus.Status
		}
		if row.SystemStatus.Status != "" {
			status.SystemStatus = row.SystemStatus.Status
		}
	}
	return status, nil
}

func describeInstanceStatus(ctx context.Context, object model.Object) ([]byte, error) {
	return runAWSForObject(
		ctx,
		object,
		"ec2", "describe-instance-status",
		"--region", object.Region,
		"--instance-ids", object.Reference,
		"--include-all-instances",
		"--output", "json",
	)
}

func instanceStateAction(ctx context.Context, object model.Object, stdout io.Writer, action, awsAction string) error {
	output, err := runAWSForObject(
		ctx,
		object,
		"ec2", awsAction,
		"--region", object.Region,
		"--instance-ids", object.Reference,
		"--output", "json",
	)
	if err != nil {
		return fmt.Errorf("%s Amazon instance %q: %w", action, object.ID, err)
	}
	if len(output) == 0 {
		output, err = json.Marshal(map[string]string{
			"action":      action,
			"id":          object.ID,
			"provider":    object.Provider,
			"reference":   object.Reference,
			"region":      object.Region,
			"status":      "submitted",
			"entity_type": object.EntityType,
		})
		if err != nil {
			return err
		}
	}
	return writeAWSOutput(stdout, output)
}

func runAWSForObject(ctx context.Context, object model.Object, arguments ...string) ([]byte, error) {
	return runAWS(ctx, appendProfile(object.Profile, arguments...)...)
}

func writeJSON(stdout io.Writer, value any) error {
	encoder := json.NewEncoder(stdout)
	encoder.SetIndent("", "  ")
	return encoder.Encode(value)
}

func writeAWSOutput(stdout io.Writer, output []byte) error {
	if len(output) == 0 {
		_, err := fmt.Fprintln(stdout, "{}")
		return err
	}
	if output[len(output)-1] != '\n' {
		output = append(output, '\n')
	}
	_, err := stdout.Write(output)
	return err
}
