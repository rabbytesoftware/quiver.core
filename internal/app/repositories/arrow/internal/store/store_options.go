package store

import "github.com/rabbytesoftware/quiver.core/internal/domain"

type storeOptions struct {
	onRefreshed func(domain.Arrow)
}

func resolveOptions(
	opts []Option,
) storeOptions {
	var o storeOptions
	for _, opt := range opts {
		opt(&o)
	}
	return o
}
