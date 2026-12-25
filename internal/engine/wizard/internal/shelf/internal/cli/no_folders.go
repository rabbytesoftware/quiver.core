package cli

import (
	"context"

	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/shelf/internal/models"
)

type NoFolders struct{}

func (NoFolders) ClaimedFolders(
	models.Layout,
	models.Claim,
) ([]string, error) {
	return nil, nil
}

func (NoFolders) TakeDown(
	context.Context,
	string,
) error {
	return nil
}

func (NoFolders) PutBack(
	context.Context,
	string,
) error {
	return nil
}
