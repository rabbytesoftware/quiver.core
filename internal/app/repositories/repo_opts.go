package repositories

import (
	"time"

	"github.com/rabbytesoftware/quiver.core/internal/app/selfarrow"
)

type repoOpts struct {
	build                selfarrow.Build
	versionCheckInterval *time.Duration
	appWatchInterval     *time.Duration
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
