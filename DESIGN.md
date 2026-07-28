# SNAPI — Architecture and Codex Handoff

## Purpose

SNAPI is a configurationless CLI runtime that traverses a logical instance graph and executes standardized actions through provider-native or auth.enti.city-backed implementations.

```text
snapi <provider>:<instance> [action] [arguments]
```

The user should not need to remember proprietary provider terminology. Provider-native words belong behind adapters, in implementation metadata, logs, or explicitly diagnostic output.

## Non-negotiable principles

1. **No SNAPI configuration.** SNAPI borrows existing provider credentials, OpenSSH policy, OpenTofu state, Git context, environment, and auth.enti.city APIs.
2. **Disposable cache only.** Everything under `~/.cache/snapi` is derived and rebuildable.
3. **Instance then action.** Missing action uses an entity type/class default only when safe and obvious.
4. **Standard semantics.** `connect`, `describe`, `logs`, `start`, `stop`, `restart`, `deploy`, `scale`, `backup`, `restore`, `restart-roll`, `restart-all`, and `log-split` must mean the same thing across providers.
5. **JSON-first output.** Document actions write JSON; streaming actions use NDJSON or an interactive/binary stream. Diagnostics go to stderr.
6. **Normal SSH is untouched.** SNAPI launches OpenSSH and injects transport only for SNAPI executions.

## Namespace model

The token before `:` is a namespace, not always a provider.

### Hard-coded auth.enti.city capability namespaces

```text
organization
application
api
agent
architecture
pipeline
```

These namespaces are always visible. Their instances are dynamically discovered from auth.enti.city. `pipeline` includes windows, releases, migrations, decisions, features, and deployments.

### Dynamic provider namespaces

Providers remain first-class peers:

```text
amazon (alias aws)
google (alias gcp)
cloudflare (alias cf)
```

Canonical names are shown in autocomplete. Aliases are accepted only when typed.

### Reserved prefix rule

Reject any dynamic provider name or alias beginning with:

```text
organization
application
api
agent
architecture
pipeline
```

Examples rejected: `applicationhub`, `api-cloud`, `agentplatform`, `architecture-tools`, `pipelineworks`, `organizationx`. This applies to canonical names and aliases. Built-in conflicts should fail tests/startup; third-party conflicts should be ignored and recorded in discovery metadata.

## Abstraction boundary

The public surface is always:

```text
provider:instance action
```

Instances expose provider-neutral classification and behavior:

```text
entity_type
entity_class
action
```

Provider adapters keep the proprietary coordinates needed to execute the action:

```text
instance_type
instance_class
reference
profile/account/project
region/zone
native command
```

For example, `amazon:heirfair.prod.app-01 restart` is public language over a `compute / instance` entity. The fact that the current implementation uses a provider CLI command is adapter detail. Normal document actions should return normalized JSON. Raw provider-shaped output is acceptable only for explicitly diagnostic or debugging surfaces, and those should stay out of the default happy path.

## Canonical references

The preferred public reference is one shell token:

```text
<provider>:<application>.<environment>.<type>
<provider>:<application>.<environment>.<instance>
```

Examples:

```text
amazon:heirfair.prod.app
amazon:heirfair.prod.app-01
cloudflare:heirfair.prod.pages
cloudflare:sand-lot.tunnel
```

The `.tunnel` form is also the lifecycle identity of a locally supervised
connector for a remotely managed Cloudflare Tunnel. It is intentionally the
same reference for registration, service control, status, and logs.

Provider-managed compute instances should carry metadata tags or labels for `application`, `environment`, `type`, `instance`, and `group`. The provider-native ID remains the execution authority and stays in the internal `reference` field. If metadata is absent, adapters may parse a valid provider `Name` such as `heirfair.prod.app-01`; otherwise SNAPI preserves a legacy fallback ID and treats it as unclassified.

Allowed canonical environments are `sand`, `test`, `prev`, and `prod`.

## Graph separation

Never collapse all derived data into one graph.

- `namespaces.json`: public namespace surface and namespace type.
- `providers.json`: provider implementation registrations and aliases.
- `objects.json`: normalized logical/runtime instances.
- future `relationships.json`: logical instance relationships.
- future `implementations.json`: mapping from logical instances to provider implementations.

This prevents provider refreshes and transformations from corrupting logical identity. The current file name still says `objects.json`; the public model should say instance/entity, not object.

Example instance:

```json
{
  "id": "heirfair.prod.app-01",
  "namespace": "amazon",
  "provider": "amazon",
  "entity_type": "compute",
  "entity_class": "instance",
  "instance_type": "ec2.instance",
  "instance_class": "t3.micro",
  "reference": "i-09625...",
  "application": "heirfair",
  "environment": "prod",
  "type": "app",
  "instance": "app-01",
  "group": "heirfair.prod.app",
  "actions": ["connect"],
  "default_action": "connect",
  "flavors": ["eice"]
}
```

Example future logical instance:

```json
{
  "id": "auth-enti-city",
  "namespace": "application",
  "entity_type": "application",
  "entity_class": "application",
  "actions": ["describe", "connect", "deploy", "logs"],
  "default_action": "describe"
}
```

## Discovery authority

- **OpenTofu** is desired topology authority: `tofu state pull`, `tofu graph`, `tofu providers schema -json`, and `tofu show -json <plan>`. Avoid parsing `.tf` directly initially.
- **Provider-owned tooling** is observed runtime authority: existence, IDs, status, health, drift, and currently available capabilities.
- **auth.enti.city** is authority for reserved capability instances.
- **SNAPI** is normalized interaction authority.

Discovery sequence for command execution:

```text
read cache
→ resolve provider/instance
→ targeted refresh if missing or stale
→ live verification through provider tooling when action semantics require it
→ determine entity type/class, actions, default
→ execute implementation
→ opportunistically refresh cache
```

Autocomplete has a different contract: it reads the cached graph only. It must not call provider CLIs or APIs while the shell is rendering candidates. That means state-aware completion is snapshot-aware: actions are the best known set from the last discovery pass, not a live guarantee. Execution remains the authority and must tolerate stale cache by validating current state with the provider tool before performing stateful actions.

Reference completion is staged inside the single token: `amazon:hei<TAB>` can complete `amazon:heirfair.`, `amazon:heirfair.p<TAB>` can complete environments such as `amazon:heirfair.prod.`, and `amazon:heirfair.prod.a<TAB>` can complete both the type reference and matching instance references.

Discovery should be bounded to avoid provider noise:

- `snapi <TAB>` and action completion read cache only.
- `snapi discover` forces a refresh.
- bare `snapi` may bootstrap completion and refresh stale cache.
- normal execution resolves from cache first and performs targeted discovery only on a miss.
- adapters should prefer provider-owned list/status commands, avoid per-instance fanout where a list API can answer, and use backoff/TTL metadata before adding broader discovery loops.

When provider-owned tooling has no inventory command for a resource family, an adapter may call the provider API only by borrowing credentials already owned by that provider tooling or standard provider environment variables. SNAPI still stores no credentials. Cloudflare zone/domain discovery is one example: Wrangler exposes authenticated tokens and zone read permissions, while this Wrangler version does not expose a zone list command.

## Entity Taxonomy

Planned normalized entity type/class pairs:

```text
compute / instance
compute / group
container / cluster
container / service
container / task
storage / volume
storage / object
storage / kv
data / database
network / vpc
network / subnet
network / tunnel
dns / domain
registry / repository
organization / organization
application / application
api / api
agent / agent
architecture / architecture
pipeline / pipeline
```

Provider-native resources map into `instance_type` and `instance_class`. Examples: Amazon EC2 instances use `instance_type: "ec2.instance"` and `instance_class` from the EC2 instance size such as `t3.micro`; Cloudflare R2 buckets use `instance_type: "r2.bucket"` and `instance_class: "bucket"`.

## Action taxonomy

SNAPI maintains a provisional normalized action roadmap in [ACTIONS.md](ACTIONS.md). The list is intentionally expansive and should be refined as implementations land.

The important boundary is stable: instances advertise normalized actions, and providers translate those actions into native APIs, CLIs, SDKs, or protocols. The action graph should eventually bind to the instance graph through `implementations.json`, so `compute/instance -> connect` can resolve differently for provider-owned transports without changing the public language.

`logs` is channel-aware. Instances may expose only the channels SNAPI can actually resolve, such as `boot`, `system`, `kernel`, `agent`, `application`, or `audit`. Running `snapi <provider>:<instance> logs` lists the currently available channels from the cached instance graph. Running `snapi <provider>:<instance> logs <channel>` emits normalized JSONL events. Implemented Amazon mappings include EC2 `boot`, backed by EC2 console output, and CloudWatch log group `application`, backed by `aws logs tail --follow`.

## Group semantics

Groups are first-class instances, not ad hoc selectors. A group resolves into a finite member snapshot, then SNAPI executes the existing individual instance action against each resolved member and merges the output. Groups orchestrate; members act.

Individual examples: `connect`, `restart`, `logs`.

Group examples: `restart-roll`, `restart-all`, `logs`, `log-split`, `start-all`, `stop-all`.

`restart-roll` is not a loop alias; it owns health gates, ordering, maximum unavailable, failure behavior, and rollback semantics.

The first implemented group shapes are provider scope groups and logical type groups discovered from Amazon EC2 inventory:

```text
amazon:region.us-east-1
amazon:zone.us-east-1a
amazon:heirfair.prod.app
```

Group action availability is computed from the finite member snapshot. `logs` fans out to members that support the channel; mutating actions are exposed only when all selected members support the action. `snapi amazon:region.us-east-1 logs boot` fans out to the cached member instances and emits normal per-instance JSONL log events. For an interactive terminal, grouped follow-mode logs render through a Bubble Tea view with one tail pane per member; redirected output remains merged JSONL.

## Current connect trajectory

```text
amazon:auth-01
→ compute / instance
→ default action connect
→ flavor eice
→ OpenSSH wrapper
→ internal SNAPI ProxyCommand
→ EC2 Instance Connect public-key publication
→ EICE tunnel
```

OpenSSH owns config matching, user, keys, agents, certificates, forwarding, terminal behavior, and known_hosts. SNAPI owns target resolution, action selection, and provider transport.

## Completion contract

```text
snapi <TAB>                          namespaces
snapi amazon:<TAB>                   resources
snapi application:<TAB>              auth.enti.city applications
snapi amazon:auth-01 <TAB>            actions
snapi amazon:auth-01 connect --flavor <TAB> flavors
```

`provider:instance` is one shell word. Zsh completion strategies must not insert a space after `:`. Completion strategy scripts are versioned and regenerated when implementation changes.

Completion candidates are cache-only. Provider-backed state can hide or reveal actions only after discovery has observed that state and written a new graph. This is intentional: tab completion must be fast, quiet, and side-effect-free.

## Current scope

Implemented only:

```text
namespace amazon/aws
entity compute/instance
action connect
flavor eice
Amazon discovery through AWS CLI
automatic zsh/bash/fish completion installation
```

## Next implementation sequence

1. Stabilize colon-aware Zsh completion with tests or a shell-level fixture.
2. Add OpenTofu state discovery and provenance.
3. Add namespace/provider/instance cache schemas with explicit cache versions.
4. Add `describe` with JSON output.
5. Add auth.enti.city discovery for reserved capabilities.
6. Add relationship and implementation graphs.
7. Add group instances and group actions.
8. Add Google IAP and Cloudflare transports.

## Non-goals for this baseline

No daemon, local DB, authoritative SNAPI config, custom SSH implementation, destructive actions, speculative provider SDK layer, or heuristic groups treated as authoritative.
