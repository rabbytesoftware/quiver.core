package kin

import (
	"context"

	"github.com/rabbytesoftware/quiver.core/internal/app/models"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

type Plans interface {
	Resolve(
		ctx context.Context,
		ns domain.Namespace,
	) (models.Plan, error)
	DiffDeps(
		before *domain.Arrow,
		after *domain.Arrow,
	) models.DepDiff
}
