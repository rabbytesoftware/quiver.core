package placing

import (
	"context"
	"errors"
	"fmt"
	"slices"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
	"github.com/rabbytesoftware/quiver.core/internal/engine/deptree"
)

type Placing struct {
	Family

	open func(
		ctx context.Context,
		ns domain.Namespace,
	) (done func(), err error)
	arrow   Arrow
	runtime Runtime
	needs   Needs
	graph   Graph
}

func New(
	family Family,
	open func(
		ctx context.Context,
		ns domain.Namespace,
	) (done func(), err error),
	arrow Arrow,
	runtime Runtime,
	needs Needs,
	graph Graph,
) *Placing {
	return &Placing{Family: family, open: open, arrow: arrow, runtime: runtime, needs: needs, graph: graph}
}

func (p *Placing) ExtendedBy(
	ctx context.Context,
	ns domain.Namespace,
) (domain.Namespace, error) {
	row, err := p.arrow.Get(ctx, ns)
	if err != nil {
		return "", fmt.Errorf("get row: %w", err)
	}
	if row == nil || row.Extends == nil {
		return "", nil
	}
	return row.Extends.Arrow, nil
}

func (p *Placing) Place(
	ctx context.Context,
	order domainRuntime.RunOrder,
) error {
	done, err := p.open(ctx, order.Namespace)
	if err != nil {
		return err
	}
	defer done()
	state, err := p.runtime.GetState(ctx, order.Namespace)
	if err != nil {
		return fmt.Errorf("get state: %w", err)
	}
	if !hasNoFiles(state) {
		return nil
	}
	release, undo, err := p.join(ctx, order.Namespace)
	for isParentLeaving(err) {
		release, undo, err = p.join(ctx, order.Namespace)
	}
	if err != nil {
		return err
	}
	if err := p.settleIn(context.WithoutCancel(ctx), order, release); err != nil {
		return errors.Join(err, undo(context.WithoutCancel(ctx)))
	}
	return nil
}

func hasNoFiles(
	state domain.ArrowState,
) bool {
	return state == "" || state == domain.ArrowStateAbsent || state == domain.ArrowStateRemoved
}

func (p *Placing) join(
	ctx context.Context,
	ns domain.Namespace,
) (release domain.Arrow, undo func(
	ctx context.Context,
) error, err error,
) {
	release, parent, err := p.Choose(ctx, ns)
	if err != nil {
		return domain.Arrow{}, nil, err
	}
	if err := p.requireResolvable(ctx, ns, release); err != nil {
		return domain.Arrow{}, nil, err
	}
	undo, err = p.Join(context.WithoutCancel(ctx), ns, parent)
	return release, undo, err
}

func isParentLeaving(
	err error,
) bool {
	busy, isBusy := errors.AsType[*apperrors.FamilyBusyError](err)
	return isBusy && busy.IsLeaving()
}

func (p *Placing) requireResolvable(
	ctx context.Context,
	ns domain.Namespace,
	release domain.Arrow,
) error {
	for _, need := range p.graph.Declared(&release) {
		if err := p.requireRooted(ctx, ns, need); err != nil {
			return err
		}
	}
	return nil
}

func (p *Placing) requireRooted(
	ctx context.Context,
	ns domain.Namespace,
	need domain.Namespace,
) error {
	needs, err := p.needs.Needs(ctx, need)
	if err != nil {
		return err
	}
	for _, needed := range append(needs, need) {
		if err := p.runtime.RequireEnded(ctx, needed); err != nil {
			return err
		}
	}
	if slices.Contains(needs, ns) {
		return fmt.Errorf("resolve deps: %s needs %s: %w", need, ns, deptree.ErrCyclicDependency)
	}
	return nil
}

func (p *Placing) settleIn(
	ctx context.Context,
	order domainRuntime.RunOrder,
	release domain.Arrow,
) error {
	order.Manifest = &release
	if err := p.runtime.Prepare(ctx, order); err != nil {
		return err
	}
	return p.moveTo(ctx, order.Namespace, release)
}

func (p *Placing) moveTo(
	ctx context.Context,
	ns domain.Namespace,
	release domain.Arrow,
) error {
	recorded, err := p.Recorded(ctx, ns)
	if err != nil {
		return err
	}
	chosen := domain.Available{Ref: release.Resolved.RefOr(ns.Ref()), Commit: release.Resolved.Commit}
	if chosen == recorded {
		return nil
	}
	if err := p.arrow.Advance(ctx, ns, chosen, nil); err != nil {
		return fmt.Errorf("advance to %s: %w", chosen.Ref, err)
	}
	return nil
}

func (p *Placing) Recorded(
	ctx context.Context,
	ns domain.Namespace,
) (domain.Available, error) {
	row, err := p.arrow.Get(ctx, ns)
	if err != nil {
		return domain.Available{}, fmt.Errorf("install: get row: %w", err)
	}
	return domain.Available{Ref: row.Resolved.RefOr(ns.Ref()), Commit: row.Resolved.Commit}, nil
}
