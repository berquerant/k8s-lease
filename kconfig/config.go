package kconfig

import (
	"k8s.io/client-go/rest"
	"k8s.io/client-go/tools/clientcmd"
)

// Build resolves the Kubernetes client configuration.
//
// Resolution priority:
//  1. Explicit kubeconfig path argument (when non-empty)
//  2. In-cluster configuration (Pod environment)
//  3. Default client-go loading rules ($KUBECONFIG, including multi-path lists, then ~/.kube/config)
func Build(kubeconfig string) (*rest.Config, error) {
	if kubeconfig != "" {
		return buildFromFile(kubeconfig)
	}
	if c, err := rest.InClusterConfig(); err == nil {
		return c, nil
	}
	return buildFromDefaultRules()
}

func buildFromFile(kubeconfig string) (*rest.Config, error) {
	return clientcmd.BuildConfigFromFlags("", kubeconfig)
}

func buildFromDefaultRules() (*rest.Config, error) {
	loadingRules := clientcmd.NewDefaultClientConfigLoadingRules()
	return clientcmd.NewNonInteractiveDeferredLoadingClientConfig(
		loadingRules,
		&clientcmd.ConfigOverrides{},
	).ClientConfig()
}
