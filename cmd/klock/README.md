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
   `--wait` and `--timeout` are mutually exclusive aliases for the election timeout.
   Repeated `--labels` flags are merged.
5. Run the command with [process](../../process). `SIGINT` and `SIGTERM` cancel the context, which signals the child process group with `--signal`.
6. Map the result to an exit code (`exitCodeFromRunError`).

## Exit codes

| Situation | Exit code |
|---|---|
| Command succeeded | 0 |
| Lock was not acquired within `--wait` | `--conflict-exit-code` (default 1) |
| The command exited non-zero after the lock was acquired | The command's exit code |
| The command was terminated by a signal | `128 + signal` (e.g., 137 for `SIGKILL`) |
| Any other klock error | 1 |

## Notes

- Everything after the first `--` is passed to the command untouched.
- Always pass `-g` or a unique `-i` per concurrent instance; sharing the default identity (`"klock"`) disables mutual exclusion.
- Failures are logged through klog and `main` exits via `klog.FlushAndExit`.
