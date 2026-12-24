package repositories

import "time"

type repoOpts struct {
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
