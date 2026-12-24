package parentturn

import (
	"context"
	"fmt"

	"github.com/rabbytesoftware/quiver.core/internal/core/turn"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

type ParentTurn interface {
	Take(
		ctx context.Context,
		parent domain.Namespace,
	) (done func(), err error)
}

type parentTurn struct {
	parents turn.Turn[domain.Namespace]
}

func New() ParentTurn {
	return &parentTurn{parents: turn.New[domain.Namespace]()}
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
