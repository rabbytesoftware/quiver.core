package deps

import (
	"context"
	"fmt"
	"slices"

	"github.com/rabbytesoftware/quiver.core/internal/app/models"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

type keepers struct {
	arrow   Arrow
	runtime Runtime
}

func (k *keepers) of(
	ctx context.Context,
	isAsked func(
		name domain.Namespace,
	) bool,
) ([]domain.Namespace, error) {
	arrows, err := k.arrow.List(ctx, nil)
	if err != nil {
		return nil, fmt.Errorf("list rows: %w", err)
	}
	keeping := []domain.Namespace{}
	for _, arrow := range arrows {
		found, err := k.among(ctx, arrow.Versions, isAsked)
		if err != nil {
			return nil, err
		}
		keeping = append(keeping, found...)
	}
	return keeping, nil
}

func (k *keepers) among(
	ctx context.Context,
	owners []models.VersionView,
	isAsked func(
		name domain.Namespace,
	) bool,
) ([]domain.Namespace, error) {
	keeping := []domain.Namespace{}
	for _, owner := range owners {
		rt, err := k.runtime.GetRuntime(ctx, owner.Namespace)
		if err != nil {
			return nil, fmt.Errorf("get runtime of %s: %w", owner.Namespace, err)
		}
		if rt == nil || !isPresent(rt.State) || !slices.ContainsFunc(rt.PendingDeps().KeptDeps, isAsked) {
			continue
		}
		keeping = append(keeping, owner.Namespace)
	}
	return keeping, nil
}
