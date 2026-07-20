package discovery

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"sort"
	"strings"

	"github.com/authenticity-labs/snapi/internal/cache"
	"github.com/authenticity-labs/snapi/internal/model"
)

type awsRow struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Zone   string `json:"zone"`
	Status string `json:"status"`
}

func All(ctx context.Context, force bool) (model.Cache, error) {
	if !force {
		if cached, err := cache.Load(); err == nil && cache.Fresh(cached) {
			return cached, nil
		}
	}
	objects, err := discoverAmazon(ctx)
	if err != nil {
		return model.Cache{}, err
	}
	result := model.Cache{Objects: objects}
	if err := cache.Save(result); err != nil {
		return model.Cache{}, err
	}
	return cache.Load()
}

func Find(ctx context.Context, provider, resource string) (model.Object, error) {
	cached, err := All(ctx, false)
	if err == nil {
		for _, object := range cached.Objects {
			if object.Provider == provider && object.ID == resource {
				return object, nil
			}
		}
	}
	fresh, err := All(ctx, true)
	if err != nil {
		return model.Object{}, err
	}
	for _, object := range fresh.Objects {
		if object.Provider == provider && object.ID == resource {
			return object, nil
		}
	}
	return model.Object{}, fmt.Errorf("%s:%s was not discovered", provider, resource)
}

func discoverAmazon(ctx context.Context) ([]model.Object, error) {
	if _, err := exec.LookPath("aws"); err != nil {
		return nil, fmt.Errorf("AWS CLI was not found in PATH")
	}
	region := strings.TrimSpace(os.Getenv("AWS_REGION"))
	if region == "" {
		region = strings.TrimSpace(os.Getenv("AWS_DEFAULT_REGION"))
	}
	if region == "" {
		out, err := run(ctx, "aws", "configure", "get", "region")
		if err != nil {
			return nil, err
		}
		region = strings.TrimSpace(string(out))
	}
	if region == "" {
		return nil, fmt.Errorf("AWS region is not configured")
	}
	query := `Reservations[].Instances[].{id:InstanceId,name:Tags[?Key=='Name']|[0].Value,zone:Placement.AvailabilityZone,status:State.Name}`
	out, err := run(ctx, "aws", "ec2", "describe-instances", "--region", region, "--query", query, "--output", "json")
	if err != nil {
		return nil, err
	}
	var rows []awsRow
	if err := json.Unmarshal(out, &rows); err != nil {
		return nil, err
	}
	objects := make([]model.Object, 0, len(rows))
	for _, row := range rows {
		if row.Name == "" {
			continue
		}
		objects = append(objects, model.Object{ID: row.Name, Provider: "amazon", Kind: "compute.instance", Reference: row.ID, Region: region, Zone: row.Zone, Status: row.Status, Actions: []string{"connect"}, DefaultAction: "connect", Flavors: []string{"eice"}})
	}
	sort.Slice(objects, func(i, j int) bool { return objects[i].ID < objects[j].ID })
	return objects, nil
}

func run(ctx context.Context, name string, args ...string) ([]byte, error) {
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Env = os.Environ()
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		msg := strings.TrimSpace(stderr.String())
		if msg == "" {
			msg = err.Error()
		}
		return nil, fmt.Errorf("%s", msg)
	}
	return stdout.Bytes(), nil
}
