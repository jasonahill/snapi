# snapi

A simple way to navigate infrastructure and services.

The name can be expanded as *Simple Navigation Access Proxy Interface*, but mostly it is just `snapi`.

Rather than learning the syntax and semantics of every platform, snapi introduces a common addressing scheme and operation model that can be adapted to existing systems.

snapi does not replace native tools. It provides a consistent interface over them.

---

## Platform Logon

SNAPI can authenticate with the auth.enti.city platform under the supervision of an already signed-in web user.

```sh
snapi logon
snapi organizations
snapi logoff
```

`snapi logon` connects to the platform before opening the authorization page. The page selects the only signed-in sponsor automatically, or asks which signed-in user should supervise the CLI, and always requires an explicit **Authorize SNAPI** action.

The browser returns a single-use authorization code. SNAPI exchanges it using PKCE and stores a device-bound DPoP key with the resulting session under:

```text
~/.cache/snapi/credentials/
```

Reusable access and refresh tokens are never sent over the WebSocket or exposed to the browser authorization page. Credential files are written with user-only permissions.

The default registry is the production auth.enti.city platform. Select another registry with either form:

```sh
SNAPI_REGISTRY=https://sand.enti.city snapi logon
snapi logon --registry https://sand.enti.city
```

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

Discovered service metadata determines how each logical operation is executed. snapi standardizes the interface, not the implementation. Service discovery and invocation are not part of the current local-server iteration.

---

## Opinionated REST Profile

snapi encourages a predictable resource-oriented API style while remaining compatible with existing services.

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

snapi treats lifecycle operations as common conventions while allowing services to expose any number of application-specific actions.

---

## Compatibility

Not every service follows the opinionated REST profile.

Many systems expose RPC-style endpoints or custom HTTP mappings.

snapi accommodates these implementations through service definitions while preserving a consistent command interface.

The logical operation remains stable even when the underlying transport differs.

---

## Shell Integration

snapi is designed to feel like a native shell utility.

Shell integration is a first-class feature.

Supported shells include:

- Bash
- Zsh
- Fish

Completion is context-aware and understands the snapi reference grammar.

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

The current Go implementation provides an embedded library for local Go servers and exposes the `snapi` executable. Existing infrastructure connections continue to use:

```text
snapi <provider>:<resource> [action] [--flavor <flavor>]
```

The cloud layer discovers a normalized object graph and dispatches actions by
entity type and class:

- Amazon EC2 instances and logical groups, Route 53 domains, and CloudWatch log
  groups across configured profiles and regions.
- Cloudflare Workers-related resources, KV namespaces, D1 databases, R2
  buckets, Pages projects, tunnels, and zones through Wrangler plus the
  Wrangler-owned API token where the CLI has no inventory command.
- OS-supervised connectors for remotely managed Cloudflare Tunnels, addressed
  by a stable `cloudflare:tunnel <name>` reference.
- Amazon `connect`, `describe`, `status`, `diagnostics`, `start`, `stop`,
  `restart`, and structured instance/group log streaming.
- Cache-only shell completion; interactive command execution performs the live
  provider verification required by the selected action.

Provider-native coordinates stay inside the cached object and implementation
graphs. Public references remain provider-neutral. See [DESIGN.md](DESIGN.md)
for the architecture and [ACTIONS.md](ACTIONS.md) for the normalized action
vocabulary.

### Cloud-managed Tunnel Services

SNAPI can register a `cloudflared` connector for a remotely managed Cloudflare
Tunnel and control it with the same reference on every supported operating
system:

```bash
snapi cloudflare:tunnel sand-lot register
snapi cloudflare:tunnel sand-lot register --token-file /secure/path/tunnel-token

snapi cloudflare:tunnel sand-lot start
snapi cloudflare:tunnel sand-lot stop
snapi cloudflare:tunnel sand-lot restart
snapi cloudflare:tunnel sand-lot status
snapi cloudflare:tunnel sand-lot logs
snapi cloudflare:tunnel sand-lot logs --follow
```

The selector names the resource kind and the tunnel name is its own argument:
`cloudflare:tunnel sand-lot`. The name is explicit -- it is not guessed from a
filename or a discovered tunnel name.
Registration is idempotent for that complete reference; registering it again
replaces the existing OS service.

The tunnel itself remains remotely managed. Routes, hostnames, and ingress
configuration stay in Cloudflare. The local registration owns only the
connector process, which runs:

```text
cloudflared tunnel run --token-file <SNAPI-owned-token-file>
```

`register` on a terminal prompts for the token without echo -- no flag is
needed, because that is the ordinary way a person registers a tunnel. For
automation, supply it through `--token-file`, the `TUNNEL_TOKEN` environment
variable, or standard input; any of those suppresses the prompt. SNAPI copies
the credential into:

```text
~/.cache/snapi/secrets/cloudflare/tunnels/sand-lot.token
```

That file is readable only by the current user. The token value is not embedded
in the launchd plist, systemd unit, Task Scheduler definition, command output,
or the long-running `cloudflared` process arguments. On macOS, the LaunchAgent
label is `snapi.cloudflare.tunnel.sand-lot`, and its runtime alias is:

```text
~/.cache/snapi/runtimes/cloudflare.tunnel.sand-lot
```

The equivalents on Linux and Windows use a systemd user service and a
per-user Task Scheduler task. `unregister` removes the OS service, SNAPI
registration record, and SNAPI-owned token copy:

```bash
snapi cloudflare:tunnel sand-lot unregister
```

Anyone with the tunnel token can run the connector. Store the source token
securely and rotate it in Cloudflare if it may have been exposed.
The prompt reads without echo and keeps the credential out of shell
history and process arguments. Use `--token-file`, `TUNNEL_TOKEN`, or standard
input for non-interactive automation. The credential is never placed in the
long-running `cloudflared` process arguments.

### Embedded Local Servers

A Go server defines only its stable name and process type in code:

```go
server := snapi.NewServer(
    snapi.ServerName("heir-fair"),
    snapi.ServerType("app"),
)

if err := server.Initialize(ctx); err != nil {
    // Identity errors prevent initialization.
    return err
}
defer server.Close()
```

The deployment injects the environment and instance at runtime:

```bash
ENVIRONMENT=sand SERVER_INSTANCE=01 ./heir-fair
```

`SERVER_NAME` and `SERVER_TYPE` may override the code-defined values.
Environment and instance have no defaults and must be supplied at runtime.
SNAPI combines all four values, in order, as
`<server>.<environment>.<type>-<instance>`. The resulting full identity is:

```text
heir-fair.sand.app-01
```

Its canonical local reference is:

```text
local:heir-fair.sand.app-01
```

SNAPI accepts the environments `sand`, `test`, `prev`, and `prod`. Identity names are normalized to lowercase and must use lower-dash case: letters and digits separated by single hyphens. Dots, underscores, repeated hyphens, and leading or trailing hyphens are rejected. Instance numbers are positive integers displayed with at least two digits.

SNAPI does not use annotations, inspect application source, or require a project configuration file.

### Registration

Registration is an operator action, not something a server performs on itself:

```bash
snapi local register /absolute/path/to/runtime
snapi local register /absolute/path/to/runtime --env /path/to/.env
```

Without `--env`, the base file is `.env` beside the runtime. With `--env`, the
supplied path becomes the base file and its directory owns the remaining
layers. SNAPI reads identity with this precedence, from lowest to highest:

```text
.env (or the explicit base file)
.env.local
.env.<environment>
```

`ENVIRONMENT` is resolved after merging the base and local layers, so either
can select `sand`, `test`, `prev`, or `prod`. SNAPI then loads the matching
final layer—for example, `.env.sand`. An environment-specific layer may repeat
the same code but cannot change it, because selecting a different environment
from inside `.env.sand` would make resolution circular.

For example:

```text
SERVER_NAME=heir-fair
SERVER_TYPE=app
SERVER_INSTANCE=01        # optional, defaults to 01
ENVIRONMENT=sand
```

The file is parsed, never executed: no `source`, no interpolation, no command
substitution. Reading four identity values must not run arbitrary
configuration.

The runtime filename does **not** name the registered server. Registration
derives the full name from these four values. For the example above, the OS
registration, local state, and lifecycle reference all represent
`heir-fair.sand.app-01`, even if the supplied executable is simply named
`server`, `api`, or `run`.

Registration performs these steps:

1. Parse and validate the four identity values.
2. Form the full identity and canonical `local:` reference.
3. Create the platform supervisor definition with only the four identity
   variables. Its working directory is the explicit environment file's
   directory, or the runtime directory when `--env` is omitted.
4. Persist the supervisor handle under the canonical identity.
5. Start the supervisor-managed process.

Re-registering the same full identity replaces the previous unit, which is how
a moved or rebuilt runtime is corrected. It does not create a second service.

The supervisor is chosen by platform, each using the one user-level mechanism
that needs no elevation:

| Platform | Mechanism | Location |
| --- | --- | --- |
| macOS | LaunchAgent, `RunAtLoad` + `KeepAlive` | `~/Library/LaunchAgents/` |
| Linux | systemd **user** unit, `Restart=on-failure` | `~/.config/systemd/user/` |
| Windows | Task Scheduler task, restart on failure | `\snapi\` |

A registration records which supervisor created it, so a registration written
on one platform reports that plainly instead of failing obscurely under
another's tooling. Linux user units do not survive logout unless the operator
enables lingering (`loginctl enable-linger`); that remains their choice.

On macOS, System Settings shows a Background Item using the executable basename
instead of the LaunchAgent label. During registration SNAPI therefore creates a
registration-owned executable alias at:

```text
~/.cache/snapi/runtimes/<server>.<environment>.<type>-<instance>
```

The LaunchAgent executes that alias, which points to the supplied runtime. This
makes the full identity visible in System Settings without renaming, copying,
or changing the application runtime. Re-registration updates the alias target;
unregistration removes it.

A supervised process receives only its four identity variables and its working
directory. The interactive shell environment is **not** copied, so a server
must load its own configuration from disk relative to that working directory.
The macOS alias does not change the working directory. With `--env`, the
working directory is the environment file's directory so the supervised server
loads the same `.env` hierarchy registration used. Without `--env`, it is the
directory of the runtime supplied to `snapi local register`.

### Embedded identity

The library resolves identity and nothing else:

```go
server := snapi.NewServer(snapi.ServerName("heir-fair"), snapi.ServerType("app"))
if err := server.Initialize(ctx); err != nil {
    return err
}
defer server.Close()
```

It does not register the process with the operating system. A server deciding
at startup to install a supervisor unit for itself made the library's behaviour
depend on whether stdin happened to be a terminal, and left registration
impossible for any runtime that did not import the library — which is every
runtime that most needed supervising.

### State locations

Registration and runtime state:

```text
~/.cache/snapi/
  cloudflared/
    registrations/     # remotely managed tunnel connector registrations
  registrations/
  runtimes/             # macOS full-identity executable aliases
  run/
  secrets/
    cloudflare/
      tunnels/          # private copies of tunnel run tokens
  state/
```

Logs are kept where each platform already looks, and deliberately **not** under
the cache directory, which is defined as deletable at any time:

| Platform | Logs |
| --- | --- |
| macOS | `~/Library/Logs/snapi/` (visible in Console.app) |
| Linux | journald (`journalctl --user-unit …`) |
| Windows | `%LOCALAPPDATA%\snapi\Logs\` |

On macOS and Windows a log is capped at 16 MiB with two previous generations
retained. Rotation happens immediately before an instance starts — the only
moment the supervisor is guaranteed not to hold the file open, which on Windows
is the difference between a rename that works and one the operating system
refuses. Linux delegates retention to journald.

### Local Lifecycle Commands

Once registered, the CLI resolves a canonical reference through `~/.cache/snapi/registrations/`:

```bash
snapi local:heir-fair.sand.app-01 status
snapi local:heir-fair.sand.app-01 start
snapi local:heir-fair.sand.app-01 stop
snapi local:heir-fair.sand.app-01 restart
snapi local:heir-fair.sand.app-01 logs
snapi local:heir-fair.sand.app-01 logs --follow
snapi local:heir-fair.sand.app-01 unregister
```

`stop` unloads the LaunchAgent but retains its plist and local registration.
`start` loads it again. `unregister` unloads the job and removes the supervisor
unit, local registration, and any registration-owned runtime alias.

Status output distinguishes whether the server is registered, loaded, and running. Lifecycle and status commands produce JSON; logs stream the server's stdout and stderr.

Remote management-platform publication remains deferred. When added, canonical server identity will support idempotent replacement of an existing instance rather than accumulating runtime leases.

### Local Builds

Builds address a server class without an instance number:

```bash
snapi local:heir-fair.sand.app build
snapi local:heir-fair.sand.db build
```

The implicit build target is `default`. Alternate targets select independent scripts without changing the server type:

```bash
snapi local:heir-fair.sand.app build --target ios
snapi local:heir-fair.sand.app build --target android
snapi local:heir-fair.sand.app build --target ios-simulator
```

Target names are normalized to lowercase and enforce the same lower-dash convention as server identity names.

The first interactive build asks for an absolute build-script path. Relative paths and non-executable files are rejected. SNAPI stores one path per server, environment, and type under:

```text
~/.cache/snapi/builds/heir-fair.sand.app/
  default.json
  ios.json
  android.json
```

Subsequent builds execute the cached script. Replace the path explicitly with:

```bash
snapi local:heir-fair.sand.app build \
    --target ios \
    --path /absolute/path/to/build-app
```

Providing `--path` updates that target's cache and executes the new script immediately. `--target` and `--path` may appear in either order. The script runs directly, without an intermediate shell, from the directory containing the script and inherits the invoking build environment.

SNAPI does not prescribe what an `app`, `db`, or other build type performs. For example, a future `db` build script may compile migration tooling, prepare a schema artifact, or build a database container; that policy belongs to the script.

### Requirements

- Go 1.26+
- AWS CLI v2
- OpenSSH client
- AWS credentials and region available through the normal AWS CLI environment/config chain
- An EC2 Instance Connect Endpoint in the target VPC
- An SSH profile with `IdentityFile`
- The matching public key beside the private key, such as `~/.ssh/jmac.pem.pub` or `~/.ssh/jmac.pub`

snapi reads the active SSH profile by running:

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
    ProxyCommand snapi %n %p %r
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

On the first public execution, snapi detects the current shell and installs the matching native completion strategy automatically.

Supported strategies:

- Zsh
- Bash
- Fish

Generated completion and installation state are stored under:

```text
~/.cache/snapi/completion/
```

For Zsh and Bash, snapi injects a small managed source block into the standard user profile. Fish uses its native completion directory. No prompt is shown.

The installer:

- only owns text between snapi markers;
- writes files atomically;
- backs up an existing shell profile before changing it;
- does nothing for unsupported shells;
- never runs during internal transport or completion calls.

Normal `ssh` remains untouched.

---

## Roadmap

The initial focus is intentionally small.

- Infrastructure adapters
- Implicit service discovery
- Intelligent shell completion
- Resource discovery
- Plugin architecture

Future capabilities should extend the existing command model rather than introduce new ones.

---

snapi provides a common language for operating systems, infrastructure, and services.

Learn one interface.

Use it everywhere.
