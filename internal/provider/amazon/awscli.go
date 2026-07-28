package amazon

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"sort"
	"strings"
)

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

func runAWSForProfile(ctx context.Context, profile string, arguments ...string) ([]byte, error) {
	if profile != "" {
		arguments = append([]string{"--profile", profile}, arguments...)
	}
	return runAWS(ctx, arguments...)
}

func discoverProfiles(ctx context.Context) []string {
	output, err := runAWS(ctx, "configure", "list-profiles")
	if err != nil {
		return []string{""}
	}

	seen := map[string]bool{}
	var profiles []string
	for _, line := range strings.Split(string(output), "\n") {
		profile := strings.TrimSpace(line)
		if profile == "" || seen[profile] {
			continue
		}
		seen[profile] = true
		profiles = append(profiles, profile)
	}
	if len(profiles) == 0 {
		return []string{""}
	}
	sort.Strings(profiles)
	return profiles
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
		return "", errors.New("AWS region is not configured")
	}
	return region, nil
}

func resolveProfileRegion(ctx context.Context, profile string) (string, error) {
	if profile == "" {
		return resolveRegion(ctx)
	}

	output, err := runAWSForProfile(ctx, profile, "configure", "get", "region")
	if err != nil {
		return "", fmt.Errorf("resolve AWS region for profile %q: %w", profile, err)
	}

	region := strings.TrimSpace(string(output))
	if region == "" {
		return "", fmt.Errorf("AWS region is not configured for profile %q", profile)
	}
	return region, nil
}

func discoverRegions(ctx context.Context, profile string) []string {
	regions := commonRegions()
	if seed, err := resolveProfileRegion(ctx, profile); err == nil {
		regions = append([]string{seed}, regions...)
	}

	seen := map[string]bool{}
	out := make([]string, 0, len(regions))
	for _, region := range regions {
		region = strings.TrimSpace(region)
		if region == "" || seen[region] {
			continue
		}
		seen[region] = true
		out = append(out, region)
	}
	sort.Strings(out)
	return out
}

func discoverAllRegions(ctx context.Context, profile string) []string {
	regions := discoverRegions(ctx, profile)
	seed := "us-east-1"
	if len(regions) > 0 {
		seed = regions[0]
	}

	output, err := runAWSForProfile(
		ctx,
		profile,
		"ec2", "describe-regions",
		"--region", seed,
		"--all-regions",
		"--query", "Regions[].RegionName",
		"--output", "json",
	)
	if err != nil {
		return regions
	}

	var discovered []string
	if json.Unmarshal(output, &discovered) != nil || len(discovered) == 0 {
		return regions
	}

	seen := map[string]bool{}
	out := make([]string, 0, len(discovered))
	for _, region := range discovered {
		region = strings.TrimSpace(region)
		if region == "" || seen[region] {
			continue
		}
		seen[region] = true
		out = append(out, region)
	}
	sort.Strings(out)
	return out
}

func commonRegions() []string {
	return []string{"us-east-1", "us-east-2", "us-west-1", "us-west-2"}
}
