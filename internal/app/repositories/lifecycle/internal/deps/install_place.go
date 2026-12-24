package deps

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/domain/downloadjob"
	"github.com/rabbytesoftware/quiver.core/internal/engine/deptree"
)

func extendedBy(
	ctx context.Context,
	arrow Arrow,
	ns domain.Namespace,
) (domain.Namespace, error) {
	row, err := arrow.Get(ctx, ns)
	if err != nil {
		return "", fmt.Errorf("get row: %w", err)
	}
	if row == nil || row.Extends == nil {
		return "", nil
	}
	return row.Extends.Arrow, nil
}

func (p *installPlanner) openDependency(
	ctx context.Context,
	ns domain.Namespace,
) (done func(), err error) {
	done, err = p.family.Brackets.Open(ctx, ns)
	if err != nil {
		return nil, err
	}
	if err := p.requireNoExtension(ctx, orderFor(downloadjob.Job{}, ns, nil)); err != nil {
		done()
		return nil, err
	}
	return done, nil
}

func (p *installPlanner) place(
	ctx context.Context,
	ns domain.Namespace,
	vars map[string]string,
) error {
	done, err := p.family.Brackets.Open(ctx, ns)
	if err != nil {
		return err
	}
	defer done()
	waits, err := stateIs(ctx, p.runtime, ns, needsFiles)
	if err != nil || !waits {
		return err
	}
	release, parent, err := p.family.Choosing.Choose(ctx, ns)
	if err != nil {
		return err
	}
	if err := p.requirePrepared(ctx, ns, release, vars); err != nil {
		return err
	}
	return p.settleIn(context.WithoutCancel(ctx), ns, release, parent)
}

func (p *installPlanner) requirePrepared(
	ctx context.Context,
	ns domain.Namespace,
	release domain.Arrow,
	vars map[string]string,
) error {
	for _, edge := range p.plans.DiffDeps(&domain.Arrow{}, &release).Added {
		plan, err := p.plans.Resolve(ctx, edge.Namespace)
		if err != nil {
			return fmt.Errorf("resolve deps: %w", err)
		}
		if slices.Contains(namespacesOf(plan), ns) {
			return fmt.Errorf("resolve deps: %s needs %s: %w", edge.Namespace, ns, deptree.ErrCyclicDependency)
		}
	}
	order := orderFor(downloadjob.Job{}, ns, vars)
	order.Manifest = &release
	return p.runtime.Prepare(ctx, order)
}

func (p *installPlanner) settleIn(
	ctx context.Context,
	ns domain.Namespace,
	release domain.Arrow,
	parent domain.Namespace,
) error {
	undo, err := p.family.Joining.Join(ctx, ns, parent)
	if err != nil {
		return err
	}
	if err := p.moveTo(ctx, ns, release); err != nil {
		return errors.Join(err, undo(ctx))
	}
	return nil
}

func (p *installPlanner) moveTo(
	ctx context.Context,
	ns domain.Namespace,
	release domain.Arrow,
) error {
	recorded, err := p.recordedTarget(ctx, ns)
	if err != nil {
		return err
	}
	chosen := domain.Available{Ref: release.Resolved.RefOr(ns.Ref()), Commit: release.Resolved.Commit}
	if chosen == recorded {
		return nil
	}
	if err := p.arrow.Advance(ctx, ns, chosen); err != nil {
		return fmt.Errorf("advance to %s: %w", chosen.Ref, err)
	}
	return nil
}
