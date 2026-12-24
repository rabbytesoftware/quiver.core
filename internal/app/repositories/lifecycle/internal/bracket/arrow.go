package bracket

import (
	"context"

	"github.com/rabbytesoftware/quiver.core/internal/app/models/manifest"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

type Arrow interface {
	ResolveCatalogued(
		ctx context.Context,
		ns domain.Namespace,
	) (domain.Namespace, error)
	Get(
		ctx context.Context,
		ns domain.Namespace,
	) (*domain.Arrow, error)
	CheckAvailable(
		ctx context.Context,
		ns domain.Namespace,
	) (*domain.Available, error)
	TargetUnmoved(
		ctx context.Context,
		ns domain.Namespace,
		target domain.Available,
	) (bool, error)
	FetchTarget(
		ctx context.Context,
		ns domain.Namespace,
		target domain.Available,
		known *manifest.Fetched,
	) (manifest.Fetched, error)
	InstalledManifest(
		ctx context.Context,
		ns domain.Namespace,
	) (manifest.Fetched, error)
	StageTarget(
		ctx context.Context,
		ns domain.Namespace,
		target manifest.Fetched,
	) (*domain.Arrow, error)
	Advance(
		ctx context.Context,
		ns domain.Namespace,
		target domain.Available,
		known *manifest.Fetched,
	) error
}
