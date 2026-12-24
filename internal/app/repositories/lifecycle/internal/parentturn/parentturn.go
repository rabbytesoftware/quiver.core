package parentturn

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"sync"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/domain/downloadjob"
)

type ParentTurn struct {
	rows  Rows
	links Links

	mu     sync.Mutex
	holds  map[domain.Namespace][]*hold
	onFree func()
}

func New(
	rows Rows,
	links Links,
) *ParentTurn {
	return &ParentTurn{rows: rows, links: links, holds: map[domain.Namespace][]*hold{}, onFree: func() {}}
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
	extensions []domain.Namespace,
) (done func(), holder domain.Namespace, err error) {
	done, held := p.take(leaving(parent, extensions))
	if held != nil {
		return nil, held.by.Arrow, apperrors.NewFamilyBusy("uninstall", held.by.Arrow, held.by.Doing)
	}
	return done, "", nil
}

func (p *ParentTurn) AwaitToUninstall(
	ctx context.Context,
	parent domain.Namespace,
	extensions []domain.Namespace,
) (done func(), err error) {
	by := leaving(parent, extensions)
	standBack := p.hold(&hold{by: by, isWaiting: true, over: make(chan struct{})})
	defer standBack()
	for {
		done, held := p.take(by)
		if held == nil {
			return done, nil
		}
		if err := awaitOver(ctx, held); err != nil {
			return nil, fmt.Errorf("wait for what changes %s: %w", parent, err)
		}
	}
}

func leaving(
	parent domain.Namespace,
	extensions []domain.Namespace,
) Holder {
	return Holder{Arrow: parent, Doing: domain.ArrowStateUninstalling, Extensions: extensions}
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
	by, needsTurn, err := p.holderOf(ctx, job)
	if err != nil {
		return nil, false, err
	}
	if !needsTurn {
		return leaveNothing, true, nil
	}
	done, held := p.take(by)
	return done, held == nil, nil
}

func leaveNothing() {}

func (p *ParentTurn) IsFree(
	ctx context.Context,
	job downloadjob.Job,
) (bool, error) {
	by, needsTurn, err := p.holderOf(ctx, job)
	if err != nil || !needsTurn {
		return err == nil, err
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	held := p.hindering(by)
	return held == nil || held.by.JobID == job.ID, nil
}

func (p *ParentTurn) take(
	by Holder,
) (done func(), held *hold) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if held := p.hindering(by); held != nil {
		return nil, held
	}
	return p.holdLocked(&hold{by: by, over: make(chan struct{})}), nil
}

func (p *ParentTurn) hindering(
	by Holder,
) *hold {
	holds := p.holds[by.family()]
	at := slices.IndexFunc(holds, func(held *hold) bool { return held.hinders(by) })
	if at < 0 {
		return nil
	}
	return holds[at]
}

func (p *ParentTurn) hold(
	taken *hold,
) (done func()) {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.holdLocked(taken)
}

func (p *ParentTurn) holdLocked(
	taken *hold,
) (done func()) {
	family := taken.by.family()
	p.holds[family] = append(p.holds[family], taken)
	return func() { p.free(taken) }
}

func (p *ParentTurn) free(
	taken *hold,
) {
	p.mu.Lock()
	close(taken.over)
	family := taken.by.family()
	p.holds[family] = slices.DeleteFunc(p.holds[family], func(held *hold) bool { return held == taken })
	if len(p.holds[family]) == 0 {
		delete(p.holds, family)
	}
	react := p.onFree
	p.mu.Unlock()
	react()
}

func (p *ParentTurn) holderOf(
	ctx context.Context,
	job downloadjob.Job,
) (by Holder, needsTurn bool, err error) {
	by = Holder{Arrow: job.Namespace, Doing: stateDuring(job.Verb), JobID: job.ID}
	row, err := p.rows.Get(ctx, job.Namespace)
	if err != nil && !errors.Is(err, apperrors.ErrNotFound) {
		return Holder{}, false, fmt.Errorf("whom %s extends: %w", job.Namespace, err)
	}
	if row == nil || row.Extends == nil {
		return by, job.Verb == downloadjob.VerbUpdate, nil
	}
	by.Extended = row.Extends.Arrow
	by.Parent, _, err = p.links.ParentOf(ctx, job.Namespace)
	return by, err == nil, err
}

func stateDuring(
	verb downloadjob.Verb,
) domain.ArrowState {
	if verb == downloadjob.VerbUpdate {
		return domain.ArrowStateUpdating
	}
	return domain.ArrowStateInstalling
}
