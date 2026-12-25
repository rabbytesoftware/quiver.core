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

	droppedBy DroppedByFn

	mu       sync.Mutex
	holds    map[domain.Namespace][]*hold
	still    map[domain.Namespace]chan struct{}
	onFree   func()
	onChange func()
}

func New(
	rows Rows,
	links Links,
) *ParentTurn {
	return &ParentTurn{
		rows: rows, links: links, holds: map[domain.Namespace][]*hold{}, still: map[domain.Namespace]chan struct{}{},
		onFree: func() {}, onChange: func() {},
		droppedBy: droppingNothing,
	}
}

func (p *ParentTurn) DroppedBy(
	droppedBy DroppedByFn,
) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.droppedBy = droppedBy
}

func (p *ParentTurn) OnFree(
	react func(),
) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.onFree = react
}

func (p *ParentTurn) OnChange(
	react func(),
) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.onChange = react
}

func (p *ParentTurn) TakeToUninstall(
	parent domain.Namespace,
) (done func(), holder domain.Namespace, err error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	by := leaving(parent)
	held := p.leavingLocked(parent)
	if held == nil {
		held = p.hindering(by, nil)
	}
	if held != nil {
		return nil, held.by.Arrow, busyWith("uninstall", held.by)
	}
	taken := p.holdLocked(by)
	return func() { p.release(taken)() }, "", nil
}

func (p *ParentTurn) AwaitToUninstall(
	ctx context.Context,
	parent domain.Namespace,
	prepare func(
		ctx context.Context,
	) error,
) (done func(), err error) {
	own, err := p.register(parent)
	if err != nil {
		return nil, err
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
) (*hold, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if held := p.leavingLocked(parent); held != nil {
		return nil, busyWith("uninstall", held.by)
	}
	return p.holdLocked(leaving(parent)), nil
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

func (p *ParentTurn) WithdrawFrom(
	ctx context.Context,
	parent domain.Namespace,
	extension domain.Namespace,
	cancel func(
		ctx context.Context,
	) error,
) error {
	letMove, isIts, err := p.keepStill(ctx, parent, extension)
	if err != nil || !isIts {
		return err
	}
	defer letMove()
	return cancel(ctx)
}

func (p *ParentTurn) keepStill(
	ctx context.Context,
	parent domain.Namespace,
	extension domain.Namespace,
) (letMove func(), isIts bool, err error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	linked, _, err := p.links.ParentOf(ctx, extension)
	if err != nil {
		return nil, false, fmt.Errorf("whom %s extends: %w", extension, err)
	}
	if linked != parent {
		return nil, false, nil
	}
	over := make(chan struct{})
	p.still[extension] = over
	return func() { p.letMove(extension, over) }, true, nil
}

func (p *ParentTurn) letMove(
	extension domain.Namespace,
	over chan struct{},
) {
	p.mu.Lock()
	defer p.mu.Unlock()
	delete(p.still, extension)
	close(over)
}

func (p *ParentTurn) lockToMove(
	ctx context.Context,
	extension domain.Namespace,
) error {
	p.mu.Lock()
	for over, isStill := p.still[extension]; isStill; over, isStill = p.still[extension] {
		p.mu.Unlock()
		if err := awaitOver(ctx, over); err != nil {
			return fmt.Errorf("wait until the job of %s is withdrawn: %w", extension, err)
		}
		p.mu.Lock()
	}
	return nil
}

func (p *ParentTurn) Join(
	ctx context.Context,
	extension domain.Namespace,
	parent domain.Namespace,
	link func() error,
) error {
	if err := p.lockToMove(ctx, extension); err != nil {
		return err
	}
	defer p.mu.Unlock()
	if held := p.leavingLocked(parent); held != nil {
		return busyWith("install", held.by)
	}
	return p.moveLocked(extension, parent, link)
}

func (p *ParentTurn) Return(
	ctx context.Context,
	extension domain.Namespace,
	parent domain.Namespace,
	link func() error,
) error {
	if err := p.lockToMove(ctx, extension); err != nil {
		return err
	}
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
) Holder {
	return Holder{Arrow: parent, Doing: domain.ArrowStateUninstalling}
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
	p.mu.Lock()
	defer p.mu.Unlock()
	by, err = p.withParentLocked(ctx, by)
	if err != nil || p.hindering(by, nil) != nil {
		return nil, false, err
	}
	taken := p.holdLocked(by)
	return func() { p.free(taken) }, true, nil
}

func (p *ParentTurn) withParentLocked(
	ctx context.Context,
	by Holder,
) (Holder, error) {
	if by.Extended == "" {
		return by, nil
	}
	parent, _, err := p.links.ParentOf(ctx, by.Arrow)
	by.Parent = parent
	return by, err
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
	by, err = p.withParentLocked(ctx, by)
	if err != nil {
		return false, err
	}
	held := p.hindering(by, nil)
	return held == nil || held.by.JobID == job.ID, nil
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
	return p.droppingToo(by, own)
}

func (p *ParentTurn) droppingToo(
	by Holder,
	own *hold,
) *hold {
	for _, holds := range p.holds {
		if held := dropsWithOneOf(holds, by, own); held != nil {
			return held
		}
	}
	return nil
}

func dropsWithOneOf(
	holds []*hold,
	by Holder,
	own *hold,
) *hold {
	for _, held := range holds {
		if held != own && by.dropsWith(held.by) {
			return held
		}
	}
	return nil
}

func droppingNothing(
	context.Context,
	downloadjob.Job,
) ([]domain.Namespace, error) {
	return nil, nil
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
	wake := p.release(taken)
	p.changed()()
	wake()
}

func (p *ParentTurn) changed() (react func()) {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.onChange
}

func (p *ParentTurn) release(
	taken *hold,
) (react func()) {
	p.mu.Lock()
	defer p.mu.Unlock()
	close(taken.over)
	family := taken.by.family()
	p.holds[family] = slices.DeleteFunc(p.holds[family], func(held *hold) bool { return held == taken })
	if len(p.holds[family]) == 0 {
		delete(p.holds, family)
	}
	return p.onFree
}

func (p *ParentTurn) holderOf(
	ctx context.Context,
	job downloadjob.Job,
) (by Holder, needsTurn bool, err error) {
	by, needsTurn, err = p.memberOf(ctx, job)
	if err != nil || !needsTurn {
		return by, needsTurn, err
	}
	by.Dropping, err = p.dropping(ctx, job)
	return by, true, err
}

func (p *ParentTurn) dropping(
	ctx context.Context,
	job downloadjob.Job,
) ([]domain.Namespace, error) {
	p.mu.Lock()
	droppedBy := p.droppedBy
	p.mu.Unlock()
	dropped, err := droppedBy(ctx, job)
	if err != nil {
		return nil, fmt.Errorf("what the update of %s drops: %w", job.Namespace, err)
	}
	return dropped, nil
}

func (p *ParentTurn) memberOf(
	ctx context.Context,
	job downloadjob.Job,
) (by Holder, needsTurn bool, err error) {
	by = Holder{Arrow: job.Namespace, Doing: stateDuring(job.Verb), JobID: job.ID}
	row, err := p.rows.Get(ctx, job.Namespace)
	if err != nil && !errors.Is(err, apperrors.ErrNotFound) {
		return Holder{}, false, fmt.Errorf("whom %s extends: %w", job.Namespace, err)
	}
	if row == nil || row.Extends == nil {
		return by, job.Verb != downloadjob.VerbInstall, nil
	}
	by.Extended = row.Extends.Arrow
	return by, true, nil
}

func stateDuring(
	verb downloadjob.Verb,
) domain.ArrowState {
	if verb == downloadjob.VerbInstall {
		return domain.ArrowStateInstalling
	}
	return domain.ArrowStateUpdating
}
