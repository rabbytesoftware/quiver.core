package placement

import (
	"context"
	"fmt"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

type Placement interface {
	RunEnded(
		ctx context.Context,
		run Run,
	) error
	RunInterrupted(
		ctx context.Context,
		run Run,
	) error
}

type placement struct {
	shelf     Shelf
	getArrow  GetArrowFn
	recordApp RecordAppFn
}

func New(
	shelf Shelf,
	getArrow GetArrowFn,
	recordApp RecordAppFn,
) Placement {
	return &placement{shelf: shelf, getArrow: getArrow, recordApp: recordApp}
}

func (p *placement) RunEnded(
	ctx context.Context,
	run Run,
) error {
	if run.Method == domain.MethodExecute {
		return p.startEnded(ctx, run)
	}
	if run.Outcome != domainRuntime.ExecutionOutcomeSuccess {
		return p.runFailed(ctx, run)
	}
	return p.runSucceeded(ctx, run)
}

func (p *placement) runSucceeded(
	ctx context.Context,
	run Run,
) error {
	switch run.Method {
	case domain.MethodInstall, domain.MethodUpdate:
		return p.recordPlaced(ctx, run)
	default:
		return nil
	}
}

func (p *placement) runFailed(
	ctx context.Context,
	run Run,
) error {
	switch run.Method {
	case domain.MethodInstall:
		return p.RunInterrupted(ctx, run)
	case domain.MethodUpdate, domain.MethodUninstall:
		return p.correct(ctx, run)
	default:
		return nil
	}
}

func (p *placement) startEnded(
	ctx context.Context,
	run Run,
) error {
	if !run.FoundNoApp {
		return nil
	}
	return p.record(ctx, run.Namespace, new(false))
}

func (p *placement) recordPlaced(
	ctx context.Context,
	run Run,
) error {
	placed, err := p.shelf.HasApp(ctx, run.WorkDir)
	if err != nil {
		return fmt.Errorf("placement of %s: %w", run.Namespace, err)
	}
	return p.record(ctx, run.Namespace, &placed)
}

func (p *placement) RunInterrupted(
	ctx context.Context,
	run Run,
) error {
	if run.Method == domain.MethodUninstall {
		return p.record(ctx, run.Namespace, nil)
	}
	placed, err := p.shelf.HasApp(ctx, run.WorkDir)
	if err != nil {
		return fmt.Errorf("placement of %s: %w", run.Namespace, err)
	}
	if !placed {
		return p.record(ctx, run.Namespace, nil)
	}
	return p.record(ctx, run.Namespace, &placed)
}

func (p *placement) correct(
	ctx context.Context,
	run Run,
) error {
	placed, err := p.shelf.HasApp(ctx, run.WorkDir)
	if err != nil {
		return fmt.Errorf("placement of %s: %w", run.Namespace, err)
	}
	known, err := p.known(ctx, run.Namespace)
	if err != nil {
		return err
	}
	if placed && known == nil {
		return nil
	}
	return p.record(ctx, run.Namespace, &placed)
}

func (p *placement) record(
	ctx context.Context,
	ns domain.Namespace,
	placed *bool,
) error {
	known, err := p.known(ctx, ns)
	if err != nil {
		return err
	}
	if isSame(known, placed) {
		return nil
	}
	if err := p.recordApp(ctx, ns, placed); err != nil {
		return fmt.Errorf("placement of %s: %w", ns, err)
	}
	return nil
}

func (p *placement) known(
	ctx context.Context,
	ns domain.Namespace,
) (*bool, error) {
	arrow, err := p.getArrow(ctx, ns)
	if err != nil {
		return nil, fmt.Errorf("placement of %s: %w", ns, err)
	}
	if arrow == nil {
		return nil, fmt.Errorf("placement of %s: %w", ns, apperrors.ErrNotFound)
	}
	return arrow.AppPlaced, nil
}

func isSame(
	a *bool,
	b *bool,
) bool {
	if a == nil || b == nil {
		return a == b
	}
	return *a == *b
}
