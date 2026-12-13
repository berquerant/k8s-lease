package lease_test

import (
	"context"
	"testing"
	"time"

	"github.com/berquerant/k8s-lease/lease"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	coordinationv1 "k8s.io/api/coordination/v1"
	k8serrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/client-go/kubernetes/fake"
	k8stesting "k8s.io/client-go/testing"
	"k8s.io/utils/ptr"
)

func TestLockAndRunCleanupSkippedOnTimeout(t *testing.T) {
	const (
		ns   = "default"
		name = "shared-lease"
	)
	now := metav1.NewMicroTime(time.Now())
	existing := &coordinationv1.Lease{
		ObjectMeta: metav1.ObjectMeta{
			Name:            name,
			Namespace:       ns,
			UID:             types.UID("uid-holder-a"),
			ResourceVersion: "1",
		},
		Spec: coordinationv1.LeaseSpec{
			HolderIdentity:       ptr.To("holder-a"),
			LeaseDurationSeconds: ptr.To(int32(30)),
			AcquireTime:          &now,
			RenewTime:            &now,
		},
	}
	cs := fake.NewClientset(existing)

	locker, err := lease.NewLocker(
		ns, name, "holder-b", cs.CoordinationV1(),
		lease.WithCleanupLease(true),
		lease.WithLeaderElectTimeout(150*time.Millisecond),
		lease.WithLeaseDuration(2*time.Second),
		lease.WithRenewDeadline(1*time.Second),
		lease.WithRetryPeriod(50*time.Millisecond),
	)
	require.NoError(t, err)

	called := false
	err = locker.LockAndRun(context.Background(), func(context.Context) error {
		called = true
		return nil
	})
	assert.ErrorIs(t, err, lease.ErrElectTimedOut)
	assert.False(t, called)

	got, getErr := cs.CoordinationV1().Leases(ns).Get(context.Background(), name, metav1.GetOptions{})
	require.NoError(t, getErr, "timed-out contender must not delete another holder's lease")
	assert.Equal(t, "holder-a", ptr.Deref(got.Spec.HolderIdentity, ""))
}

func TestLockAndRunCleanupSkipsLeaseReacquiredByAnotherHolder(t *testing.T) {
	const (
		ns   = "default"
		name = "reacquired-lease"
	)
	cs := fake.NewClientset()
	cs.PrependReactor("update", "leases", func(action k8stesting.Action) (bool, runtime.Object, error) {
		upd, ok := action.(k8stesting.UpdateAction)
		if !ok {
			return false, nil, nil
		}
		l, ok := upd.GetObject().(*coordinationv1.Lease)
		if !ok {
			return false, nil, nil
		}
		// Simulate another holder immediately acquiring the lease when holder-a releases it.
		if ptr.Deref(l.Spec.HolderIdentity, "") == "" {
			l = l.DeepCopy()
			l.Spec.HolderIdentity = ptr.To("holder-b")
			l.ResourceVersion = "99"
			err := cs.Tracker().Update(upd.GetResource(), l, upd.GetNamespace())
			return true, l, err
		}
		return false, nil, nil
	})

	locker, err := lease.NewLocker(
		ns, name, "holder-a", cs.CoordinationV1(),
		lease.WithCleanupLease(true),
		lease.WithLeaseDuration(2*time.Second),
		lease.WithRenewDeadline(1*time.Second),
		lease.WithRetryPeriod(50*time.Millisecond),
	)
	require.NoError(t, err)

	err = locker.LockAndRun(context.Background(), func(context.Context) error {
		return nil
	})
	require.NoError(t, err)

	got, getErr := cs.CoordinationV1().Leases(ns).Get(context.Background(), name, metav1.GetOptions{})
	require.NoError(t, getErr, "cleanup must not delete a lease already acquired by another holder")
	assert.Equal(t, "holder-b", ptr.Deref(got.Spec.HolderIdentity, ""))
}

func TestLockAndRunCleanupSucceedsWhenParentCtxCanceled(t *testing.T) {
	const (
		ns   = "default"
		name = "canceled-cleanup-lease"
	)
	cs := fake.NewClientset()

	locker, err := lease.NewLocker(
		ns, name, "holder-a", cs.CoordinationV1(),
		lease.WithCleanupLease(true),
		lease.WithLeaseDuration(2*time.Second),
		lease.WithRenewDeadline(1*time.Second),
		lease.WithRetryPeriod(50*time.Millisecond),
	)
	require.NoError(t, err)

	parentCtx, cancelParent := context.WithCancel(context.Background())
	defer cancelParent()

	err = locker.LockAndRun(parentCtx, func(ctx context.Context) error {
		cancelParent()
		<-ctx.Done()
		return nil
	})
	require.NoError(t, err)

	_, getErr := cs.CoordinationV1().Leases(ns).Get(context.Background(), name, metav1.GetOptions{})
	assert.True(t, k8serrors.IsNotFound(getErr), "cleanup should delete the lease even when parentCtx was canceled")
}
