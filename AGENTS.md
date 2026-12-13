# AGENTS.md

This document is a guide for AI agents and developers to understand and work with this repository.

---

## Project Overview

**k8s-lease** is a tool that implements **distributed mutual exclusion locking** for shell scripts and command-line tools using Kubernetes [Lease](https://kubernetes.io/docs/concepts/architecture/leases/) resources (`coordination.k8s.io/v1`).

The `klock` command is useful when you want to prevent concurrent execution of the same command across multiple pods or nodes (e.g., preventing duplicate runs of a CronJob).

---

## Repository Structure

- cmd/klock/        : Entry point for the klock command (main.go)
- lease/            : Core logic: lock control using Lease resources
- process/          : External process execution and signal handling
- kconfig/          : kubeconfig resolution logic
- logging/          : klog context wrapper
- version/          : Version information output
- tests/            : E2E tests (using kind cluster)
- hack/             : Development scripts
- bin/              : Build artifacts
- .github/workflows/: CI: test.yml / release.yml

Each non-generated Go package directory (`cmd/klock`, `lease`, `process`, `kconfig`, `logging`, `version`, `tests`) includes `doc.go` and `README.md` (see [Package Documentation](#package-documentation)).

---

## Key Components

### lease package

Core logic that wraps the Kubernetes leader election library (`k8s.io/client-go/tools/leaderelection`).

Key symbols:
- Locker: Locker struct holding namespace/name/id
- NewLocker: Constructor for Locker; accepts various options
- LockAndRun: Main flow of leader election → function execution → cleanup
- ErrElectTimedOut: Sentinel error returned when leader election times out
- CommonLabels(): Returns the label app.kubernetes.io/managed-by=k8s-lease-klock

LockAndRun flow:
1. Attempt leader election via the Lease resource
2. If leadership is not acquired within LeaderElectTimeout (0 = unlimited), return ErrElectTimedOut
3. Once leadership is acquired, invoke f(ctx)
4. If CleanupLease=true and leadership was acquired, delete the Lease using HolderIdentity check, UID + ResourceVersion preconditions, and a cancellation-detached cleanup context

### process package

Process runs a command under lock control using Locker.

- Runs the child in its own process group (Setpgid: true) and signals the entire process group (-pid) on cancel
- CancelSignal: Signal sent to the child process group when the lock is released or timed out (default: SIGTERM in klock; nil or Signal(0) defaults to SIGKILL)
- WaitDelay: Grace period before sending SIGKILL after the initial signal (--kill-after)
- Logs only the program name at V(0) and full command arguments at V(2)

### kconfig package

kubeconfig resolution priority:
1. --kubeconfig flag (explicit file path, if non-empty)
2. In-cluster config (Pod environment variables)
3. $KUBECONFIG environment variable (supports multi-path lists)
4. ~/.kube/config

---

## klock Command

### Basic Syntax

  klock [flags] -- <command> [arguments]

Specify the command to execute after --.

### Key Flags

  -l, --lease string              Name of the Lease resource (default: "klock")
  -n, --namespace string          Namespace of the Lease (default: "default")
  -i, --identity string           Holder identity ID (default: "klock")
  -g, --generate-identity         Generate a UUID as the holder identity
  -w, --wait duration             Timeout for acquiring the lock (0 = unlimited)
      --timeout duration          Alias for --wait
  -E, --conflict-exit-code uint8  Exit code used when --wait timeout is reached (default: 1)
      --cleanup-lease             Delete the Lease after processing
  -u, --unlock                    Alias for --cleanup-lease
  -s, --signal value              Signal to send on cancel (default: TERM)
  -k, --kill-after duration       Time to wait before sending SIGKILL after initial signal
      --lease-duration duration   Total time a leader holds the lock before it expires (default: 15s)
      --renew-deadline duration   Time limit for the leader to renew its lock (default: 10s)
      --retry-period duration     Interval between lock acquisition/renewal attempts (default: 2s)
      --labels value              Additional labels to apply to the Lease
      --kubeconfig string         Path to kubeconfig file
  -V, --version                   Display version and exit

### Examples

  # Run some_cmd exclusively using a random UUID as the holder identity
  klock -l some_cmd_lease -g -- some_cmd

  # Use an explicit identity
  klock -l some_cmd_lease -i "$(uuidgen)" -- some_cmd

  # Exit with code 2 if the lock cannot be acquired within 30 seconds
  klock -l some_cmd_lease -g -w 30s -E 2 -- some_cmd

  # Delete the Lease after execution
  klock -l some_cmd_lease -g --cleanup-lease -- some_cmd

### Exit Codes

- 0: Success (command exited with code 0)
- 1: klock error (flag parsing failure, Kubernetes connection failure, etc.)
- Value of -E: Lock acquisition failed due to --wait timeout
- Command's exit code: The executed command failed after the lock was acquired
- 128 + signal number: The executed command was terminated by a signal (e.g. 137 for SIGKILL)

Note: Always specify `-g` or a unique `-i` per concurrent instance; sharing the default identity (`"klock"`) disables mutual exclusion.

### Required RBAC Permissions

  apiVersion: rbac.authorization.k8s.io/v1
  kind: Role
  metadata:
    name: klock-role
  rules:
    - apiGroups: ["coordination.k8s.io"]
      resources: ["leases"]
      verbs: ["create"]
    - apiGroups: ["coordination.k8s.io"]
      resources: ["leases"]
      resourceNames: ["some_cmd_lease"]
      verbs: ["get", "update", "patch"]
      # Add "delete" if using --cleanup-lease; omit resourceNames for dynamic lease names

---

## Development Guide

### Prerequisites

- mise (https://mise.jdx.dev/) — manages Go v1.27.5, golangci-lint, kind, kubectl, and KIND_NODE_IMAGE via mise.toml
- Docker v28.5.1+ (for kind-backed tests)
- Run `mise install` to install pinned dev tools

### Common Commands

  # Build
  mise run build

  # Fast cluster-independent unit tests (no Docker/kind required)
  mise run test-short

  # Run all tests (automatically sets up kind cluster)
  mise run test

  # Unit + lease integration tests (requires kind cluster)
  mise run test-unit

  # E2E tests only (requires kind cluster)
  mise run test-e2e

  # Lint (vet + golangci-lint + license check)
  mise run lint

  # Code generation (config_generated.go, etc.)
  mise run generate

  # Update third-party licenses
  mise run notice

### Test Strategy

Tests are categorized using Go build tags so `go test ./...` runs all cluster-independent unit tests by default without hardcoding package paths:

- Default (no build tag): Cluster-independent unit tests (`cmd/klock/main_test.go`, `kconfig/config_test.go`, `logging/context_test.go`, `version/version_test.go`, `lease/unit_test.go`, `lease/label_test.go`, `process/*_test.go`) — run via `mise run test-short` (`go test -race ./...`)
- `//go:build integration`: Integration tests for Locker using Ginkgo/Gomega on kind (`lease/lease_test.go`, `lease/suite_test.go`) — run via `mise run test-unit` (`go test -tags=integration -race ./...`)
- `//go:build e2e`: E2E tests for the full klock command on a kind cluster using testify (`tests/*_test.go`) — run via `mise run test-e2e` (`go test -tags=e2e -race ./...`)

Integration and E2E tests require a kind cluster (hack/setup-cluster.sh).

### Code Generation

lease/config_generated.go is auto-generated by goconfig (github.com/berquerant/goconfig).
The go:generate directive is at the top of lease/lease.go.

  mise run generate
  # or
  go generate ./...

### Package Documentation

Every non-generated Go package directory must include the following two files:

- `doc.go`: Contains only the Go package comment (`// Package <name> ...` or `// Command <name> ...` for CLI entry points) and the `package` declaration.
- `README.md`: Explains the package's overview, responsibilities, main API, usage or processing flow, and important notes in clear, structured English prose.

When adding a new non-generated Go package, or when modifying a package's responsibilities or exported API, create or update both `doc.go` and `README.md` accordingly.

### Updating Kubernetes Versions

Keep the Kubernetes Go API modules, `controller-runtime`, `kubectl`, and `KIND_NODE_IMAGE` aligned to the same Kubernetes minor version `1.<X>.<Y>` (corresponding to Go modules `v0.<X>.<Y>`):

- **`k8s.io/api`, `k8s.io/apimachinery`, `k8s.io/client-go`** (`go.mod`): Pin all three to `v0.<X>.<Y>`.
- **`sigs.k8s.io/controller-runtime`** (`go.mod`): Pin to the latest patch of the minor release compatible with `k8s.io/client-go v0.<X>.<Y>` (see the controller-runtime compatibility matrix).
- **`kubectl`** (`mise.toml`): Pin to `<1.X.Y>`.
- **`KIND_NODE_IMAGE`** (`mise.toml`): Pin to `kindest/node:v<1.X.Y>` if published on Docker Hub; otherwise use the closest available `kindest/node:v<1.X.Z>` tag (and update `kind` in `mise.toml` if required by that node image).

Procedure:

1. Verify available target versions:
   - `go list -m -versions k8s.io/client-go`
   - `go list -m -versions sigs.k8s.io/controller-runtime`
   - `mise ls-remote kubectl 1.<X>`
   - `mise ls-remote kind`
   - Check available `kindest/node:v1.<X>.*` tags on Docker Hub or the `kubernetes-sigs/kind` release notes.
2. Update `kubectl` and `KIND_NODE_IMAGE` (and `kind` if needed) in `mise.toml`, then run `mise install`.
3. Update Go dependencies and tidy `go.mod` / `go.sum`:
   - `go get k8s.io/api@v0.<X>.<Y> k8s.io/apimachinery@v0.<X>.<Y> k8s.io/client-go@v0.<X>.<Y> sigs.k8s.io/controller-runtime@v0.<M>.<P>`
   - `go mod tidy`
4. Regenerate third-party license metadata:
   - `mise run notice`
5. Verify lint and full test suite:
   - `mise run vet`
   - `mise run golangci-lint`
   - `./hack/license.sh check` (and confirm `mise run lint` passes once `NOTICE` is staged/committed)
   - `mise run test` (validates unit, integration, and E2E tests against the updated `KIND_NODE_IMAGE` and `kubectl`)

Note: `.github/workflows/test.yml` and `.github/workflows/release.yml` read `kubectl`, `kind`, and `KIND_NODE_IMAGE` from `mise.toml`, so workflow files do not need manual version edits. Renovate excludes `k8s.io/{api,apimachinery,client-go}`, `sigs.k8s.io/controller-runtime`, `kubectl`, and `KIND_NODE_IMAGE` in `renovate.json` so they are updated together manually (while `kind` remains managed by Renovate).

### CI/CD

- .github/workflows/test.yml   : Runs `mise run lint`, `mise run test-short`, `mise run test-unit`, `mise run test-e2e`, and `actions-lock-verify` on Push/PR
- .github/workflows/release.yml: Runs `mise run lint` + `mise run test` and releases binaries via `goreleaser-mise-release.yml` on tag Push

---

## Key Dependencies

- k8s.io/client-go              : Kubernetes API client and leader election
- k8s.io/apimachinery           : Kubernetes object metadata types
- github.com/spf13/pflag        : CLI flag parsing
- golang.org/x/sys/unix         : Signal name/number conversion
- k8s.io/klog/v2                : Structured logging
- github.com/onsi/ginkgo/v2     : BDD testing framework
- sigs.k8s.io/controller-runtime: Kubernetes client for testing
- github.com/berquerant/goconfig: Code generation (Config/Builder pattern)
