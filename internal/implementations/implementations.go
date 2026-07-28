package implementations

import (
	"sort"

	"github.com/authenticity-labs/snapi/internal/actions"
	"github.com/authenticity-labs/snapi/internal/model"
)

func Graph() model.ImplementationGraph {
	items := []model.Implementation{
		implementation("amazon", actions.EntityCompute, actions.ClassInstance, "ec2.instance", "", actions.Connect, "eice", []string{"aws", "ec2-instance-connect", "open-tunnel"}, true),
		implementation("amazon", actions.EntityCompute, actions.ClassInstance, "ec2.instance", "", actions.Describe, "", []string{"aws", "ec2", "describe-instances"}, false),
		implementation("amazon", actions.EntityCompute, actions.ClassInstance, "ec2.instance", "", actions.Status, "", []string{"aws", "ec2", "describe-instance-status"}, false),
		implementation("amazon", actions.EntityCompute, actions.ClassInstance, "ec2.instance", "", actions.Diagnostics, "", []string{"aws", "ec2", "describe-instance-status"}, false),
		implementation("amazon", actions.EntityCompute, actions.ClassInstance, "ec2.instance", "", actions.Logs, "boot", []string{"aws", "ec2", "get-console-output"}, false),
		implementation("amazon", actions.EntityCompute, actions.ClassInstance, "ec2.instance", "", actions.Metrics, "", []string{"aws", "cloudwatch", "get-metric-data"}, false),
		implementation("amazon", actions.EntityCompute, actions.ClassInstance, "ec2.instance", "", actions.Start, "", []string{"aws", "ec2", "start-instances"}, false),
		implementation("amazon", actions.EntityCompute, actions.ClassInstance, "ec2.instance", "", actions.Stop, "", []string{"aws", "ec2", "stop-instances"}, false),
		implementation("amazon", actions.EntityCompute, actions.ClassInstance, "ec2.instance", "", actions.Restart, "", []string{"aws", "ec2", "reboot-instances"}, false),
		implementation("amazon", actions.EntityDNS, actions.ClassDomain, "route53.hosted-zone", "", actions.Describe, "", []string{"aws", "route53", "list-hosted-zones"}, false),
		implementation("amazon", actions.EntityApp, actions.ClassApp, "cloudwatch.log-group", "log-group", actions.Logs, "application", []string{"aws", "logs", "tail", "--follow"}, true),

		implementation("cloudflare", actions.EntityApp, actions.ClassApp, "workers.script", "", actions.Deploy, "", []string{"wrangler", "deploy"}, false),
		implementation("cloudflare", actions.EntityApp, actions.ClassApp, "workers.script", "", actions.Logs, "", []string{"wrangler", "tail"}, true),
		implementation("cloudflare", actions.EntityApp, actions.ClassApp, "workers.script", "", actions.Delete, "", []string{"wrangler", "delete"}, false),
		implementation("cloudflare", actions.EntityApp, actions.ClassApp, "workers.script", "", actions.Rollback, "", []string{"wrangler", "rollback"}, false),
		implementation("cloudflare", actions.EntityApp, actions.ClassApp, "workers.script", "", actions.Describe, "", []string{"wrangler", "deployments", "list", "--json"}, false),

		implementation("cloudflare", actions.EntityStorage, actions.ClassObject, "r2.bucket", "bucket", actions.List, "", []string{"wrangler", "r2", "object", "list"}, false),
		implementation("cloudflare", actions.EntityStorage, actions.ClassObject, "r2.bucket", "bucket", actions.Upload, "", []string{"wrangler", "r2", "object", "put"}, false),
		implementation("cloudflare", actions.EntityStorage, actions.ClassObject, "r2.bucket", "bucket", actions.Download, "", []string{"wrangler", "r2", "object", "get"}, false),
		implementation("cloudflare", actions.EntityStorage, actions.ClassObject, "r2.bucket", "bucket", actions.Delete, "", []string{"wrangler", "r2", "object", "delete"}, false),
		implementation("cloudflare", actions.EntityStorage, actions.ClassObject, "r2.bucket", "bucket", actions.Describe, "", []string{"wrangler", "r2", "bucket", "list"}, false),

		implementation("cloudflare", actions.EntityStorage, actions.ClassKV, "workers.kv.namespace", "namespace", actions.Describe, "", []string{"wrangler", "kv", "namespace", "list"}, false),
		implementation("cloudflare", actions.EntityStorage, actions.ClassKV, "workers.kv.namespace", "namespace", actions.List, "", []string{"wrangler", "kv", "key", "list"}, false),
		implementation("cloudflare", actions.EntityStorage, actions.ClassKV, "workers.kv.namespace", "namespace", actions.Delete, "", []string{"wrangler", "kv", "namespace", "delete"}, false),

		implementation("cloudflare", actions.EntityData, actions.ClassDatabase, "d1.database", "database", actions.Describe, "", []string{"wrangler", "d1", "info"}, false),
		implementation("cloudflare", actions.EntityData, actions.ClassDatabase, "d1.database", "database", actions.Query, "", []string{"wrangler", "d1", "execute"}, false),
		implementation("cloudflare", actions.EntityData, actions.ClassDatabase, "d1.database", "database", actions.Delete, "", []string{"wrangler", "d1", "delete"}, false),

		implementation("cloudflare", actions.EntityDNS, actions.ClassDomain, "cloudflare.zone", "", actions.Describe, "", []string{"cloudflare-api", "GET", "/zones"}, false),
	}

	sort.Slice(items, func(i, j int) bool {
		if items[i].Provider != items[j].Provider {
			return items[i].Provider < items[j].Provider
		}
		if items[i].EntityType != items[j].EntityType {
			return items[i].EntityType < items[j].EntityType
		}
		if items[i].EntityClass != items[j].EntityClass {
			return items[i].EntityClass < items[j].EntityClass
		}
		if items[i].Action != items[j].Action {
			return items[i].Action < items[j].Action
		}
		return items[i].Flavor < items[j].Flavor
	})

	return model.ImplementationGraph{Implementations: items}
}

func implementation(provider, entityType, entityClass, instanceType, instanceClass, action, flavor string, command []string, stream bool) model.Implementation {
	return model.Implementation{
		Provider:      provider,
		EntityType:    entityType,
		EntityClass:   entityClass,
		InstanceType:  instanceType,
		InstanceClass: instanceClass,
		Action:        action,
		Flavor:        flavor,
		Command:       command,
		Stream:        stream,
	}
}
