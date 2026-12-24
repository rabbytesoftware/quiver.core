package vault

import (
	"context"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

const quiverFilename = "collection.json"

type Vault interface {
	GetArrow(
		ctx context.Context,
		ns domain.Namespace,
	) (ManifestFile, error)

	GetCollection(
		ctx context.Context,
		ns domain.Namespace,
	) (*CollectionVaultEntry, string, error)

	WorkDir(
		ctx context.Context,
		ns domain.Namespace,
	) (string, error)

	PutArrow(
		ctx context.Context,
		ns domain.Namespace,
		file ManifestFile,
	) error

	PutArrowNotFound(
		ctx context.Context,
		ns domain.Namespace,
		commit string,
	) error

	PutCollection(
		ctx context.Context,
		ns domain.Namespace,
		quiver *domain.Collection,
	) (string, error)

	ListCachedCollections(
		ctx context.Context,
	) ([]domain.Namespace, error)

	DeleteArrow(
		ctx context.Context,
		ns domain.Namespace,
	) error

	DeleteWorkDir(
		ctx context.Context,
		ns domain.Namespace,
	) error

	Rehome(
		ctx context.Context,
		from domain.Namespace,
		to domain.Namespace,
	) error

	DeleteCollection(
		ctx context.Context,
		ns domain.Namespace,
	) error

	ListVersions(
		ctx context.Context,
		ns domain.Namespace,
	) ([]string, error)

	SearchArrows(
		ctx context.Context,
		q IndexQuery,
	) ([]IndexRow, error)

	ForgetArrow(
		ctx context.Context,
		ns domain.Namespace,
	) error

	Start(
		ctx context.Context,
	)

	Close() error
}
