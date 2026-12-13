# version

Build-time version information.

## API

| Symbol | Role |
|---|---|
| `Version` | Release version. Defaults to `unknown`. |
| `Revision` | VCS revision. Defaults to `unknown`. |
| `Write(w io.Writer) error` | Writes `Version: ...` and `Revision: ...` lines. |

## Setting the values

The variables are overridden at link time. [`.goreleaser.yaml`](../.goreleaser.yaml) does this with:

```text
-X <version package path>.Version=<version> -X <version package path>.Revision=<revision>
```

`klock -V` prints the result via `Write`.
