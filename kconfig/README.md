# kconfig

Resolves the Kubernetes client configuration (`*rest.Config`).

## API

`Build(kubeconfig string) (*rest.Config, error)`

## Resolution order

1. In-cluster configuration (when running in a Pod).
2. The `kubeconfig` argument (the `--kubeconfig` flag), if non-empty.
3. The `KUBECONFIG` environment variable.
4. `~/.kube/config`.

The first applicable source wins. If the in-cluster configuration is unavailable, resolution silently falls back to the file-based sources, and only the file-based error is reported.

## Example

```go
cfg, err := kconfig.Build("") // in-cluster, $KUBECONFIG or ~/.kube/config
if err != nil {
	return err
}
client, err := kubernetes.NewForConfig(cfg)
```
