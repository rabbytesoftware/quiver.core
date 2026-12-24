package repositories

import (
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/collection"
)

// WireCallbacks exposes wireCallbacks for unit tests.
func (c *Container) WireCallbacks() error {
	return c.wireCallbacks()
}

// DiscardCollection exposes discardCollection for unit tests.
func DiscardCollection(
	coll collection.Collection,
) {
	discardCollection(coll)
}

// WireLifecycle exposes wireLifecycle for unit tests.
func (c *Container) WireLifecycle() error {
	return c.wireLifecycle()
}

func (c *Container) WireUsage() error {
	return c.wireUsage()
}
