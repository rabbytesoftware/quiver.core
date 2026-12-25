package store

import "github.com/rabbytesoftware/quiver.core/internal/domain"

type Option func(*storeOptions)

func WithRefreshed(
	fn func(domain.Arrow),
) Option {
	return func(
		o *storeOptions,
	) {
		o.onRefreshed = fn
	}
}
