# process

Runs an external command under the lock of a `lease.Locker`.

## Overview

`Process` glues `os/exec` to `lease.Locker.LockAndRun`: the command starts only after the lock is acquired, and is cancelled when the lock is lost, the election context is cancelled, or the parent context ends.

## Main API

| Symbol | Role |
|---|---|
| `NewProcess(locker, name, args...)` | Creates a `Process`. |
| `Process` fields | `Stdin`, `Stdout`, `Stderr`, `Args`, `CancelSignal`, `WaitDelay`. |
| `(*Process).Run(ctx)` | Validates, acquires the lock, runs the command and waits for it. |
| `ErrInvalidProcess` | Returned for a nil locker or an empty program. |
| `NewSignal(x)` | Converts a name (`"INT"`) or number (`2`, `"2"`) to a `syscall.Signal`. |
| `SignalIntoInt` / `SignalIntoString` | Converts a signal back to its number or name. |

## Cancellation behavior

- The child command runs in its own process group (`SysProcAttr{Setpgid: true}`).
- On context cancellation, `CancelSignal` is sent to the entire child process group (`-pid`). If `CancelSignal` is `nil` or `syscall.Signal(0)`, `SIGKILL` is sent to the process group.
- `WaitDelay` is the grace period after that signal before the process is killed (`--kill-after` in klock); any remaining processes in the group are cleaned up with `SIGKILL` after `cmd.Run()` returns on cancellation.
- At verbosity `V(0)`, only the program name (`p.Args[0]`) is logged; full command arguments (`cmd.Args`) are logged at `V(2)` to avoid exposing sensitive CLI arguments by default.
- A non-zero exit of the command is returned as an `*exec.ExitError` wrapped in the error, so callers can use `errors.As` to get the exit code or wait status.

## Example

```go
p := process.NewProcess(locker, "sleep", "10")
p.Stdout = os.Stdout
p.CancelSignal = syscall.SIGTERM
p.WaitDelay = 5 * time.Second
err := p.Run(ctx)
```

## Tests

`process_test.go` and `signal_test.go` cover process validation and signal conversion.
