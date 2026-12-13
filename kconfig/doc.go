// Package kconfig resolves the Kubernetes client configuration.
//
// The in-cluster configuration is preferred, followed by an explicit
// kubeconfig path, the KUBECONFIG environment variable and ~/.kube/config.
package kconfig
