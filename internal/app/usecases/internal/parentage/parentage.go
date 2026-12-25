package parentage

import (
	"cmp"
	"context"
	"fmt"

	"github.com/rabbytesoftware/quiver.core/internal/app/models"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/graph"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

type Parentage interface {
	WithParents(
		ctx context.Context,
		arrows []models.ArrowListDTO,
	) ([]models.ArrowListDTO, error)
	ParentOf(
		ctx context.Context,
		ns domain.Namespace,
		state domain.ArrowState,
	) (domain.Namespace, error)
}

type parentage struct {
	graph graph.Graph
}

func New(
	graph graph.Graph,
) Parentage {
	return &parentage{graph: graph}
}

func (p *parentage) WithParents(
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

func (p *parentage) parentOfAny(
	ctx context.Context,
	arrow models.ArrowListDTO,
) (parent domain.Namespace, err error) {
	for _, version := range arrow.Versions {
		found, err := p.ParentOf(ctx, arrow.Namespace.WithRef(version.Ref), version.State)
		if err != nil {
			return "", err
		}
		parent = cmp.Or(parent, found)
	}
	return parent, nil
}

func (p *parentage) ParentOf(
	ctx context.Context,
	ns domain.Namespace,
	state domain.ArrowState,
) (domain.Namespace, error) {
	if !state.IsInstalled() {
		return "", nil
	}
	parent, _, err := p.graph.ParentOf(ctx, ns)
	if err != nil {
		return "", fmt.Errorf("parent of an extension: %w", err)
	}
	return parent, nil
}
