package snapi

import (
	"context"
	"fmt"
	"os"
	"strconv"
	"strings"
	"sync"

	"github.com/authenticity-labs/snapi/internal/reference"
	"github.com/authenticity-labs/snapi/internal/registration"
	"github.com/authenticity-labs/snapi/internal/runstate"
)

// An Option sets one of the identity values a server declares in code.
type Option func(*Server)

// ServerName declares the server's stable name, the first segment of its
// identity. SNAPI_SERVER_NAME overrides it at runtime; if neither is set,
// Initialize fails.
//
// The name is normalized to lower-dash case. It names the server across every
// environment and instance, so it should describe the application rather than
// any particular deployment of it: "heir-fair", not "heir-fair-sand-1".
func ServerName(value string) Option { return func(server *Server) { server.codeName = value } }

// ServerType declares the server's process type, such as "app" or "db".
// SNAPI_SERVER_TYPE overrides it at runtime; if neither is set, Initialize
// fails.
//
// The type distinguishes processes that belong to the same application, and
// selects the build script snapi runs for that class of server. snapi does not
// prescribe what any type means.
func ServerType(value string) Option { return func(server *Server) { server.codeType = value } }

// ServerIdentity is a server's fully resolved identity: the values declared in
// code combined with the environment and instance supplied at runtime.
//
// It is empty until Initialize succeeds.
type ServerIdentity struct {
	// Name is the stable server name, normalized to lower-dash case.
	Name string `json:"name"`
	// Environment is one of sand, test, prev, or prod.
	Environment string `json:"environment"`
	// Type is the process type, such as "app" or "db".
	Type string `json:"type"`
	// Instance is a positive integer distinguishing concurrent servers that
	// otherwise share an identity. It is displayed with at least two digits.
	Instance int `json:"instance"`
}

// RegistrationError reports that launchd registration failed while the
// server's identity resolved successfully.
//
// It is recoverable by design. A server receiving it holds a valid identity
// and runtime ownership, and may continue serving; only supervision is
// missing. Distinguish it with errors.As, and treat every other error from
// Initialize as fatal:
//
//	var registrationErr *snapi.RegistrationError
//	if errors.As(err, &registrationErr) { /* log and continue */ }
type RegistrationError struct{ Err error }

// Error returns the underlying registration failure's message.
func (e *RegistrationError) Error() string { return e.Err.Error() }

// Unwrap returns the underlying registration failure.
func (e *RegistrationError) Unwrap() error { return e.Err }

// Reference returns the canonical local reference for this identity, in the
// form local:<name>.<environment>.<type>-<instance> — for example
// local:heir-fair.sand.app-01. This is the address snapi CLI commands take.
//
// It returns the empty string for an identity that is not valid, including the
// zero value obtained before Initialize succeeds.
func (i ServerIdentity) Reference() string {
	ref, err := reference.NewLocalReference(i.Name, i.Environment, i.Type, i.Instance)
	if err != nil {
		return ""
	}
	return ref.String()
}

// A Server gives a process a snapi identity and holds runtime ownership of it
// for as long as the process runs.
//
// Create one with NewServer, call Initialize once at startup, and Close on
// shutdown. A Server is safe for concurrent use.
type Server struct {
	codeName string
	codeType string

	mu          sync.Mutex
	initialized bool
	identity    ServerIdentity
	lock        *runstate.Lock
}

// NewServer creates an uninitialized Server from the supplied options. Nil
// options are ignored. No identity is resolved and no state is touched until
// Initialize is called.
func NewServer(options ...Option) *Server {
	server := &Server{}
	for _, option := range options {
		if option != nil {
			option(server)
		}
	}
	return server
}

// Identity returns the resolved identity, or the zero value before Initialize
// succeeds.
func (s *Server) Identity() ServerIdentity {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.identity
}

// Initialize resolves the server's identity, takes runtime ownership of it,
// and on macOS may register the process with launchd. Call it once, early in
// startup, before binding a port.
//
// Identity comes from the options given to NewServer, overridden by
// SNAPI_SERVER_NAME and SNAPI_SERVER_TYPE, plus SNAPI_ENVIRONMENT and
// SNAPI_INSTANCE, which have no defaults and must be supplied by the
// deployment. Initialize fails if any of the four is missing or malformed.
//
// Runtime ownership is a local lock, so a second process cannot claim the same
// identity while this one holds it. This is what lets an interactive process
// and a launchd-managed one coexist without both binding the same port: the
// launchd process waits, and takes over when Close releases the lock.
//
// On macOS, the first interactive run of an unregistered server offers to
// register it as a per-user LaunchAgent. The prompt is skipped for
// non-interactive processes, launchd children, CI, containers, identities
// previously declined, and when SNAPI_NO_REGISTER_PROMPT is set. Declining is
// remembered and does not affect the resolved identity.
//
// A registration failure is returned as *RegistrationError and leaves the
// server usable — see RegistrationError. Every other error is fatal.
// Initialize returns an error if called twice.
func (s *Server) Initialize(ctx context.Context) error {
	s.mu.Lock()
	if s.initialized {
		s.mu.Unlock()
		return fmt.Errorf("snapi server is already initialized")
	}
	identity, ref, err := s.resolveIdentity()
	if err != nil {
		s.mu.Unlock()
		return err
	}
	cacheRoot, err := registration.DefaultRoot()
	if err != nil {
		s.mu.Unlock()
		return err
	}
	lock, err := runstate.Acquire(ctx, cacheRoot, ref)
	if err != nil {
		s.mu.Unlock()
		return fmt.Errorf("acquire runtime ownership for %s: %w", ref, err)
	}
	s.identity = identity
	s.lock = lock
	s.initialized = true
	s.mu.Unlock()

	// Identity only. Registering with the operating system is the CLI's job
	// (`snapi local register <runtime>`): a server should not decide, at
	// startup, to install a supervisor unit for itself -- that is an operator
	// action, it needs a terminal to confirm, and it made the library's
	// behaviour depend on whether stdin happened to be a TTY.
	_ = cacheRoot
	return nil
}

// Close releases runtime ownership of the identity, allowing a launchd-managed
// process waiting on the same identity to take over. Defer it immediately
// after a successful Initialize.
//
// Close does not unregister the LaunchAgent; supervision outlives the process,
// which is the point. Remove it with `snapi local:<reference> unregister`.
// Calling Close on a server that was never initialized is a no-op.
func (s *Server) Close() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.lock == nil {
		return nil
	}
	err := s.lock.Close()
	s.lock = nil
	return err
}

func (s *Server) resolveIdentity() (ServerIdentity, reference.LocalReference, error) {
	name := override("SNAPI_SERVER_NAME", s.codeName)
	serverType := override("SNAPI_SERVER_TYPE", s.codeType)
	environment := strings.TrimSpace(os.Getenv("SNAPI_ENVIRONMENT"))
	instanceValue := strings.TrimSpace(os.Getenv("SNAPI_INSTANCE"))

	missing := make([]string, 0, 4)
	if name == "" {
		missing = append(missing, "server name (SNAPI_SERVER_NAME or ServerName)")
	}
	if serverType == "" {
		missing = append(missing, "server type (SNAPI_SERVER_TYPE or ServerType)")
	}
	if environment == "" {
		missing = append(missing, "SNAPI_ENVIRONMENT")
	}
	if instanceValue == "" {
		missing = append(missing, "SNAPI_INSTANCE")
	}
	if len(missing) != 0 {
		return ServerIdentity{}, reference.LocalReference{}, fmt.Errorf("missing required SNAPI identity: %s", strings.Join(missing, ", "))
	}
	instance, err := strconv.Atoi(instanceValue)
	if err != nil {
		return ServerIdentity{}, reference.LocalReference{}, fmt.Errorf("SNAPI_INSTANCE must be a positive integer")
	}
	ref, err := reference.NewLocalReference(name, environment, serverType, instance)
	if err != nil {
		return ServerIdentity{}, reference.LocalReference{}, err
	}
	identity := ServerIdentity{Name: ref.Server, Environment: ref.Environment, Type: ref.Type, Instance: ref.Instance}
	return identity, ref, nil
}

func override(environmentName, codeValue string) string {
	if value := strings.TrimSpace(os.Getenv(environmentName)); value != "" {
		return value
	}
	return strings.TrimSpace(codeValue)
}
