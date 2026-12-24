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
		return nil, held.Arrow, busyWith("uninstall", *held)
	}
	return done, "", nil
}

func (p *ParentTurn) AwaitToUninstall(
	ctx context.Context,
	parent domain.Namespace,
	extensions []domain.Namespace,
	prepare func(
		ctx context.Context,
	) error,
) (done func(), err error) {
	own, held := p.register(parent, extensions)
	if held != nil {
		return nil, busyWith("uninstall", *held)
	}
	err = prepare(ctx)
	if err == nil {
		err = p.awaitTurn(ctx, own)
	}
	if err != nil {
		p.free(own)
		return nil, err
	}
	return func() { p.free(own) }, nil
}

func (p *ParentTurn) register(
	parent domain.Namespace,
	extensions []domain.Namespace,
) (own *hold, held *Holder) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if held := p.leavingLocked(parent); held != nil {
		return nil, held.copied()
	}
	return p.holdLocked(leaving(parent, extensions)), nil
}

func (p *ParentTurn) awaitTurn(
	ctx context.Context,
	own *hold,
) error {
	for over := p.untilFree(own); over != nil; over = p.untilFree(own) {
		if err := awaitOver(ctx, over); err != nil {
			return fmt.Errorf("wait for what changes %s: %w", own.by.Arrow, err)
		}
	}
	return nil
}

func (p *ParentTurn) untilFree(
	own *hold,
) (over <-chan struct{}) {
	p.mu.Lock()
	defer p.mu.Unlock()
	held := p.hindering(own.by, own)
	if held == nil {
		return nil
	}
	return held.over
}

func (p *ParentTurn) IsLeaving(
	parent domain.Namespace,
) bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.leavingLocked(parent) != nil
}

func (p *ParentTurn) leavingLocked(
	parent domain.Namespace,
) *hold {
	for _, held := range p.holds[parent.BareNamespace()] {
		if held.by.isLeaving() && held.by.Arrow == parent {
			return held
		}
	}
	return nil
}

func (p *ParentTurn) Join(
	extension domain.Namespace,
	parent domain.Namespace,
	link func() error,
) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	if held := p.leavingLocked(parent); held != nil {
		return busyWith("install", held.by)
	}
	return p.moveLocked(extension, parent, link)
}

func (p *ParentTurn) Return(
	extension domain.Namespace,
	parent domain.Namespace,
	link func() error,
) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.moveLocked(extension, parent, link)
}

func (p *ParentTurn) moveLocked(
	extension domain.Namespace,
	parent domain.Namespace,
	link func() error,
) error {
	if err := link(); err != nil {
		return err
	}
	for _, held := range p.holds[parent.BareNamespace()] {
		held.follow(extension, parent)
	}
	return nil
}

func busyWith(
	op string,
	by Holder,
) error {
	return apperrors.NewFamilyBusy(op, by.Arrow, by.Doing)
}

func leaving(
	parent domain.Namespace,
	extensions []domain.Namespace,
) Holder {
	return Holder{Arrow: parent, Doing: domain.ArrowStateUninstalling, Extensions: extensions}
}

func awaitOver(
	ctx context.Context,
	over <-chan struct{},
) error {
	select {
	case <-over:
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
	held := p.hindering(by, nil)
	return held == nil || held.by.JobID == job.ID, nil
}

func (p *ParentTurn) take(
	by Holder,
) (done func(), held *Holder) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if held := p.leavingLocked(by.Arrow); held != nil && by.isLeaving() {
		return nil, held.copied()
	}
	if held := p.hindering(by, nil); held != nil {
		return nil, held.copied()
	}
	taken := p.holdLocked(by)
	return func() { p.free(taken) }, nil
}

func (p *ParentTurn) hindering(
	by Holder,
	own *hold,
) *hold {
	for _, held := range p.holds[by.family()] {
		if held != own && by.isHinderedBy(held.by) {
			return held
		}
	}
	return nil
}

func (p *ParentTurn) holdLocked(
	by Holder,
) *hold {
	taken := &hold{by: by, over: make(chan struct{})}
	p.holds[by.family()] = append(p.holds[by.family()], taken)
	return taken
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
