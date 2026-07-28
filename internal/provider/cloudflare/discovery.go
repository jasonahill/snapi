package cloudflare

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"strings"

	"github.com/authenticity-labs/snapi/internal/actions"
	"github.com/authenticity-labs/snapi/internal/model"
)

func Discover(ctx context.Context) ([]model.Object, error) {
	objects := []model.Object{}
	var failures []string
	successes := 0

	if discovered, err := discoverKV(ctx); err == nil {
		successes++
		objects = append(objects, discovered...)
	} else {
		failures = append(failures, err.Error())
	}

	if discovered, err := discoverD1(ctx); err == nil {
		successes++
		objects = append(objects, discovered...)
	} else {
		failures = append(failures, err.Error())
	}

	if discovered, err := discoverR2(ctx); err == nil {
		successes++
		objects = append(objects, discovered...)
	} else {
		failures = append(failures, err.Error())
	}

	if discovered, err := discoverPages(ctx); err == nil {
		successes++
		objects = append(objects, discovered...)
	} else {
		failures = append(failures, err.Error())
	}

	if discovered, err := discoverTunnels(ctx); err == nil {
		successes++
		objects = append(objects, discovered...)
	} else {
		failures = append(failures, err.Error())
	}

	if discovered, err := discoverDomains(ctx); err == nil {
		successes++
		objects = append(objects, discovered...)
	} else {
		failures = append(failures, err.Error())
	}

	sort.Slice(objects, func(i, j int) bool {
		if objects[i].EntityType != objects[j].EntityType {
			return objects[i].EntityType < objects[j].EntityType
		}
		if objects[i].EntityClass != objects[j].EntityClass {
			return objects[i].EntityClass < objects[j].EntityClass
		}
		return objects[i].ID < objects[j].ID
	})

	if successes == 0 && len(failures) > 0 {
		return nil, fmt.Errorf("discover Cloudflare resources: %s", failures[0])
	}
	return objects, nil
}

func DiscoverOne(ctx context.Context, resource string) (model.Object, error) {
	objects, err := Discover(ctx)
	if err != nil {
		return model.Object{}, err
	}

	var matches []model.Object
	for _, object := range objects {
		if object.ID == resource {
			matches = append(matches, object)
		}
	}

	switch len(matches) {
	case 0:
		return model.Object{}, fmt.Errorf("Cloudflare resource %q was not found", resource)
	case 1:
		return matches[0], nil
	default:
		return model.Object{}, fmt.Errorf("Cloudflare resource %q is ambiguous", resource)
	}
}

func discoverKV(ctx context.Context) ([]model.Object, error) {
	output, err := runWrangler(ctx, "kv", "namespace", "list")
	if err != nil {
		return nil, fmt.Errorf("discover Cloudflare KV namespaces: %w", err)
	}

	var rows []struct {
		ID    string `json:"id"`
		Title string `json:"title"`
	}
	if err := json.Unmarshal(output, &rows); err != nil {
		return nil, fmt.Errorf("decode Cloudflare KV namespaces: %w", err)
	}

	objects := make([]model.Object, 0, len(rows))
	for _, row := range rows {
		name := strings.TrimSpace(row.Title)
		if name == "" {
			name = row.ID
		}
		if name == "" {
			continue
		}
		objects = append(objects, object(name, actions.EntityStorage, actions.ClassKV, "workers.kv.namespace", "namespace", row.ID))
	}
	return objects, nil
}

func discoverD1(ctx context.Context) ([]model.Object, error) {
	output, err := runWrangler(ctx, "d1", "list", "--json")
	if err != nil {
		return nil, fmt.Errorf("discover Cloudflare D1 databases: %w", err)
	}

	var rows []map[string]any
	if err := json.Unmarshal(output, &rows); err != nil {
		return nil, fmt.Errorf("decode Cloudflare D1 databases: %w", err)
	}

	objects := make([]model.Object, 0, len(rows))
	for _, row := range rows {
		name := firstString(row, "name", "database_name", "binding")
		reference := firstString(row, "uuid", "id", "database_id")
		if name == "" {
			name = reference
		}
		if name == "" {
			continue
		}
		objects = append(objects, object(name, actions.EntityData, actions.ClassDatabase, "d1.database", "database", reference))
	}
	return objects, nil
}

func discoverR2(ctx context.Context) ([]model.Object, error) {
	output, err := runWrangler(ctx, "r2", "bucket", "list")
	if err != nil {
		return nil, fmt.Errorf("discover Cloudflare R2 buckets: %w", err)
	}

	names, err := parseR2Buckets(output)
	if err != nil {
		return nil, err
	}

	objects := make([]model.Object, 0, len(names))
	for _, name := range names {
		objects = append(objects, object(name, actions.EntityStorage, actions.ClassObject, "r2.bucket", "bucket", name))
	}
	return objects, nil
}

func discoverPages(ctx context.Context) ([]model.Object, error) {
	output, err := runWrangler(ctx, "pages", "project", "list", "--json")
	if err != nil {
		return nil, fmt.Errorf("discover Cloudflare Pages projects: %w", err)
	}

	var rows []map[string]any
	if err := json.Unmarshal(output, &rows); err != nil {
		return nil, fmt.Errorf("decode Cloudflare Pages projects: %w", err)
	}

	objects := make([]model.Object, 0, len(rows))
	for _, row := range rows {
		name := firstString(row, "name", "project_name", "Project Name")
		reference := firstString(row, "id", "name", "project_name", "Project Name")
		if name == "" {
			name = reference
		}
		if name == "" {
			continue
		}
		objects = append(objects, object(name, actions.EntityApp, actions.ClassStatic, "pages.project", "project", reference))
	}
	return objects, nil
}

func discoverTunnels(ctx context.Context) ([]model.Object, error) {
	output, err := runWrangler(ctx, "tunnel", "list")
	if err != nil {
		return nil, fmt.Errorf("discover Cloudflare tunnels: %w", err)
	}

	rows := parseUnicodeTable(output)
	objects := make([]model.Object, 0, len(rows))
	for _, row := range rows {
		if len(row) < 2 || strings.EqualFold(row[0], "id") {
			continue
		}
		reference := row[0]
		name := row[1]
		if name == "" {
			name = reference
		}
		if name == "" {
			continue
		}
		status := ""
		if len(row) > 2 {
			status = row[2]
		}
		instanceClass := "tunnel"
		if len(row) > 4 && row[4] != "" {
			instanceClass = row[4]
		}
		object := object(name, actions.EntityNetwork, actions.ClassTunnel, "cloudflare.tunnel", instanceClass, reference)
		object.Status = status
		objects = append(objects, object)
	}
	return objects, nil
}

func discoverDomains(ctx context.Context) ([]model.Object, error) {
	response, err := cloudflareRequest(ctx, "/client/v4/zones?per_page=50&order=name")
	if err != nil {
		return nil, fmt.Errorf("discover Cloudflare domains: %w", err)
	}

	var decoded struct {
		Success bool `json:"success"`
		Result  []struct {
			ID     string `json:"id"`
			Name   string `json:"name"`
			Status string `json:"status"`
			Type   string `json:"type"`
		} `json:"result"`
		Errors []struct {
			Message string `json:"message"`
		} `json:"errors"`
	}
	if err := json.Unmarshal(response, &decoded); err != nil {
		return nil, fmt.Errorf("decode Cloudflare domains: %w", err)
	}
	if !decoded.Success {
		return nil, fmt.Errorf("Cloudflare domains API failed: %s", cloudflareErrorMessages(decoded.Errors))
	}

	objects := make([]model.Object, 0, len(decoded.Result))
	for _, row := range decoded.Result {
		name := normalizeDomainName(row.Name)
		if name == "" {
			continue
		}
		instanceClass := row.Type
		if instanceClass == "" {
			instanceClass = "domain"
		}
		object := object(name, actions.EntityDNS, actions.ClassDomain, "cloudflare.zone", instanceClass, row.ID)
		object.Status = row.Status
		objects = append(objects, object)
	}
	return objects, nil
}

func parseR2Buckets(output []byte) ([]string, error) {
	var jsonRows []map[string]any
	if err := json.Unmarshal(output, &jsonRows); err == nil {
		var names []string
		for _, row := range jsonRows {
			name := firstString(row, "name", "bucket", "bucket_name")
			if name != "" {
				names = append(names, name)
			}
		}
		sort.Strings(names)
		return names, nil
	}

	var names []string
	for _, line := range strings.Split(string(output), "\n") {
		line = strings.TrimSpace(line)
		fields := strings.Fields(line)
		if len(fields) == 0 || !r2BucketName(fields[0]) {
			continue
		}
		names = append(names, fields[0])
	}
	sort.Strings(names)
	return names, nil
}

func parseUnicodeTable(output []byte) [][]string {
	var rows [][]string
	for _, line := range strings.Split(string(output), "\n") {
		line = strings.TrimSpace(stripANSI(line))
		if !strings.HasPrefix(line, "│") || !strings.HasSuffix(line, "│") {
			continue
		}

		parts := strings.Split(strings.Trim(line, "│"), "│")
		row := make([]string, 0, len(parts))
		for _, part := range parts {
			value := strings.TrimSpace(part)
			if value != "" {
				row = append(row, value)
			}
		}
		if len(row) > 0 {
			rows = append(rows, row)
		}
	}
	return rows
}

func normalizeDomainName(value string) string {
	return strings.Trim(strings.ToLower(strings.TrimSpace(value)), ".")
}

func stripANSI(value string) string {
	var builder strings.Builder
	inEscape := false
	for index := 0; index < len(value); index++ {
		char := value[index]
		if inEscape {
			if char >= '@' && char <= '~' {
				inEscape = false
			}
			continue
		}
		if char == 0x1b {
			inEscape = true
			continue
		}
		builder.WriteByte(char)
	}
	return builder.String()
}

func r2BucketName(value string) bool {
	if value == "" {
		return false
	}
	lower := strings.ToLower(value)
	if strings.HasPrefix(lower, "name") ||
		strings.HasPrefix(lower, "listing ") ||
		strings.HasPrefix(lower, "created") ||
		strings.HasPrefix(lower, "jurisdiction") ||
		strings.Contains(lower, "wrangler") ||
		strings.Contains(lower, "logs were written") {
		return false
	}
	for _, r := range value {
		if r == '-' || r == '_' || r == '.' || (r >= '0' && r <= '9') || (r >= 'a' && r <= 'z') {
			continue
		}
		return false
	}
	return true
}

func object(id, entityType, entityClass, instanceType, instanceClass, reference string) model.Object {
	return model.Object{
		ID:            id,
		Namespace:     "cloudflare",
		Provider:      "cloudflare",
		EntityType:    entityType,
		EntityClass:   entityClass,
		InstanceType:  instanceType,
		InstanceClass: instanceClass,
		Reference:     reference,
		Actions:       actions.ForEntity(entityType, entityClass),
		DefaultAction: actions.DefaultForEntity(entityType, entityClass),
	}
}

func firstString(row map[string]any, keys ...string) string {
	for _, key := range keys {
		if value, ok := row[key]; ok {
			if text, ok := value.(string); ok && strings.TrimSpace(text) != "" {
				return strings.TrimSpace(text)
			}
		}
	}
	return ""
}
