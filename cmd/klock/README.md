# cmd/klock

The entry point of the `klock` command.

## Overview

`klock` runs a command exclusively across pods and nodes, using a Kubernetes Lease as the lock.
This package only wires things together: it parses flags, builds a `lease.Locker`, and runs the command through `process.Process`.
The user-facing documentation (flags, RBAC, exit codes) is in the [top-level README](../../README.md).

## Flow

1. Parse flags (`pflag`, plus the klog flags).
2. `-V/--version` prints the version and exits ([version](../../version)).
3. Split the command after `--` (`commandArgs`). A missing command, or arguments before `--`, is an error.
4. Build the kubeconfig ([kconfig](../../kconfig)) and the clientset, then create the `Locker` ([lease](../../lease)).
   The holder identity is `--identity`, or a random UUID with `--generate-identity`.
   The election timeout is the larger of `--wait` and `--timeout`.
5. Run the command with [process](../../process). `SIGINT` and `SIGTERM` cancel the context, which makes the child receive `--signal`.
6. Map the result to an exit code (`handleRunError`).

## Exit codes

| Situation | Exit code |
|---|---|
| Command succeeded | 0 |
| Lock was not acquired within `--wait` | `--conflict-exit-code` (default 1) |
| The command failed after the lock was acquired | The command's exit code |
| Any other klock error | 1 |

## Notes

- Everything after the first `--` is passed to the command untouched.
- Failures are logged through klog and the process exits via `klog.FlushAndExit`.
