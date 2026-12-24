package parentturn

import (
	"context"
	"errors"
	"fmt"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	"github.com/rabbytesoftware/quiver.core/internal/core/turn"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

type ParentTurn interface {
	Take(
		ctx context.Context,
		parent domain.Namespace,
	) (done func(), err error)
	TakeFamily(
		ctx context.Context,
		member domain.Namespace,
	) (done func(), err error)
}

type parentTurn struct {
	rows    Rows
	parents turn.Turn[domain.Namespace]
}

func New(
	rows Rows,
) ParentTurn {
	return &parentTurn{rows: rows, parents: turn.New[domain.Namespace]()}
}

func (p *parentTurn) Take(
	ctx context.Context,
	parent domain.Namespace,
) (done func(), err error) {
	done, err = p.parents.Take(ctx, parent.BareNamespace())
	if err != nil {
		return nil, fmt.Errorf("wait for what changes %s: %w", parent, err)
	}
	return done, nil
}

func (p *parentTurn) TakeFamily(
	ctx context.Context,
	member domain.Namespace,
) (done func(), err error) {
	row, err := p.rows.Get(ctx, member)
	if err != nil && !errors.Is(err, apperrors.ErrNotFound) {
		return nil, fmt.Errorf("whom %s extends: %w", member, err)
	}
	if row == nil || row.Extends == nil {
		return p.Take(ctx, member)
	}
	return p.Take(ctx, row.Extends.Arrow)
}
