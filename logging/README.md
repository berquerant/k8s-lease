# logging

A thin wrapper around klog's context-based logging.

## API

`FromContext(ctx) klog.Logger` returns the logger stored in the context (see `klog.NewContext`), or klog's global logger if there is none.

## Usage

`cmd/klock` stores a named logger in the root context; `lease.Locker.Logger` and `process.Process` derive loggers from it, adding the `namespace`, `name` and `id` values.
Routing every lookup through this package keeps a single place to change if the logging approach changes.

```go
ctx := klog.NewContext(context.Background(), klog.NewKlogr().WithName("klock"))
logging.FromContext(ctx).V(1).Info("hello")
```
