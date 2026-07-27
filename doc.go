// Package snapi is the embedded library a Go server uses to take on a stable
// snapi identity.
//
// It resolves identity and nothing else. Registering a process with the
// operating system is an operator action performed by the CLI
// (`snapi local register <runtime>`), not something a server does to itself at
// startup.
//
// A server declares only what is stable in code — its name and process type —
// and receives the rest from the runtime environment:
//
//	server := snapi.NewServer(
//		snapi.ServerName("heir-fair"),
//		snapi.ServerType("app"),
//	)
//	if err := server.Initialize(ctx); err != nil {
//		return err // identity errors are fatal
//	}
//	defer server.Close()
//
// Run it with the environment and instance supplied by the deployment:
//
//	SNAPI_ENVIRONMENT=sand SNAPI_INSTANCE=1 ./heir-fair
//
// which yields the identity heir-fair.sand.app-01 and the canonical local
// reference local:heir-fair.sand.app-01, the address every CLI command uses:
//
//	snapi local:heir-fair.sand.app-01 status
//	snapi local:heir-fair.sand.app-01 restart
//	snapi local:heir-fair.sand.app-01 logs --follow
//
// # Scope
//
// This package performs no registration at all.
// Service, resource, and operation registration — the service:<service>.
// <resource>.<operation>-v<major> address space — is a pending design. Do not
// treat any internal package as evidence that it is available; nothing in the
// exported API registers or discovers services.
//
// # Configuration is not inherited
//
// This is the most common source of surprise, and it is deliberate.
//
// A supervised process receives exactly four environment variables —
// SNAPI_SERVER_NAME, SNAPI_SERVER_TYPE, SNAPI_ENVIRONMENT, and SNAPI_INSTANCE
// — plus the recorded working directory. The interactive shell environment is
// not copied. Every other setting an application needs must come from its own
// runtime mechanism.
//
// A server whose configuration is exported by a wrapper script before exec
// will therefore start with none of it under supervision. The supported pattern is
// for the application to load its own configuration at startup, relative to
// its working directory, which snapi preserves:
//
//	godotenv.Load(".env", ".env.local")  // or any equivalent
//
// Reading configuration from disk at startup rather than inheriting it from a
// shell also means a restart always picks up current values. A process that
// captured its environment at launch cannot be corrected by editing a file,
// and gives no indication that it is stale.
//
// # Naming
//
// Environments are sand, test, prev, or prod. Names normalize to lowercase
// lower-dash case: letters and digits separated by single hyphens. Dots,
// underscores, repeated hyphens, and leading or trailing hyphens are rejected.
// Instances are positive integers, displayed with at least two digits.
package snapi
