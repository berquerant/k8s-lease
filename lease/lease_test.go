//go:build integration

package lease_test

import (
	"context"
	"errors"
	"sync"
	"time"

	"github.com/berquerant/k8s-lease/lease"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	k8serrors "k8s.io/apimachinery/pkg/api/errors"
	k8slabels "k8s.io/apimachinery/pkg/labels"
	"k8s.io/klog/v2"
)

type sleeper struct {
	name       string
	duration   time.Duration
	err        error
	called     bool
	calledTime time.Time
	canceled   bool
}

func (s *sleeper) sleep(ctx context.Context) error {
	logger := klog.TODO().WithName("sleeper").WithValues("name", s.name)
	logger.V(0).Info("start", "duration", s.duration)
	s.called = true
	s.calledTime = time.Now()
	select {
	case <-ctx.Done():
		s.canceled = true
	case <-time.After(s.duration):
	}
	logger.V(0).Info("end")
	return s.err
}

func newSleeper(name string, duration time.Duration) *sleeper {
	return &sleeper{
		name:     name,
		duration: duration,
	}
}

func runStaggeredLockers(
	ctx1, ctx2 context.Context,
	locker1, locker2 *lease.Locker,
	s1, s2 *sleeper,
	launchDelay time.Duration,
) (error, error) {
	var (
		wg         sync.WaitGroup
		err1, err2 error
	)
	wg.Add(2)
	go func() {
		err1 = locker1.LockAndRun(ctx1, s1.sleep)
		wg.Done()
	}()
	time.Sleep(launchDelay)
	go func() {
		err2 = locker2.LockAndRun(ctx2, s2.sleep)
		wg.Done()
	}()
	wg.Wait()
	return err1, err2
}

var _ = Describe("Locker", func() {
	Context("NewLocker", func() {
		for _, tc := range []struct {
			title string
			opts  []lease.ConfigOption
		}{
			{
				title: "should fail when leaseDuration is not positive",
				opts:  []lease.ConfigOption{lease.WithLeaseDuration(0)},
			},
			{
				title: "should fail when renewDeadline is not positive",
				opts:  []lease.ConfigOption{lease.WithRenewDeadline(0)},
			},
			{
				title: "should fail when retryPeriod is not positive",
				opts:  []lease.ConfigOption{lease.WithRetryPeriod(0)},
			},
			{
				title: "should fail when leaseDuration <= renewDeadline",
				opts: []lease.ConfigOption{
					lease.WithLeaseDuration(10 * time.Second),
					lease.WithRenewDeadline(10 * time.Second),
				},
			},
			{
				title: "should fail when renewDeadline <= retryPeriod*JitterFactor",
				opts: []lease.ConfigOption{
					lease.WithLeaseDuration(15 * time.Second),
					lease.WithRenewDeadline(2 * time.Second),
					lease.WithRetryPeriod(2 * time.Second),
				},
			},
			{
				title: "should fail when leaderElectTimeout is negative",
				opts:  []lease.ConfigOption{lease.WithLeaderElectTimeout(-time.Second)},
			},
		} {
			It(tc.title, func() {
				_, err := lease.NewLocker(namespace, "invalid-locker", "invalid-id", clientIface, tc.opts...)
				Expect(err).To(MatchError(lease.ErrInvalidLocker))
			})
		}
	})

	Context("Labels", func() {
		It("should have the labels", func() {
			const name = "labels-should-have-the-labels"
			s := newSleeper(name, time.Millisecond*200)
			locker, err := lease.NewLocker(namespace, name, name+"-id", clientIface, lease.WithLabels(map[string]string{
				"additional": "label",
			}))
			Expect(err).To(Succeed())
			Expect(locker.LockAndRun(ctx, s.sleep)).To(Succeed())
			Expect(s.called).To(BeTrue())
			Expect(s.canceled).To(BeFalse())
			x, err := getLease(ctx, name)
			Expect(err).To(Succeed())
			labs := k8slabels.Set(x.GetLabels())
			Expect(labs.Get("app.kubernetes.io/managed-by")).To(Equal("k8s-lease-klock"))
			Expect(labs.Get("additional")).To(Equal("label"))
		})
	})

	Context("OneTime", func() {
		It("should return internal error", func() {
			const name = "onetime-internal-error"
			s := newSleeper(name, time.Millisecond*300)
			s.err = errors.New("internal error")
			locker, err := lease.NewLocker(namespace, name, name+"-id", clientIface)
			Expect(err).To(Succeed())
			Expect(locker.LockAndRun(ctx, s.sleep)).To(MatchError(s.err))
			Expect(s.called).To(BeTrue())
			Expect(s.canceled).To(BeFalse())
		})

		It("should be cancellable", func() {
			const name = "onetime-cancel"
			s := newSleeper(name, time.Minute)
			locker, err := lease.NewLocker(namespace, name, name+"-id", clientIface)
			Expect(err).To(Succeed())
			ctx, cancel := context.WithTimeout(context.TODO(), time.Millisecond*300)
			defer cancel()
			// no error because f was successfully called
			Expect(locker.LockAndRun(ctx, s.sleep)).To(Succeed())
			Expect(s.called).To(BeTrue())
			Expect(s.canceled).To(BeTrue())
		})

		for _, tc := range []struct {
			title   string
			name    string
			cleanup bool
		}{
			{
				title:   "should run",
				name:    "ontime-run",
				cleanup: false,
			},
			{
				title:   "should run and remove the lease",
				name:    "onetime-run-cleanup-lease",
				cleanup: true,
			},
		} {
			It(tc.title, func() {
				s := newSleeper(tc.name, time.Millisecond*200)
				locker, err := lease.NewLocker(namespace, tc.name, tc.name+"-id", clientIface, lease.WithCleanupLease(tc.cleanup))
				Expect(err).To(Succeed())
				Expect(locker.LockAndRun(ctx, s.sleep)).To(Succeed())
				Expect(s.called).To(BeTrue())
				Expect(s.canceled).To(BeFalse())
				x, err := getLease(ctx, tc.name)
				if tc.cleanup {
					Expect(k8serrors.IsNotFound(err)).To(BeTrue())
					return
				}
				Expect(err).To(Succeed())
				Expect(tc.name).To(Equal(x.Name))
			})
		}
	})

	Context("Timeout", func() {
		for _, tc := range []struct {
			title          string
			name           string
			sleepDuration1 time.Duration
			sleepDuration2 time.Duration
			launchDelay    time.Duration
			electTimeout   time.Duration
			timedout       bool
		}{
			{
				title:          "should be canceled when the leader election timed out",
				name:           "parallel-leader-election-timeout",
				sleepDuration1: time.Millisecond * 800,
				sleepDuration2: time.Millisecond * 200,
				launchDelay:    time.Millisecond * 100,
				electTimeout:   time.Millisecond * 200,
				timedout:       true,
			},
			{
				title:          "should be continued when the leader election succeeded",
				name:           "parallel-leader-election-succeeded",
				sleepDuration1: time.Millisecond * 500,
				sleepDuration2: time.Millisecond * 200,
				launchDelay:    time.Millisecond * 100,
				electTimeout:   time.Second * 20,
				timedout:       false,
			},
		} {
			It(tc.title, func() {
				var (
					id1 = tc.name + "-id1"
					id2 = tc.name + "-id2"
					s1  = newSleeper(id1, tc.sleepDuration1)
					s2  = newSleeper(id2, tc.sleepDuration2)
				)
				locker1, err := lease.NewLocker(namespace, tc.name, id1, clientIface)
				Expect(err).To(Succeed())
				locker2, err := lease.NewLocker(namespace, tc.name, id2, clientIface, lease.WithLeaderElectTimeout(tc.electTimeout))
				Expect(err).To(Succeed())

				err1, err2 := runStaggeredLockers(ctx, ctx, locker1, locker2, s1, s2, tc.launchDelay)
				Expect(err1).To(Succeed())
				Expect(s1.called).To(BeTrue())
				Expect(s1.canceled).To(BeFalse())
				if tc.timedout {
					Expect(err2).To(MatchError(lease.ErrElectTimedOut))
				} else {
					Expect(err2).To(Succeed())
				}
				Expect(s2.called).To(Equal(!tc.timedout))
				Expect(s2.canceled).To(BeFalse())
			})
		}
	})

	Context("Parallel", func() {
		It("should be cancellable", func() {
			const (
				name             = "parallel-should-be-cancellable"
				timeoutDuration1 = time.Second * 3
				timeoutDuration2 = time.Second
				launchDelay      = time.Millisecond * 500
				sleepDuration1   = time.Minute
				sleepDuration2   = time.Second
			)
			var (
				id1 = name + "-id1"
				id2 = name + "-id2"
				s1  = newSleeper(id1, sleepDuration1)
				s2  = newSleeper(id2, sleepDuration2)
			)
			locker1, err := lease.NewLocker(namespace, name, id1, clientIface)
			Expect(err).To(Succeed())
			locker2, err := lease.NewLocker(namespace, name, id2, clientIface)
			Expect(err).To(Succeed())

			ctx1, cancel1 := context.WithTimeout(context.TODO(), timeoutDuration1)
			defer cancel1()
			ctx2, cancel2 := context.WithTimeout(ctx1, timeoutDuration2)
			defer cancel2()
			err1, err2 := runStaggeredLockers(ctx1, ctx2, locker1, locker2, s1, s2, launchDelay)
			// locker1 should succeed because s1.sleep was successfully called
			Expect(err1).To(Succeed())
			Expect(s1.called).To(BeTrue())
			Expect(s1.canceled).To(BeTrue())
			Expect(err2).To(MatchError(context.DeadlineExceeded))
			Expect(s2.called).To(BeFalse())
			Expect(s2.canceled).To(BeFalse())
		})

		for _, tc := range []struct {
			title          string
			name           string
			sleepDuration1 time.Duration
			sleepDuration2 time.Duration
			launchDelay    time.Duration
		}{
			{
				title:          "should execute sequentially after acquiring the lease",
				name:           "parallel-run-1",
				sleepDuration1: time.Millisecond * 700,
				sleepDuration2: time.Millisecond * 200,
				launchDelay:    time.Millisecond * 1000,
			},
			{
				title:          "should execute sequentially after acquiring the lease with heavy job",
				name:           "parallel-run-2",
				sleepDuration1: time.Millisecond * 2500,
				sleepDuration2: time.Millisecond * 200,
				launchDelay:    time.Millisecond * 1000,
			},
		} {
			It(tc.title, func() {
				var (
					id1 = tc.name + "-id1"
					id2 = tc.name + "-id2"
					s1  = newSleeper(id1, tc.sleepDuration1)
					s2  = newSleeper(id2, tc.sleepDuration2)
				)
				locker1, err := lease.NewLocker(namespace, tc.name, id1, clientIface)
				Expect(err).To(Succeed())
				locker2, err := lease.NewLocker(namespace, tc.name, id2, clientIface)
				Expect(err).To(Succeed())

				err1, err2 := runStaggeredLockers(ctx, ctx, locker1, locker2, s1, s2, tc.launchDelay)
				Expect(err1).To(Succeed())
				Expect(s1.called).To(BeTrue())
				Expect(s1.canceled).To(BeFalse())
				Expect(err2).To(Succeed())
				Expect(s2.called).To(BeTrue())
				Expect(s2.canceled).To(BeFalse())
				const s2StartTimeToleration = time.Millisecond * 500
				Expect(s1.calledTime.Add(s1.duration)).To(BeTemporally("<=", s2.calledTime.Add(s2StartTimeToleration)))
			})
		}
	})
})
