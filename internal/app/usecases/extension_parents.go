package usecases

import (
	"cmp"
	"context"
	"fmt"

	"github.com/rabbytesoftware/quiver.core/internal/app/models"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/graph"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

type extensionParents struct {
	graph graph.Graph
}

func (p *extensionParents) withParents(
	ctx context.Context,
	arrows []models.ArrowListDTO,
) ([]models.ArrowListDTO, error) {
	for i, arrow := range arrows {
		parent, err := p.parentOfAny(ctx, arrow)
		if err != nil {
			return nil, fmt.Errorf("list: %w", err)
		}
		arrows[i].Parent = parent
	}
	return arrows, nil
}

func (p *extensionParents) parentOfAny(
	ctx context.Context,
	arrow models.ArrowListDTO,
) (parent domain.Namespace, err error) {
	for _, version := range arrow.Versions {
		found, err := p.parentOf(ctx, arrow.Namespace.WithRef(version.Ref), version.State)
		if err != nil {
			return "", err
		}
		parent = cmp.Or(parent, found)
	}
	return parent, nil
}

func (p *extensionParents) parentOf(
	ctx context.Context,
	ns domain.Namespace,
	state domain.ArrowState,
) (domain.Namespace, error) {
	if !state.IsInstalled() {
		return "", nil
	}
	parent, _, err := p.graph.ParentOf(ctx, ns)
	return parent, err
}
