package joining

import (
	"context"
	"fmt"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

type Joining interface {
	Join(
		ctx context.Context,
		ns domain.Namespace,
	) error
	Joined(
		ctx context.Context,
		declared domain.Namespace,
		order domainRuntime.RunOrder,
	) (domainRuntime.RunOrder, error)
}

type joining struct {
	arrow      Arrow
	brackets   Brackets
	extensions Extensions
	waits      WaitsFn
}

func New(
	arrow Arrow,
	brackets Brackets,
	extensions Extensions,
	waits WaitsFn,
) Joining {
	return &joining{arrow: arrow, brackets: brackets, extensions: extensions, waits: waits}
}

func (j *joining) Join(
	ctx context.Context,
	ns domain.Namespace,
) error {
	closeBracket, err := j.brackets.Open(ctx, ns)
	if err != nil {
		return fmt.Errorf("join the parent of %s: %w", ns, err)
	}
	defer closeBracket()
	waits, err := j.waits(ctx, ns)
	if err != nil || !waits {
		return err
	}
	return j.extensions.JoinParent(ctx, ns)
}

func (j *joining) Joined(
	ctx context.Context,
	declared domain.Namespace,
	order domainRuntime.RunOrder,
) (domainRuntime.RunOrder, error) {
	waits, err := j.waits(ctx, order.Namespace)
	if err != nil || !waits {
		return order, err
	}
	arrow, err := j.manifestOf(ctx, order)
	if err != nil {
		return order, err
	}
	if arrow.Extends == nil {
		return order, nil
	}
	if order.Manifest != nil {
		order.Manifest = nil
		order.Namespace, err = j.arrow.AddDependency(ctx, declared)
	}
	if err != nil {
		return order, fmt.Errorf("add dep %s: %w", declared, err)
	}
	return order, j.Join(ctx, order.Namespace)
}

func (j *joining) manifestOf(
	ctx context.Context,
	order domainRuntime.RunOrder,
) (*domain.Arrow, error) {
	if order.Manifest != nil {
		return order.Manifest, nil
	}
	row, err := j.arrow.Get(ctx, order.Namespace)
	if err != nil {
		return nil, fmt.Errorf("read dep %s: %w", order.Namespace, err)
	}
	return row, nil
}
