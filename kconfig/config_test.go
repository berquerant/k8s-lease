package kconfig_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/berquerant/k8s-lease/kconfig"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const minimalKubeconfig = `apiVersion: v1
kind: Config
clusters:
- name: test-cluster
  cluster:
    server: https://127.0.0.1:6443
contexts:
- name: test-ctx
  context:
    cluster: test-cluster
    user: test-user
current-context: test-ctx
users:
- name: test-user
  user:
    token: dummy-token
`

func TestBuildExplicitPath(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config")
	require.NoError(t, os.WriteFile(path, []byte(minimalKubeconfig), 0o600))

	cfg, err := kconfig.Build(path)
	require.NoError(t, err)
	assert.Equal(t, "https://127.0.0.1:6443", cfg.Host)
	assert.Equal(t, "dummy-token", cfg.BearerToken)
}

func TestBuildExplicitPathNotFound(t *testing.T) {
	_, err := kconfig.Build(filepath.Join(t.TempDir(), "missing"))
	assert.Error(t, err)
}

func TestBuildMultiPathKubeconfigEnv(t *testing.T) {
	dir := t.TempDir()
	file1 := filepath.Join(dir, "cluster.yaml")
	file2 := filepath.Join(dir, "context.yaml")

	clusterOnly := `apiVersion: v1
kind: Config
clusters:
- name: multi-cluster
  cluster:
    server: https://127.0.0.1:7443
`
	contextAndUser := `apiVersion: v1
kind: Config
contexts:
- name: multi-ctx
  context:
    cluster: multi-cluster
    user: multi-user
current-context: multi-ctx
users:
- name: multi-user
  user:
    token: multi-token
`
	require.NoError(t, os.WriteFile(file1, []byte(clusterOnly), 0o600))
	require.NoError(t, os.WriteFile(file2, []byte(contextAndUser), 0o600))

	t.Setenv("KUBECONFIG", file1+string(os.PathListSeparator)+file2)

	cfg, err := kconfig.Build("")
	require.NoError(t, err)
	assert.Equal(t, "https://127.0.0.1:7443", cfg.Host)
	assert.Equal(t, "multi-token", cfg.BearerToken)
}
