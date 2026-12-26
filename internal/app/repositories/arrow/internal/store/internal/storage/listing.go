package storage

import (
	"context"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

type Listing interface {
	FindRows(
		ctx context.Context,
	) ([]domain.Namespace, error)
	FindVersions(
		ctx context.Context,
		ns domain.Namespace,
	) ([]VersionRef, error)
}
