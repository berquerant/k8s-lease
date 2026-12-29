# lease

Distributed mutual exclusion built on Kubernetes Lease resources.

## Overview

The package wraps `k8s.io/client-go/tools/leaderelection`. A `Locker` identifies a lock by namespace, Lease name and holder id.
Whoever becomes the leader of the Lease holds the lock.

## Main API

| Symbol | Role |
|---|---|
| `NewLocker(namespace, name, id, client, opts...)` | Creates a `Locker`. Returns `ErrInvalidLocker` for empty arguments, a nil client or inconsistent durations. |
| `(*Locker).LockAndRun(ctx, f)` | Runs `f` while holding the lock. |
| `ErrElectTimedOut` | Returned when leadership was not acquired within the election timeout. |
| `ErrInvalidLocker` | Returned for invalid configuration. |
| `CommonLabels()` | The label `app.kubernetes.io/managed-by=k8s-lease-klock`, always applied to Leases. |
| `ParseLabelsFromString` / `LabelsIntoString` | Label set conversion helpers. |
| `Default*` constants | Defaults for lease duration (15s), renew deadline (10s) and retry period (2s). |

### Options

`WithLabels`, `WithCleanupLease`, `WithLeaseDuration`, `WithRenewDeadline`, `WithRetryPeriod`, `WithLeaderElectTimeout` (0 means unlimited).

Durations are validated: `leaseDuration > renewDeadline > retryPeriod × JitterFactor`, and the election timeout must not be negative.

## LockAndRun flow

1. Try to acquire leadership through the Lease.
2. If `LeaderElectTimeout` elapses first, return `ErrElectTimedOut`.
3. Once elected, call `f(ctx)`. The context is cancelled when leadership is lost or `f` returns.
4. If `CleanupLease` is set and leadership was acquired, delete the Lease after verifying `HolderIdentity` (unheld or owned by this locker), with `UID` and `ResourceVersion` preconditions and a 5s timeout detached from parent cancellation (`context.WithoutCancel`).

Errors from the election and from `f` are combined with `errors.Join`.

## Example

```go
locker, err := lease.NewLocker("default", "my-lease", "holder-1", client.CoordinationV1(),
	lease.WithLeaderElectTimeout(30*time.Second),
	lease.WithCleanupLease(true),
)
if err != nil {
	return err
}
return locker.LockAndRun(ctx, func(ctx context.Context) error {
	// critical section
	return nil
})
```

## Tests

- `unit_test.go` and `label_test.go` are cluster-independent unit tests (no build tag; run via `mise run test-short` / `go test -race ./...`).
- `lease_test.go` and `suite_test.go` are Ginkgo/Gomega integration tests gated by `//go:build integration` that need a kind cluster (`mise run test-unit` / `mise run test`).
