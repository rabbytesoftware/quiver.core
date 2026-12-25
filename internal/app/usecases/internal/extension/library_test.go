package extension_test

import (
	"context"

	"github.com/rabbytesoftware/quiver.core/internal/app/models"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

type library struct {
	hits        []models.CatalogHit
	hitsErr     error
	versions    map[domain.Namespace][]domain.Arrow
	versionsErr error
	limit       int
}

func (l *library) Search(
	_ context.Context,
	q models.SearchQuery,
) ([]models.CatalogHit, error) {
	l.limit = q.Limit
	return l.hits, l.hitsErr
}

func (l *library) Versions(
	_ context.Context,
	ns domain.Namespace,
) ([]domain.Arrow, error) {
	return l.versions[ns], l.versionsErr
}
