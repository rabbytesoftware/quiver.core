package app

import (
	"time"

	"github.com/rabbytesoftware/quiver.core/internal/app/repositories"
	"github.com/rabbytesoftware/quiver.core/internal/app/selfarrow"
)

type appOpts struct {
	homeDir              string
	version              string
	commit               string
	channel              string
	stop                 func()
	startedBy            string
	versionCheckInterval *time.Duration
	appWatchInterval     *time.Duration
}

func repoOptions(
	cfg appOpts,
) []repositories.Option {
	var opts []repositories.Option
	if cfg.version != "" {
		opts = append(opts, repositories.WithBuild(selfarrow.Build{Version: cfg.version, Commit: cfg.commit, Channel: cfg.channel}))
	}
	if cfg.versionCheckInterval != nil {
		opts = append(opts, repositories.WithVersionCheckInterval(*cfg.versionCheckInterval))
	}
	if cfg.appWatchInterval != nil {
		opts = append(opts, repositories.WithAppWatchInterval(*cfg.appWatchInterval))
	}
	return opts
}
