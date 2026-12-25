package claim

import (
	"context"
	"errors"
	"fmt"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/engine/deptree"
)

type Claim interface {
	RefuseHeld(
		ctx context.Context,
		to domain.Namespace,
		added []domain.Namespace,
	) error
	EnterRow(
		version *domain.Arrow,
	) (leave func(), err error)
	EnterSteps(
		version *domain.Arrow,
		added []domain.Namespace,
	) (leave func(), err error)
}

type claim struct {
	entrance Entrance
	needs    Needs
}

func New(
	entrance Entrance,
	needs Needs,
) Claim {
	return &claim{entrance: entrance, needs: needs}
}

func (c *claim) RefuseHeld(
	ctx context.Context,
	to domain.Namespace,
	added []domain.Namespace,
) error {
	leave, err := c.entrance.EnterName("switch", to)
	if err != nil {
		return err
	}
	defer leave()
	err = c.entrance.RefuseHeld(ctx, "switch", added)
	if errors.Is(err, deptree.ErrCyclicDependency) {
		return fmt.Errorf("%w: %w", apperrors.ErrInvalidManifest, err)
	}
	return err
}

func (c *claim) EnterRow(
	version *domain.Arrow,
) (leave func(), err error) {
	return c.entrance.EnterNeeds("switch", version)
}

func (c *claim) EnterSteps(
	version *domain.Arrow,
	added []domain.Namespace,
) (leave func(), err error) {
	leaveNeeds, err := c.EnterRow(version)
	if err != nil {
		return nil, err
	}
	drop := c.needs.Add(added)
	return func() {
		drop()
		leaveNeeds()
	}, nil
}
