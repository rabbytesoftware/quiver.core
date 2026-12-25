package repositories

import (
	"time"

	"github.com/rabbytesoftware/quiver.core/internal/app/selfarrow"
)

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

func WithBuild(
	build selfarrow.Build,
) Option {
	return func(
		o *repoOpts,
	) {
		o.build = build
	}
}
