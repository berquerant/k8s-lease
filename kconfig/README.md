# kconfig

Resolves the Kubernetes client configuration (`*rest.Config`).

## API

`Build(kubeconfig string) (*rest.Config, error)`

## Resolution order

1. The `kubeconfig` argument (the `--kubeconfig` flag), if non-empty.
2. In-cluster configuration (when running in a Pod).
3. The `KUBECONFIG` environment variable (supports multi-path lists via `client-go` default loading rules).
4. `~/.kube/config`.

The first applicable source wins. When `kubeconfig` is empty and in-cluster configuration is unavailable, resolution falls back to the standard `client-go` file-based loading rules.

## Example

```go
cfg, err := kconfig.Build("") // in-cluster, $KUBECONFIG or ~/.kube/config
if err != nil {
	return err
}
client, err := kubernetes.NewForConfig(cfg)
```
