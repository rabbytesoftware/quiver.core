package repositories

import "time"

type Option func(*repoOpts)

func WithVersionCheckInterval(
	d time.Duration,
) Option {
	return func(o *repoOpts) { o.versionCheckInterval = &d }
}

func WithAppWatchInterval(
	d time.Duration,
) Option {
	return func(
		o *repoOpts,
	) {
		o.appWatchInterval = &d
	}
}
