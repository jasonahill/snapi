package amazon

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"strings"

	"github.com/authenticity-labs/snapi/internal/actions"
	"github.com/authenticity-labs/snapi/internal/model"
	"github.com/authenticity-labs/snapi/internal/reference"
)

type instanceRow struct {
	ID              string `json:"id"`
	Name            string `json:"name"`
	Application     string `json:"application"`
	Environment     string `json:"environment"`
	LogicalType     string `json:"type"`
	LogicalInstance string `json:"instance"`
	Group           string `json:"group"`
	Zone            string `json:"zone"`
	Status          string `json:"status"`
	InstanceType    string `json:"instanceType"`
}

type hostedZoneRow struct {
	ID     string `json:"Id"`
	Name   string `json:"Name"`
	Config struct {
		PrivateZone bool `json:"PrivateZone"`
	} `json:"Config"`
}

type logGroupRow struct {
	Name string `json:"logGroupName"`
	ARN  string `json:"logGroupArn"`
}

func Discover(ctx context.Context) ([]model.Object, error) {
	objects := []model.Object{}
	var failures []string
	successes := 0

	for _, profile := range discoverProfiles(ctx) {
		discovered, err := discoverDomains(ctx, profile)
		if err != nil {
			failures = append(failures, err.Error())
		} else {
			successes++
			objects = append(objects, discovered...)
		}

		regions := discoverRegions(ctx, profile)
		if len(regions) == 0 {
			continue
		}
		for _, region := range regions {
			discovered, err := discoverLogGroups(ctx, profile, region)
			if err != nil {
				failures = append(failures, err.Error())
			} else {
				successes++
				objects = append(objects, discovered...)
			}

			discovered, err = discoverRegion(ctx, profile, region)
			if err != nil {
				failures = append(failures, err.Error())
				continue
			}
			successes++
			objects = append(objects, discovered...)
		}
	}
	objects = append(objects, computeGroups(objects)...)

	sort.Slice(objects, func(i, j int) bool {
		if objects[i].ID != objects[j].ID {
			return objects[i].ID < objects[j].ID
		}
		if objects[i].Profile != objects[j].Profile {
			return objects[i].Profile < objects[j].Profile
		}
		return objects[i].Region < objects[j].Region
	})

	if successes == 0 && len(failures) > 0 {
		return nil, fmt.Errorf("discover Amazon instances: %s", failures[0])
	}

	return objects, nil
}

func discoverLogGroups(ctx context.Context, profile, region string) ([]model.Object, error) {
	output, err := runAWSForProfile(
		ctx,
		profile,
		"logs", "describe-log-groups",
		"--region", region,
		"--max-items", "100",
		"--output", "json",
	)
	if err != nil {
		return nil, fmt.Errorf("discover Amazon log groups: %w", err)
	}

	var response struct {
		LogGroups []logGroupRow `json:"logGroups"`
	}
	if err := json.Unmarshal(output, &response); err != nil {
		return nil, fmt.Errorf("decode Amazon log groups: %w", err)
	}

	objects := make([]model.Object, 0, len(response.LogGroups))
	for _, row := range response.LogGroups {
		name := logGroupInstanceID(row.Name)
		if name == "" || row.Name == "" {
			continue
		}
		objects = append(objects, model.Object{
			ID:            name,
			Namespace:     "amazon",
			Provider:      "amazon",
			EntityType:    actions.EntityApp,
			EntityClass:   actions.ClassApp,
			InstanceType:  "cloudwatch.log-group",
			InstanceClass: "log-group",
			Reference:     row.Name,
			Profile:       profile,
			Region:        region,
			Actions:       []string{actions.Describe, actions.Logs},
			DefaultAction: actions.Logs,
			LogChannels:   []string{"application"},
		})
	}
	return objects, nil
}

func computeGroups(objects []model.Object) []model.Object {
	type groupState struct {
		id          string
		application string
		environment string
		typ         string
		profile     string
		region      string
		zone        string
		members     []string
		memberIndex map[string]struct{}
		channels    map[string]int
		actions     map[string]int
	}

	groups := map[string]*groupState{}
	add := func(id string, object model.Object) {
		key := object.Profile + "\x00" + id
		group, ok := groups[key]
		if !ok {
			group = &groupState{
				id:          id,
				profile:     object.Profile,
				region:      object.Region,
				memberIndex: map[string]struct{}{},
				channels:    map[string]int{},
				actions:     map[string]int{},
			}
			if object.Group != "" && id == object.Group {
				group.application = object.Application
				group.environment = object.Environment
				group.typ = object.Type
			}
			if strings.HasPrefix(id, "zone.") {
				group.zone = object.Zone
			}
			groups[key] = group
		}
		if _, ok := group.memberIndex[object.ID]; ok {
			return
		}
		group.memberIndex[object.ID] = struct{}{}
		group.members = append(group.members, object.ID)
		for _, channel := range object.LogChannels {
			group.channels[channel]++
		}
		for _, action := range object.Actions {
			group.actions[action]++
		}
	}

	for _, object := range objects {
		if object.Provider != "amazon" || object.EntityType != actions.EntityCompute || object.EntityClass != actions.ClassInstance {
			continue
		}
		if object.Region != "" {
			add("region."+object.Region, object)
		}
		if object.Zone != "" {
			add("zone."+object.Zone, object)
		}
		if object.Group != "" {
			add(object.Group, object)
		}
	}

	out := make([]model.Object, 0, len(groups))
	for _, group := range groups {
		if len(group.members) == 0 {
			continue
		}
		sort.Strings(group.members)
		var logChannels []string
		for channel, count := range group.channels {
			if count == len(group.members) {
				logChannels = append(logChannels, channel)
			}
		}
		sort.Strings(logChannels)
		groupActions := actionsSupportedByAll(group.actions, len(group.members))
		out = append(out, model.Object{
			ID:            group.id,
			Namespace:     "amazon",
			Provider:      "amazon",
			EntityType:    actions.EntityCompute,
			EntityClass:   actions.ClassGroup,
			InstanceType:  groupInstanceType(group.application, group.environment, group.typ),
			InstanceClass: groupClass(group.id),
			Reference:     group.id,
			Application:   group.application,
			Environment:   group.environment,
			Type:          group.typ,
			Profile:       group.profile,
			Region:        group.region,
			Zone:          group.zone,
			Actions:       groupActions,
			DefaultAction: actions.DefaultForEntity(actions.EntityCompute, actions.ClassGroup),
			LogChannels:   logChannels,
			Members:       group.members,
		})
	}
	return out
}

func actionsSupportedByAll(counts map[string]int, members int) []string {
	ordered := []string{
		actions.Describe,
		actions.Logs,
		actions.Status,
		actions.Diagnostics,
		actions.Start,
		actions.Stop,
		actions.Restart,
	}
	var out []string
	for _, action := range ordered {
		if action == actions.Describe {
			out = append(out, action)
			continue
		}
		if count := counts[action]; count == members {
			out = append(out, action)
		}
	}
	return out
}

func groupInstanceType(application, environment, typ string) string {
	if application != "" && environment != "" && typ != "" {
		return "snapi.logical-type"
	}
	return "snapi.scope"
}

func groupClass(id string) string {
	if strings.HasPrefix(id, "region.") {
		return "region"
	}
	if strings.HasPrefix(id, "zone.") {
		return "zone"
	}
	return "group"
}

func logGroupInstanceID(name string) string {
	name = strings.Trim(strings.TrimSpace(name), "/")
	for _, prefix := range []string{"ecs/", "aws/lambda/"} {
		name = strings.TrimPrefix(name, prefix)
	}
	name = strings.ReplaceAll(name, "/", ".")
	return strings.ToLower(name)
}

func discoverDomains(ctx context.Context, profile string) ([]model.Object, error) {
	output, err := runAWSForProfile(
		ctx,
		profile,
		"route53", "list-hosted-zones",
		"--output", "json",
	)
	if err != nil {
		return nil, fmt.Errorf("discover Amazon domains: %w", err)
	}

	var response struct {
		HostedZones []hostedZoneRow `json:"HostedZones"`
	}
	if err := json.Unmarshal(output, &response); err != nil {
		return nil, fmt.Errorf("decode Amazon domains: %w", err)
	}

	objects := make([]model.Object, 0, len(response.HostedZones))
	for _, row := range response.HostedZones {
		name := normalizeDomainName(row.Name)
		if name == "" {
			continue
		}
		instanceClass := "public"
		if row.Config.PrivateZone {
			instanceClass = "private"
		}
		objects = append(objects, model.Object{
			ID:            name,
			Namespace:     "amazon",
			Provider:      "amazon",
			EntityType:    actions.EntityDNS,
			EntityClass:   actions.ClassDomain,
			InstanceType:  "route53.hosted-zone",
			InstanceClass: instanceClass,
			Reference:     normalizeHostedZoneID(row.ID),
			Profile:       profile,
			Actions:       actions.ForEntity(actions.EntityDNS, actions.ClassDomain),
			DefaultAction: actions.DefaultForEntity(actions.EntityDNS, actions.ClassDomain),
		})
	}
	return objects, nil
}

func discoverRegion(ctx context.Context, profile, region string) ([]model.Object, error) {
	query := `Reservations[].Instances[].{id:InstanceId,name:Tags[?Key=='Name']|[0].Value,application:Tags[?Key=='application']|[0].Value,environment:Tags[?Key=='environment']|[0].Value,type:Tags[?Key=='type']|[0].Value,instance:Tags[?Key=='instance']|[0].Value,group:Tags[?Key=='group']|[0].Value,zone:Placement.AvailabilityZone,status:State.Name,instanceType:InstanceType}`
	output, err := runAWSForProfile(
		ctx,
		profile,
		"ec2", "describe-instances",
		"--region", region,
		"--query", query,
		"--output", "json",
	)
	if err != nil {
		return nil, fmt.Errorf("discover Amazon instances: %w", err)
	}

	var rows []instanceRow
	if err := json.Unmarshal(output, &rows); err != nil {
		return nil, fmt.Errorf("decode Amazon discovery: %w", err)
	}

	objects := make([]model.Object, 0, len(rows))
	for _, row := range rows {
		identity := canonicalIdentity(row)
		if identity.id == "" {
			continue
		}
		objects = append(objects, model.Object{
			ID:            identity.id,
			Namespace:     "amazon",
			Provider:      "amazon",
			EntityType:    actions.EntityCompute,
			EntityClass:   actions.ClassInstance,
			InstanceType:  "ec2.instance",
			InstanceClass: row.InstanceType,
			Reference:     row.ID,
			Application:   identity.application,
			Environment:   identity.environment,
			Type:          identity.typ,
			Instance:      identity.instance,
			Group:         identity.group,
			Profile:       profile,
			Region:        region,
			Zone:          row.Zone,
			Status:        row.Status,
			Actions:       actionsForStatus(row.Status),
			DefaultAction: defaultActionForStatus(row.Status),
			Flavors:       []string{"eice"},
			LogChannels:   logChannelsForStatus(row.Status),
		})
	}

	return objects, nil
}

type logicalIdentity struct {
	id          string
	application string
	environment string
	typ         string
	instance    string
	group       string
}

func canonicalIdentity(row instanceRow) logicalIdentity {
	application := strings.ToLower(strings.TrimSpace(row.Application))
	environment := strings.ToLower(strings.TrimSpace(row.Environment))
	typ := strings.ToLower(strings.TrimSpace(row.LogicalType))
	instance := strings.ToLower(strings.TrimSpace(row.LogicalInstance))
	group := strings.ToLower(strings.TrimSpace(row.Group))

	if reference.ValidApplication(application) &&
		reference.ValidEnvironment(environment) &&
		reference.ValidType(typ) &&
		reference.ValidInstance(instance) {
		if group == "" {
			group = reference.GroupID(application, environment, typ)
		}
		return logicalIdentity{
			id:          reference.InstanceID(application, environment, instance),
			application: application,
			environment: environment,
			typ:         typ,
			instance:    instance,
			group:       group,
		}
	}

	if ref, ok := reference.ParseLocal(strings.ToLower(strings.TrimSpace(row.Name))); ok && ref.Kind == reference.Instance {
		return logicalIdentity{
			id:          reference.InstanceID(ref.Application, ref.Environment, ref.Instance),
			application: ref.Application,
			environment: ref.Environment,
			typ:         ref.Type,
			instance:    ref.Instance,
			group:       reference.GroupID(ref.Application, ref.Environment, ref.Type),
		}
	}

	return logicalIdentity{id: strings.TrimSpace(row.Name)}
}

func logChannelsForStatus(status string) []string {
	if status == "terminated" {
		return nil
	}
	return []string{"boot"}
}

func normalizeDomainName(value string) string {
	return strings.Trim(strings.ToLower(strings.TrimSpace(value)), ".")
}

func normalizeHostedZoneID(value string) string {
	value = strings.TrimSpace(value)
	value = strings.TrimPrefix(value, "/hostedzone/")
	return value
}

func actionsForStatus(status string) []string {
	switch status {
	case "running":
		return []string{
			actions.Connect,
			actions.Describe,
			actions.Logs,
			actions.Status,
			actions.Diagnostics,
			actions.Stop,
			actions.Restart,
		}
	case "stopped":
		return []string{
			actions.Describe,
			actions.Logs,
			actions.Status,
			actions.Diagnostics,
			actions.Start,
		}
	case "pending", "stopping", "shutting-down":
		return []string{
			actions.Describe,
			actions.Logs,
			actions.Status,
			actions.Diagnostics,
		}
	case "terminated":
		return []string{
			actions.Describe,
		}
	default:
		return []string{
			actions.Describe,
			actions.Logs,
			actions.Status,
			actions.Diagnostics,
		}
	}
}

func defaultActionForStatus(status string) string {
	if status == "running" {
		return actions.Connect
	}
	return actions.Describe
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
		return model.Object{}, fmt.Errorf("Amazon resource %q was not found", resource)
	case 1:
		return matches[0], nil
	default:
		return model.Object{}, fmt.Errorf("Amazon resource %q is ambiguous", resource)
	}
}
