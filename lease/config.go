package lease

import (
	"time"

	"k8s.io/apimachinery/pkg/labels"
)

type config struct {
	labels             labels.Set
	cleanupLease       bool
	leaderElectTimeout time.Duration
	leaseDuration      time.Duration
	renewDeadline      time.Duration
	retryPeriod        time.Duration
}

func newConfig(opt ...ConfigOption) config {
	c := config{
		leaseDuration: DefaultLeaseDuration,
		renewDeadline: DefaultRenewDeadline,
		retryPeriod:   DefaultRetryPeriod,
	}
	for _, f := range opt {
		f(&c)
	}
	return c
}

type ConfigOption func(*config)

func WithLabels(v labels.Set) ConfigOption {
	return func(c *config) {
		c.labels = v
	}
}

func WithCleanupLease(v bool) ConfigOption {
	return func(c *config) {
		c.cleanupLease = v
	}
}

func WithLeaderElectTimeout(v time.Duration) ConfigOption {
	return func(c *config) {
		c.leaderElectTimeout = v
	}
}

func WithLeaseDuration(v time.Duration) ConfigOption {
	return func(c *config) {
		c.leaseDuration = v
	}
}

func WithRenewDeadline(v time.Duration) ConfigOption {
	return func(c *config) {
		c.renewDeadline = v
	}
}

func WithRetryPeriod(v time.Duration) ConfigOption {
	return func(c *config) {
		c.retryPeriod = v
	}
}
