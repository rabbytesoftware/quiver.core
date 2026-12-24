package extension_test

import (
	"context"

	"github.com/rabbytesoftware/quiver.core/internal/app/models"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

type library struct {
	kept
	parents    []domain.Arrow
	parentsErr error
	hits       []models.CatalogHit
	hitsErr    error
	limit      int
}

func (l *library) Search(
	_ context.Context,
	q models.SearchQuery,
) ([]models.CatalogHit, error) {
	l.limit = q.Limit
	return l.hits, l.hitsErr
}

func (l *library) ParentVersions(
	context.Context,
	domain.Namespace,
) ([]domain.Arrow, error) {
	return l.parents, l.parentsErr
}
