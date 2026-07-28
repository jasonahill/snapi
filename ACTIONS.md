# SNAPI Action Roadmap

This is a provisional action vocabulary for SNAPI's capability graph. It is intentionally broader than the implemented surface so the instance graph can grow toward normalized actions instead of provider-specific verbs.

The public language remains:

```text
snapi <provider>:<instance> <action>
```

Providers translate normalized actions into native APIs, CLIs, SDKs, and protocols. Users should not need provider terminology.

## Global

`discover`, `describe`, `status`, `list`, `search`, `refresh`, `graph`, `relationships`, `implementations`, `validate`, `history`, `events`, `watch`, `metrics`, `health`, `audit`, `diff`, `export`, `import`, `tag`, `label`, `rename`, `move`, `copy`, `delete`

## Compute

`connect`, `console`, `describe`, `status`, `health`, `logs`, `metrics`, `processes`, `shell`, `copy`, `sync`, `reboot`, `restart`, `start`, `stop`, `terminate`, `resize`, `snapshot`, `restore`, `patch`, `update`, `drain`, `cordon`, `uncordon`, `diagnostics`

For provider instances such as Amazon EC2, `status` should map to the provider's current lifecycle/status API, and `diagnostics` should expose provider-native checks. `health` should only be advertised when SNAPI has a real health source for that entity, such as an application endpoint, API check, agent heartbeat, or provider health primitive.

## Compute Groups

`describe`, `health`, `metrics`, `logs`, `log-split`, `restart-roll`, `restart-all`, `start-all`, `stop-all`, `deploy-roll`, `deploy-all`, `patch-roll`, `patch-all`, `scale`, `balance`, `rebalance`, `snapshot-all`, `restore-all`

## Containers

`describe`, `deploy`, `redeploy`, `rollback`, `scale`, `restart`, `restart-roll`, `restart-all`, `logs`, `log-split`, `shell`, `exec`, `copy`, `events`, `metrics`, `health`, `drain`

## Clusters

`describe`, `scale`, `upgrade`, `drain`, `rebalance`, `health`, `metrics`, `capacity`, `events`, `maintenance`

## Storage

`describe`, `browse`, `list`, `mount`, `unmount`, `copy`, `sync`, `snapshot`, `restore`, `verify`, `encrypt`, `decrypt`, `prune`

## Object Storage

`list`, `browse`, `upload`, `download`, `copy`, `move`, `delete`, `restore`, `archive`, `version`, `verify`, `sync`

## Databases

`describe`, `connect`, `backup`, `restore`, `clone`, `replicate`, `migrate`, `failover`, `upgrade`, `metrics`, `health`, `query`

## Network

`describe`, `routes`, `resolve`, `trace`, `connect`, `disconnect`, `verify`, `health`, `metrics`, `capture`

## DNS

`describe`, `resolve`, `verify`, `records`, `publish`, `withdraw`, `flush`, `health`

## Load Balancers

`describe`, `health`, `metrics`, `drain`, `enable`, `disable`, `routes`, `listeners`

## Registries

`describe`, `list`, `publish`, `pull`, `push`, `verify`, `retag`, `prune`

## Secrets

`describe`, `list`, `rotate`, `encrypt`, `decrypt`, `export`, `verify`, `revoke`

## Certificates

`describe`, `issue`, `renew`, `revoke`, `verify`, `export`

## Identity

`describe`, `users`, `groups`, `roles`, `permissions`, `sessions`, `tokens`, `providers`, `audit`, `health`

## Organization

`describe`, `members`, `applications`, `agents`, `billing`, `usage`, `audit`, `invite`, `remove`, `export`

## Application

`describe`, `deploy`, `rollback`, `logs`, `metrics`, `health`, `connect`, `config`, `secrets`, `versions`, `dependencies`, `topology`

## API

`describe`, `invoke`, `spec`, `publish`, `deprecate`, `versions`, `clients`, `tokens`, `metrics`, `logs`

## Agent

`describe`, `start`, `stop`, `restart`, `logs`, `history`, `tasks`, `schedule`, `pause`, `resume`, `handoff`, `permissions`

## Architecture

`describe`, `graph`, `dependencies`, `validate`, `drift`, `diff`, `publish`, `review`, `history`

## Pipeline

`describe`, `run`, `pause`, `resume`, `cancel`, `approve`, `reject`, `status`, `history`, `logs`, `artifacts`, `rollback`

Pipeline entity types include `release`, `window`, `deployment`, `migration`, `decision`, `feature`, `approval`, `promotion`, and `change`.

## Repositories

`describe`, `branches`, `commits`, `tags`, `history`, `clone`, `pull`, `push`, `sync`, `status`, `review`

## Images

`describe`, `publish`, `pull`, `verify`, `scan`, `sign`, `copy`, `prune`

## Messaging

`describe`, `publish`, `subscribe`, `pause`, `resume`, `drain`, `metrics`

## Observability

`logs`, `metrics`, `events`, `traces`, `alerts`, `health`, `diagnostics`

## Standard Group Actions

`describe`, `logs`, `log-split`, `health`, `metrics`, `restart-roll`, `restart-all`, `deploy-roll`, `deploy-all`, `patch-roll`, `patch-all`, `backup-all`, `restore-all`, `scale`, `rebalance`

## Future auth.enti.city Actions

- `organization:*`: `describe`, `invite`, `remove`, `members`, `applications`, `agents`, `audit`
- `application:*`: `describe`, `deploy`, `rollback`, `connect`, `topology`, `config`, `versions`
- `api:*`: `describe`, `invoke`, `publish`, `spec`, `metrics`, `logs`
- `agent:*`: `describe`, `start`, `stop`, `resume`, `pause`, `handoff`, `history`
- `architecture:*`: `describe`, `graph`, `validate`, `diff`, `publish`, `review`
- `pipeline:*`: `describe`, `run`, `approve`, `reject`, `promote`, `rollback`, `history`, `status`

## Future Provider Domains

- `amazon:*`: compute, storage, network, identity, registry, database, container
- `google:*`: compute, storage, network, identity, registry, database, container
- `cloudflare:*`: dns, tunnel, pages, workers, r2, cache, network, access
- `github:*`: repository, workflow, release, package, codespace
- `linear:*`: issue, project, initiative, cycle, roadmap
- `kubernetes:*`: cluster, namespace, workload, pod, service, ingress
- `docker:*`: image, container, volume, network, registry
- `postgres:*`: database, schema, migration, backup, restore
- `redis:*`: instance, backup, restore, metrics

## Cloudflare Tunnel Connector Lifecycle

A remotely managed Cloudflare Tunnel connector uses the concrete reference
`cloudflare:<name>.tunnel`. SNAPI implements `register`, `start`, `stop`,
`restart`, `status`, `logs`, and `unregister` for this reference through the
host's per-user service supervisor. These actions control the local
`cloudflared` connector; they do not mutate the tunnel's Cloudflare-managed
routes or ingress configuration.
