//go:build integration

package selfupdate_test

import (
	"bytes"
	"errors"

	"github.com/rabbytesoftware/quiver.core/internal/core/selfmanifest"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/engine/manifold"
)

type unregistered struct {
	manifold.Manifold
}

func (u unregistered) ParseArrow(
	data []byte,
) (*domain.Arrow, error) {
	if bytes.Equal(data, selfmanifest.Raw()) {
		return nil, errors.New("its own manifest can't be read in this test")
	}
	return u.Manifold.ParseArrow(data)
}
