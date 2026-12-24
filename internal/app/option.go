package app

import (
	"time"

	"github.com/rabbytesoftware/quiver.core/internal/app/repositories"
)

type appOpts struct {
	homeDir              string
	version              string
	commit               string
	channel              string
	stop                 func()
	versionCheckInterval *time.Duration
}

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

func WithVersionCheckInterval(
	d time.Duration,
) Option {
	return func(o *appOpts) { o.versionCheckInterval = &d }
}

func repoOptions(
	cfg appOpts,
) []repositories.Option {
	var opts []repositories.Option
	if cfg.versionCheckInterval != nil {
		opts = append(opts, repositories.WithVersionCheckInterval(*cfg.versionCheckInterval))
	}
	return opts
}
