// Package process runs an external command under the lock of a
// [github.com/berquerant/k8s-lease/lease.Locker].
//
// It also provides helpers to convert signal names and numbers used to
// cancel the child process.
package process
