package app

func resolveOpts(
	opts []Option,
) appOpts {
	cfg := appOpts{}
	for _, o := range opts {
		o(&cfg)
	}
	return cfg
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
