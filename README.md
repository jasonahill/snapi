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
