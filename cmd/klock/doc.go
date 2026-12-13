// Command klock runs a command under a distributed mutual exclusion lock
// backed by a Kubernetes Lease resource.
//
// Usage:
//
//	klock [flags] -- command [arguments]
//
// See README.md in this directory for details.
package main
