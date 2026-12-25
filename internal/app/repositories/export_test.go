package repositories

import (
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/arrow"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/collection"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/discovery"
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

func KnownTo(
	cat arrow.Arrow,
) discovery.KnownFn {
	return knownTo(cat)
}

func (c *Container) WireUsage() error {
	return c.wireUsage()
}

func (c *Container) Library() library {
	return c.library
}
