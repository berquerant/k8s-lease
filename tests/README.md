# tests

End-to-end tests of the `klock` command, run against a kind cluster.

## Layout

| File | Role |
|---|---|
| `common_test.go` | Test helpers: a `runner` that executes `../bin/klock` and `kubectl` (from `PATH`), and lease cleanup. |
| `command_test.go` | `TestCommand`: behavior of the klock binary. |
| `incluster_test.go` | `TestInCluster`: runs the `bin/klock-incluster-test` binary in a Pod from `manifest.yaml`. |
| `signal_test.go` | `TestSignal`: signal handling, using the helper below. |
| `signal.go` | A helper program (`package main`) used by `TestSignal`. It can wait for `SIGINT`/`SIGTERM`, delay shutdown and exit with a chosen status (`-wait-signal`, `-delay`, `-exit`). It is not a test. |

## Running

The tests need the built binary and a cluster:

```sh
mise run test-e2e   # or `mise run test` to run unit tests as well
```

`mise run test-e2e` builds `bin/klock` and `bin/klock-incluster-test` and sets up the kind cluster (`hack/setup-cluster.sh`) before running `go test -tags=e2e -race ./...`. Docker is required.
Leases created by klock are removed between tests using the common label selector (`lease.CommonLabels()`).

## Notes

- All `*_test.go` files in this directory are gated by the `//go:build e2e` build tag.
- The directory has two packages: `main` (`signal.go`, `doc.go`) and `main_test` (the tests).
- Running `go test -tags=e2e ./tests/...` directly requires `bin/klock` to be built beforehand (`mise run build`).