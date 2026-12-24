package app

import "time"

type Option func(*appOpts)

func WithHomeDir(
	dir string,
) Option {
	return func(o *appOpts) { o.homeDir = dir }
}

func WithVersion(
	v string,
) Option {
	return func(o *appOpts) { o.version = v }
}

func WithCommit(
	c string,
) Option {
	return func(o *appOpts) { o.commit = c }
}

func WithChannel(
	c string,
) Option {
	return func(o *appOpts) { o.channel = c }
}

func WithStop(
	stop func(),
) Option {
	return func(o *appOpts) { o.stop = stop }
}

func WithStartedBy(
	id string,
) Option {
	return func(
		o *appOpts,
	) {
		o.startedBy = id
	}
}

func WithVersionCheckInterval(
	d time.Duration,
) Option {
	return func(o *appOpts) { o.versionCheckInterval = &d }
}

func WithAppWatchInterval(
	d time.Duration,
) Option {
	return func(
		o *appOpts,
	) {
		o.appWatchInterval = &d
	}
}
