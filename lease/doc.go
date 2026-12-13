// Package lease provides distributed mutual exclusion on top of
// Kubernetes Lease resources (coordination.k8s.io/v1).
//
// A [Locker] wraps the client-go leader election library: [Locker.LockAndRun]
// acquires leadership, runs a function while holding it, and optionally
// deletes the Lease afterwards.
package lease
