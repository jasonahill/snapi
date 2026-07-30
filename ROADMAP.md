# 🏎️ `snapi` Architecture & Design Specification

**Secure Native API (`snapi`) — Built-In Cryptographic Context & Runtime Protection Framework**

`snapi` is a zero-dependency, standard-library-only Go security framework designed for high-performance, multi-tenant enterprise architectures. It treats application security not as an external infrastructure concern, such as sidecars, but as an immutable parameter of the application runtime and memory space.

---

## 1. The Core Naming Taxonomy & Metaphor

| Component | Technical Role | System Metaphor |
| :--- | :--- | :--- |
| **`snapi`** | Root Library / Core Engine | **The Vehicle:** The base runtime framework embedding standard-library crypto and system boundaries. |
| **`passenger`** | Request-Scoped Context | **The Passenger:** The thread-isolated cryptographic state machine carrying transient data encryption keys (DEKs). |
| **`shotgun`** | Async Policy Evaluator | **Riding Shotgun:** The asynchronous in-app gateway library monitoring request thresholds and system anomalies. |
| **`front-seat`** | Ingress Stream Filter | **Front Seat:** Ingress middleware intercepting traffic at the raw HTTP/TCP serialization boundary. |
| **`back-seat`** | Egress Data Sanitizer | **Back Seat:** Egress interceptor executing memory zeroization and preventing leakage before network flush. |

---

## 2. The Machinery Sequence Design

The framework connects network socket deserialization directly to CPU execution threads and database transaction spaces. **No backseat driving allowed**—the egress layer operates as a strict condition-enforcement block, relying entirely on async `shotgun` worker satisfaction.

```text
[ Incoming TCP Connection ]
            │
            ▼
⚡️ [ front-seat Ingress ]
   └──► Deserialization / Structural Integrity Checks
            │
            ▼
🚀 [ shotgun Context Pipeline ]
   └──► Spawns Async Verification Workers & Queues
            │
            ▼
🛠️ [ Developer's Business Handler ]
   └──► Standard Code Execution (Unaware of Security Layer)
            │
            ▼
🔒 [ passenger Memory Block ]
   └──► Holds Response Thread Until Shotgun Signals "Clear"
            │
            ▼
🛑 [ back-seat Egress ]
   └──► Data Leakage Sweep & Heap Memory Zeroization
            │
            ▼
[ Clean Response over Network ]
```

---

## 3. Comprehensive Security Hardening Checklist

### Go Binary Compilation Tuning

- [ ] **Strip binary symbols:** Build with `-ldflags="-s -w"` to completely destroy symbol tables and DWARF data.
- [ ] **Remove compilation paths:** Compile with `-trimpath` to erase structural path names from panic traces.
- [ ] **Disable runtime tracing:** Set `PR_SET_DUMPABLE` to `0` inside your Go binary `init()` block via `sysctl/prctl`.
- [ ] **Prevent swap leaks:** Pin critical cryptographic memory byte slices using `syscall.Mlock` to prevent filesystem swap writing.
- [ ] **Explicit memory zeroization:** Overwrite cryptographic slices with `0x00` immediately after use to clear the runtime heap.

### Container OS Layer Optimization

- [ ] **Drop interactive shells:** Use `distroless/static` or `scratch` base images to completely remove `sh`, `bash`, and `cat`.
- [ ] **Neuter package managers:** Eliminate tool chains like `apt`, `apk`, or `yum` from your final deployment layout.
- [ ] **Remove system binaries:** Strip utilities like `curl`, `wget`, `socat`, and `gdb` to break exploitation pipelines.
- [ ] **Set read-only filesystem:** Mount the container filesystem as a strict read-only entity (`readOnlyRootFilesystem: true`).

### Host Process Identity and Permissions

- [ ] **Ban root execution:** Enforce non-root execution inside the container runtime specification (`runAsNonRoot: true`).
- [ ] **Drop Linux capabilities:** Strip all host-level capabilities, ensuring `SYS_PTRACE` is explicitly removed.
- [ ] **Block privilege escalation:** Enforce `allowPrivilegeEscalation: false` to break host system call elevation scripts.
- [ ] **Isolate process space:** Deny the container access to host PID mapping spaces to obscure adjacent system processes.

### Network Stack and Socket Containment

- [ ] **Restrict egress targets:** Hard-code firewall or container network policies to accept connections *only* to Postgres and your HSM.
- [ ] **Isolate localhost traffic:** Protect Unix domain sockets and loopback interfaces from cross-process packet sniffing.
- [ ] **Enforce mTLS pathways:** Ensure database communication binds to static client certificates, rejecting non-mTLS connection setups.

### Key Management Principles

- [ ] **Never extract master keys:** The Key Encryption Key (KEK) must remain sealed inside the physical/cloud HSM hardware forever.
- [ ] **Implement Envelope Encryption:** Utilize transient Data Encryption Keys (DEKs) locally, wrapped securely by the master KEK.
- [ ] **Contextual Key Derivation:** Use HMAC-based Extract-and-Expand (HKDF) to derive unique row-level keys on the fly using public inputs, such as `User_ID`.
- [ ] **Eliminate global key maps:** Keep active decrypted DEKs scoped strictly to short-lived execution threads, never in a global lookup object.
- [ ] **Enforce temporal rotation:** Force DEK expiration caches down to minimal intervals, such as one hour, based on individual organizational risk vectors.

### Data Access Principles

- [ ] **Enforce Parameter Binding:** Restrict all Postgres queries to parameterized structures or static Stored Procedures (SPs); never use string concatenation.
- [ ] **Operational SP Bounding:** Write sliding-window rate tracking inside high-risk SPs to block rapid `SELECT` loops directly at the database engine.
- [ ] **Application-Enforced RLS:** Maintain a single shared mTLS connection pool while using `SET LOCAL` session variables to dynamically filter rows via Postgres policies.
- [ ] **Constrained response footprints:** Code API endpoints to execute single-record retrieval lookups exclusively, outlawing broad unpaginated arrays.

### HSM Credential Management (No Environment Variables)

- [ ] **Ban plaintext env injection:** Never inject HSM API keys or credentials via `ENV` strings that can be dumped by inspecting `/proc/1/environ`.
- [ ] **Utilize Kernel-backed Enclaves:** Mount credentials via in-memory local filesystems, such as `tmpfs` or Kubernetes `Secret` memory mounts, that never touch non-volatile disks.
- [ ] **Ephemeral token handshake:** Use cloud provider identity structures, such as AWS IAM Roles for EKS, Google Workload Identity, or HashiCorp Vault, to fetch an execution token on startup.
- [ ] **Read-and-Wipe initialization:** Have the Go binary read the secret file at boot, instantiate the secure client connection, and immediately overwrite that mounted credential file in memory.
- [ ] **Network-Bound Attestation:** Configure your HSM/KMS client policy to validate the code signature or cryptographic thumbprint of the requesting Go binary before releasing data decryption authority.

---

## 4. Cryptographic Key Management & Data Access Boundaries

To maximize throughput and limit blast radius, `snapi` splits tasks cleanly across the hardware and local processing boundaries.

### The HSM / Cloud KMS Boundary (High Value, Low Velocity)

- **The Master KEK:** The Key Encryption Key never leaves the physical/cloud HSM hardware.
- **The Organizational DEK:** Generated inside the HSM and stored in Postgres wrapped securely by the KEK. `snapi` fetches and decrypts this DEK via the HSM only at startup or organization session initiation. It is cached in Go memory for tight intervals, such as one hour, before automatic invalidation.

### The Local Context Boundary (High Velocity, Low Repeatability)

- **Contextual Row Isolation via HKDF:** For row-level data, such as SSNs or API keys, `snapi` never triggers an HSM call. Instead, the `passenger` context uses the cached Organizational DEK and public structural parameters, such as `User_ID`, to dynamically derive unique keys on the fly using HMAC-SHA256:

  $$
  \text{Derived Row Key} = \text{HMAC-SHA256}(\text{Organizational DEK}, \text{User ID})
  $$

- **Elimination of Global Maps:** Decrypted keys are strictly localized within request-scoped Goroutine execution blocks. They are never kept in global hash arrays or lookups where process memory dumps can compromise them.

### Connection Pooling & Database Transaction Constraints

- **Single mTLS Connection Pool:** Avoids database user-per-tenant isolation models that shatter connection pools.
- **Transactional RLS Filtering:** `snapi` leverages Postgres Row-Level Security (RLS) by passing the current organization ID into isolated transaction memories using `SET LOCAL app.current_tenant_id = $1`. Postgres automatically filters matching table rows before returning data to the connection pool.

---

## 5. `shotgun.NeuterRuntime()` Environmental Verification

Executed immediately inside Go's `init()` loop, this component audits the host environment before processing incoming streams. Any anomaly results in an immediate `log.Fatalf` system exit.

### Anti-Debugging Lockdown

- [ ] Attempt to invoke `unix.PtraceTraceme()`. If it returns an error, a debugger or tracing mechanism is actively hooked into the binary; self-destruct immediately.
- [ ] Invoke `syscall.Syscall(syscall.SYS_PRCTL, unix.PR_SET_DUMPABLE, 0, 0)` to disable OS core dump generation.

### Host Image & Tool Isolation Audit

- [ ] Sweep filesystem paths checking for interactive utilities. If `/bin/sh`, `/bin/bash`, `/usr/bin/curl`, or `/usr/bin/gdb` are found, abort the framework, signaling deployment on an unhardened, non-distroless base image.

### Process Execution Identity Checks

- [ ] Query `os.Geteuid()`. If the effective user ID is `0` (root), exit the binary to enforce the principle of least privilege.
- [ ] Attempt to create and delete a hidden canary file in the current working directory. If successful, fault execution—the container filesystem must be mounted as a strict read-only entity (`readOnlyRootFilesystem: true`).

### Environment Variable Leak Sweep

- [ ] Sequentially drain `os.Environ()`. If sensitive keys, such as those containing `_SECRET`, `_PASSWORD`, or `_KEY`, are detected in plaintext environment variables rather than kernel-backed `tmpfs` local memory paths, halt the framework.

---

## 6. In-App Implementation Mechanics (Go Code Complete)

### A. The Structural Pipeline Wrapper

```go
package snapi

import (
	"context"
	"net/http"
)

// SnapiRouterEngine implements the absolute front/back seat and passenger binding.
func SnapiRouterEngine(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// 1. FRONT SEAT: Intercept raw stream, run structural checks, and spawn worker.
		worker := NewShotgunWorker()
		ctx := context.WithValue(r.Context(), "shotgun_worker", worker)
		worker.Watch(ctx)

		// Wrap the standard writer inside the Backseat interceptor.
		backseatWriter := &BackseatResponseWriter{
			RealWriter: w,
			worker:     worker,
		}

		// 2. PASSENGER & BUSINESS FLOW: Hand the request to developer code with runtime context.
		next.ServeHTTP(backseatWriter, r.WithContext(ctx))

		// 3. BACKSEAT: Final block sequence.
		close(worker.VerificationQueue)

		// Block the response wire until shotgun clearance.
		if isSatisfied := <-worker.SatisfactionChan; !isSatisfied {
			backseatWriter.HijackAndDrop()
			return
		}

		// Flush the payload and run implicit memory zeroization on keys.
		backseatWriter.FlushAndClean()
	})
}
```

### B. The Async Shotgun Passenger Worker

```go
package snapi

import "context"

type ShotgunWorker struct {
	VerificationQueue chan func(ctx context.Context) bool
	SatisfactionChan  chan bool
}

func NewShotgunWorker() *ShotgunWorker {
	return &ShotgunWorker{
		VerificationQueue: make(chan func(ctx context.Context) bool, 10),
		SatisfactionChan:  make(chan bool),
	}
}

func (w *ShotgunWorker) Watch(ctx context.Context) {
	go func() {
		allPassed := true

		// Drain checks pushed dynamically from the business thread.
		for check := range w.VerificationQueue {
			if !check(ctx) {
				allPassed = false
			}
		}

		// Return status directly to the Backseat blocker.
		w.SatisfactionChan <- allPassed
	}()
}
```

### C. Explicit Heap Scrubbing Memory Pattern

To ensure cryptographic fragments do not persist in application memory where a sophisticated attack could target them, all key buffers are tied to localized byte slices and zeroed explicitly before stack exit:

```go
package main

func DeriveAndProcess(userID string, orgDEK []byte) {
	// Allocate the row-key buffer via HKDF.
	derivedKey := passenger.HKDFDerive(orgDEK, userID)

	// Enforce immediate zeroization when the execution block leaves scope.
	defer func() {
		for i := range derivedKey {
			derivedKey[i] = 0x00
		}
	}()

	// Perform in-memory decryption and processing work here.
}
```

---

## 7. Future Modules

- Define the exact PL/pgSQL implementation for the internal database rate-limiting procedure.
- Define the `tmpfs` mounting specification for credential injection.
