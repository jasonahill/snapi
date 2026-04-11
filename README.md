# SNAPI

Service Nexus Access Proxy Interface

SNAPI is a command-line interface for operating infrastructure and distributed services through a consistent command model.

Rather than learning the syntax and semantics of every platform, SNAPI introduces a common addressing scheme and operation model that can be adapted to existing systems.

SNAPI does not replace native tools. It provides a consistent interface over them.

---

## Everything Has an Address

Infrastructure has an address.

Services have an address.

Operations have an address.

Learn the address, not the implementation.

---

## Infrastructure References

Infrastructure is referenced using a logical address.

```text
<provider>:<application>.<environment>.<target>
```

Examples:

```text
amazon:example.prod.web
amazon:example.test.db
vmware:example.prod.cluster
docker:example.dev.api
```

The meaning of each segment is intentionally simple:

| Segment | Description |
| --- | --- |
| provider | Infrastructure provider or platform |
| application | Logical application or project |
| environment | Deployment environment |
| target | Service, instance, cluster, or resource |

Commands operate against the logical address.

```sh
snapi amazon:example.prod.web status
snapi amazon:example.prod.web restart
snapi docker:example.dev.api logs
```

---

## Service References

Services are first-class resources.

A service operation is referenced as:

```text
service:<service>.<resource>.<operation>-v<major>
```

Examples:

```text
service:identity.users.query-v1
service:identity.users.retrieve-v1
service:identity.users.create-v1
service:identity.users.replace-v1
service:identity.users.update-v1
service:identity.users.remove-v1
service:identity.users.activate-v1
```

Executing a service operation:

```sh
snapi service:identity.users.query-v1
snapi service:identity.users.retrieve-v1 id=user-42
snapi service:identity.users.create-v1 \
    --body @user.json
```

Service definitions determine how each logical operation is executed. SNAPI standardizes the interface, not the implementation.

---

## Opinionated REST Profile

SNAPI encourages a predictable resource-oriented API style while remaining compatible with existing services.

Lifecycle operations intentionally describe what the client is doing rather than how it is transported.

| Operation | Typical HTTP | Typical Target | Description |
| --- | --- | --- | --- |
| query | GET | `/resources` | Search or enumerate resources. |
| retrieve | GET | `/resources/{id}` | Retrieve a single resource. |
| create | POST | `/resources` | Create a new resource. |
| replace | PUT | `/resources/{id}` | Replace an existing resource. |
| update | PATCH | `/resources/{id}` | Apply a partial modification. |
| remove | DELETE | `/resources/{id}` | Remove a resource. |

Examples:

```text
query     GET    /users
retrieve  GET    /users/{id}
create    POST   /users
replace   PUT    /users/{id}
update    PATCH  /users/{id}
remove    DELETE /users/{id}
```

Operations that represent behavior rather than resource lifecycle are modeled as actions.

Examples:

```text
activate
deactivate
verify
publish
archive
rotate-key
approve
reject
```

Typical mappings:

```text
POST /users/{id}/activate
POST /documents/{id}/publish
POST /keys/{id}/rotate
```

Actions may accept request bodies and return arbitrary responses.

SNAPI treats lifecycle operations as common conventions while allowing services to expose any number of application-specific actions.

---

## Compatibility

Not every service follows the opinionated REST profile.

Many systems expose RPC-style endpoints or custom HTTP mappings.

SNAPI accommodates these implementations through service definitions while preserving a consistent command interface.

The logical operation remains stable even when the underlying transport differs.

---

## Shell Integration

SNAPI is designed to feel like a native shell utility.

Shell integration is a first-class feature.

Supported shells include:

- Bash
- Zsh
- Fish

Completion is context-aware and understands the SNAPI reference grammar.

Example:

```text
snapi am<Tab>
amazon:
snapi amazon:example.pr<Tab>
amazon:example.prev.
amazon:example.prod.
snapi service:id<Tab>
service:identity.
snapi service:identity.users.<Tab>
query-v1
retrieve-v1
create-v1
replace-v1
update-v1
remove-v1
activate-v1
```

Completion should be fast, predictable, and discoverable.

---

## Output

Every command produces structured JSON.

Commands are designed to compose naturally with existing shell tools.

When multiple objects are returned, output should remain suitable for streaming and pipeline processing.

---

## Design Principles

- Everything has an address.
- Prefer logical references over provider-specific identifiers.
- Standardize operations without constraining implementations.
- Produce structured output.
- Compose naturally with existing shell tools.
- Favor discoverability over memorization.
- Minimize provider-specific knowledge.
- Keep the command model consistent across infrastructure and services.

---

## Current Implementation

The current Go implementation exposes the `snap` executable and the following public grammar:

```text
snap <provider>:<resource> [action] [--flavor <flavor>]
```

The implemented action is `connect`. Amazon EC2 Instance Connect Endpoint is the first supported transport.

### Requirements

- Go 1.26+
- AWS CLI v2
- OpenSSH client
- AWS credentials and region available through the normal AWS CLI environment/config chain
- An EC2 Instance Connect Endpoint in the target VPC
- An SSH profile with `IdentityFile`
- The matching public key beside the private key, such as `~/.ssh/jmac.pem.pub` or `~/.ssh/jmac.pub`

SNAPI reads the active SSH profile by running:

```bash
ssh -G amazon:auth-01
```

It uses the resolved `IdentityFile`, finds or derives the corresponding public key, publishes that key temporarily through EC2 Instance Connect, and opens the EICE tunnel.

### SSH Configuration

```sshconfig
Host amazon:* aws:*
    HostName localhost
    HostKeyAlias %n
    User ec2-user
    IdentityFile ~/.ssh/jmac.pem
    IdentitiesOnly yes
    ProxyCommand snap %n %p %r
    ServerAliveInterval 30
    ServerAliveCountMax 5
```

Usage:

```bash
ssh amazon:auth-01
ssh aws:identity
```

Provider aliases:

- `aws`, `amazon` → `amazon`
- `gcp`, `google` → `google`
- `cf`, `cloudflare` → `cloudflare`

Only Amazon is currently implemented.

### Automatic Completion

On the first public execution, SNAPI detects the current shell and installs the matching native completion strategy automatically.

Supported strategies:

- Zsh
- Bash
- Fish

Generated completion and installation state are stored under:

```text
~/.cache/snap/completion/
```

For Zsh and Bash, SNAPI injects a small managed source block into the standard user profile. Fish uses its native completion directory. No prompt is shown.

The installer:

- only owns text between SNAPI markers;
- writes files atomically;
- backs up an existing shell profile before changing it;
- does nothing for unsupported shells;
- never runs during internal transport or completion calls.

Normal `ssh` remains untouched.

---

## Roadmap

The initial focus is intentionally small.

- Infrastructure adapters
- Service definitions
- Intelligent shell completion
- Resource discovery
- Configuration profiles
- Plugin architecture

Future capabilities should extend the existing command model rather than introduce new ones.

---

SNAPI provides a common language for operating systems, infrastructure, and services.

Learn one interface.

Use it everywhere.
