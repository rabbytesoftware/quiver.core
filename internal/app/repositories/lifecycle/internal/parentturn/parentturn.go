package parentturn

import (
	"context"
	"errors"
	"fmt"
	"sync"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/domain/downloadjob"
)

type ParentTurn struct {
	rows Rows

	mu     sync.Mutex
	holds  map[domain.Namespace]*hold
	onFree func()
}

func New(
	rows Rows,
) *ParentTurn {
	return &ParentTurn{rows: rows, holds: map[domain.Namespace]*hold{}, onFree: func() {}}
}

func (p *ParentTurn) OnFree(
	react func(),
) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.onFree = react
}

func (p *ParentTurn) TakeToUninstall(
	parent domain.Namespace,
) (done func(), holder domain.Namespace, err error) {
	done, held := p.take(parent, Holder{Arrow: parent, Doing: domain.ArrowStateUninstalling})
	if held != nil {
		return nil, held.by.Arrow, apperrors.NewFamilyBusy("uninstall", held.by.Arrow, held.by.Doing)
	}
	return done, "", nil
}

func (p *ParentTurn) AwaitToUninstall(
	ctx context.Context,
	parent domain.Namespace,
) (done func(), err error) {
	for {
		done, held := p.take(parent, Holder{Arrow: parent, Doing: domain.ArrowStateUninstalling})
		if held == nil {
			return done, nil
		}
		if err := awaitOver(ctx, held); err != nil {
			return nil, fmt.Errorf("wait for what changes %s: %w", parent, err)
		}
	}
}

func awaitOver(
	ctx context.Context,
	held *hold,
) error {
	select {
	case <-held.over:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (p *ParentTurn) Enter(
	ctx context.Context,
	job downloadjob.Job,
) (done func(), entered bool, err error) {
	parent, needsTurn, err := p.familyOf(ctx, job)
	if err != nil {
		return nil, false, err
	}
	if !needsTurn {
		return leaveNothing, true, nil
	}
	done, held := p.take(parent, Holder{Arrow: job.Namespace, Doing: stateDuring(job.Verb), JobID: job.ID})
	return done, held == nil, nil
}

func leaveNothing() {}

func (p *ParentTurn) IsFree(
	ctx context.Context,
	job downloadjob.Job,
) (bool, error) {
	parent, needsTurn, err := p.familyOf(ctx, job)
	if err != nil || !needsTurn {
		return err == nil, err
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	held, isHeld := p.holds[parent.BareNamespace()]
	return !isHeld || held.by.JobID == job.ID, nil
}

func (p *ParentTurn) take(
	parent domain.Namespace,
	by Holder,
) (done func(), held *hold) {
	p.mu.Lock()
	defer p.mu.Unlock()
	family := parent.BareNamespace()
	if held, isHeld := p.holds[family]; isHeld {
		return nil, held
	}
	p.holds[family] = &hold{by: by, over: make(chan struct{})}
	return func() { p.free(family) }, nil
}

func (p *ParentTurn) free(
	family domain.Namespace,
) {
	p.mu.Lock()
	close(p.holds[family].over)
	delete(p.holds, family)
	react := p.onFree
	p.mu.Unlock()
	react()
}

func (p *ParentTurn) familyOf(
	ctx context.Context,
	job downloadjob.Job,
) (parent domain.Namespace, needsTurn bool, err error) {
	row, err := p.rows.Get(ctx, job.Namespace)
	if err != nil && !errors.Is(err, apperrors.ErrNotFound) {
		return "", false, fmt.Errorf("whom %s extends: %w", job.Namespace, err)
	}
	if row != nil && row.Extends != nil {
		return row.Extends.Arrow, true, nil
	}
	return job.Namespace, job.Verb == downloadjob.VerbUpdate, nil
}

func stateDuring(
	verb downloadjob.Verb,
) domain.ArrowState {
	if verb == downloadjob.VerbUpdate {
		return domain.ArrowStateUpdating
	}
	return domain.ArrowStateInstalling
}
