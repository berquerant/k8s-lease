package lease_test

import (
	"testing"

	"github.com/berquerant/k8s-lease/lease"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"k8s.io/client-go/kubernetes/fake"
)

func TestCommonLabelsAndHelpers(t *testing.T) {
	common := lease.CommonLabels()
	assert.Equal(t, "k8s-lease-klock", common["app.kubernetes.io/managed-by"])
	assert.Equal(t, "app.kubernetes.io/managed-by=k8s-lease-klock", lease.LabelsIntoString(common))

	parsed, err := lease.ParseLabelsFromString("env=prod,app=worker")
	require.NoError(t, err)
	assert.Equal(t, "prod", parsed["env"])
	assert.Equal(t, "worker", parsed["app"])

	_, err = lease.ParseLabelsFromString("invalid===label")
	assert.Error(t, err)
}

func TestLockerLabelsMerge(t *testing.T) {
	cs := fake.NewClientset()
	locker, err := lease.NewLocker(
		"default", "my-lease", "my-id", cs.CoordinationV1(),
		lease.WithLabels(map[string]string{
			"env":                          "staging",
			"app.kubernetes.io/managed-by": "override-attempt",
		}),
	)
	require.NoError(t, err)

	got := locker.Labels()
	assert.Equal(t, "staging", got["env"])
	assert.Equal(t, "k8s-lease-klock", got["app.kubernetes.io/managed-by"])
}
