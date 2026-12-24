package repositories

import (
	"time"
)

type repoOpts struct {
	versionCheckInterval *time.Duration
}

type Option func(*repoOpts)

func WithVersionCheckInterval(
	d time.Duration,
) Option {
	return func(o *repoOpts) { o.versionCheckInterval = &d }
}

func resolveOpts(
	opts []Option,
) repoOpts {
	cfg := repoOpts{}
	for _, o := range opts {
		o(&cfg)
	}

	return cfg
}
