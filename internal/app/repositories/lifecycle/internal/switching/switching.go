package switching

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"sync"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/bracket"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/commits"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/deps"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

type Arrow interface {
	bracket.Arrow
	ResolveRelease(
		ctx context.Context,
		ns domain.Namespace,
	) (*domain.Arrow, error)
	Add(
		ctx context.Context,
		ns domain.Namespace,
	) error
	Save(
		ctx context.Context,
		row domain.Arrow,
	) error
	Remove(
		ctx context.Context,
		ns domain.Namespace,
	) error
	AdmitWorkDirMove(
		ctx context.Context,
		from domain.Namespace,
		to domain.Namespace,
	) error
	MoveWorkDir(
		ctx context.Context,
		from domain.Namespace,
		to domain.Namespace,
	) error
}

type Runtime interface {
	bracket.Runtime
	GetRuntime(
		ctx context.Context,
		ns domain.Namespace,
	) (*domainRuntime.ArrowRuntime, error)
	Inherit(
		ctx context.Context,
		rt domainRuntime.ArrowRuntime,
	) error
	ReconcileVersionBadge(
		ctx context.Context,
		ns domain.Namespace,
	) error
}

type Switcher interface {
	Switch(
		ctx context.Context,
		ns domain.Namespace,
		selector string,
		vars map[string]string,
	) (row domain.Namespace, updating bool, err error)
	Ended(
		ctx context.Context,
		ns domain.Namespace,
		succeeded bool,
	) (isSwitchedBack bool)
}

type wayBack struct {
	old   domain.Arrow
	known *domain.Arrow
}

type switcher struct {
	arrow          Arrow
	runtime        Runtime
	graph          deps.Graph
	targets        bracket.Targets
	commits        commits.Commits
	updater        bracket.Updater
	finishRemovals func(ctx context.Context) error

	mu       sync.Mutex
	waysBack map[domain.Namespace]wayBack
}

func New(
	arrow Arrow,
	runtime Runtime,
	graph deps.Graph,
	targets bracket.Targets,
	inFlight commits.Commits,
	updater bracket.Updater,
	finishRemovals func(ctx context.Context) error,
) Switcher {
	return &switcher{
		arrow: arrow, runtime: runtime, graph: graph, targets: targets, commits: inFlight,
		updater: updater, finishRemovals: finishRemovals, waysBack: map[domain.Namespace]wayBack{},
	}
}

func (s *switcher) Switch(
	ctx context.Context,
	ns domain.Namespace,
	selector string,
	vars map[string]string,
) (row domain.Namespace, updating bool, err error) {
	from, err := s.arrow.ResolveCatalogued(ctx, ns)
	if err != nil {
		return "", false, fmt.Errorf("switch: %w", err)
	}
	if s.targets.Pending(from) || s.commits.InFlight(from) || !s.commits.Begin(from) {
		return "", false, fmt.Errorf("switch: %s is settling: %w", from, apperrors.ErrStateViolation)
	}
	defer s.commits.Done(from)
	row, updating, err = s.change(ctx, from, selector, vars)
	if err != nil {
		return "", false, fmt.Errorf("switch %s: %w", from, err)
	}
	return row, updating, nil
}

func (s *switcher) change(
	ctx context.Context,
	from domain.Namespace,
	selector string,
	vars map[string]string,
) (row domain.Namespace, updating bool, err error) {
	release, err := s.targets.Open(ctx, from)
	if err != nil {
		return "", false, err
	}
	defer release()
	old, err := s.arrow.Get(ctx, from)
	if err != nil {
		return "", false, err
	}
	installed, err := s.admit(ctx, from)
	if err != nil {
		return "", false, err
	}
	next, err := s.arrow.ResolveRelease(ctx, from.WithRef(selector))
	if err != nil {
		return "", false, err
	}
	known, isResumed, err := s.admitName(ctx, old, next.Namespace)
	if err != nil {
		return "", false, err
	}
	if installed || isResumed {
		return next.Namespace, true, s.update(ctx, *old, next, known, vars)
	}
	if err := s.arrow.Add(ctx, next.Namespace); err != nil {
		return "", false, err
	}
	return next.Namespace, false, s.rename(context.WithoutCancel(ctx), from, next.Namespace, nil, known)
}

func (s *switcher) admit(
	ctx context.Context,
	from domain.Namespace,
) (installed bool, err error) {
	state, err := s.runtime.GetState(ctx, from)
	if err != nil {
		return false, err
	}
	if !isAtRest(state) && !isAbsent(state) {
		return false, apperrors.NewStateViolation("switch", string(state))
	}
	dependents, err := s.graph.GetDependents(ctx, from)
	if err != nil {
		return false, fmt.Errorf("name dependents: %w", err)
	}
	if len(dependents) > 0 {
		return false, apperrors.NewAffectedArrows(apperrors.ErrDependentsExist, dependents)
	}
	return isAtRest(state), nil
}

func isAtRest(
	state domain.ArrowState,
) bool {
	return state == domain.ArrowStateReady || state == domain.ArrowStateOutdated
}

func isAbsent(
	state domain.ArrowState,
) bool {
	return state == "" || state == domain.ArrowStateAbsent || state == domain.ArrowStateRemoved
}

func (s *switcher) admitName(
	ctx context.Context,
	old *domain.Arrow,
	to domain.Namespace,
) (known *domain.Arrow, isResumed bool, err error) {
	known, err = s.arrow.Get(ctx, to)
	if errors.Is(err, apperrors.ErrNotFound) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, err
	}
	state, err := s.runtime.GetState(ctx, to)
	if err != nil {
		return nil, false, err
	}
	isCopy := to != old.Namespace && !old.InstalledAt.IsZero() && known.InstalledAt.Equal(old.InstalledAt)
	if isCopy && (isAtRest(state) || isAbsent(state)) {
		return nil, isAtRest(state), nil
	}
	if to == old.Namespace || !isAbsent(state) {
		return nil, false, fmt.Errorf("%s: %w", to, apperrors.ErrAlreadyExists)
	}
	return known, false, s.arrow.AdmitWorkDirMove(ctx, old.Namespace, to)
}

func (s *switcher) update(
	ctx context.Context,
	old domain.Arrow,
	next *domain.Arrow,
	known *domain.Arrow,
	vars map[string]string,
) error {
	if _, isCovered := next.Targets[domain.CurrentOS()]; !isCovered {
		return fmt.Errorf("%s: %w", next.Namespace, apperrors.ErrPlatformNotSupported)
	}
	row := old
	row.Namespace, row.SelectorKind, row.Available = next.Namespace, next.SelectorKind, nil
	whole := context.WithoutCancel(ctx)
	if err := s.arrow.Save(whole, row); err != nil {
		return err
	}
	if err := s.rename(whole, old.Namespace, row.Namespace, nil, known); err != nil {
		return err
	}
	s.mu.Lock()
	s.waysBack[row.Namespace] = wayBack{old: old, known: known}
	s.mu.Unlock()
	target := domain.Available{Ref: next.Resolved.Ref, Commit: next.Resolved.Commit}
	err := s.updater.UpdateTo(ctx, row.Namespace, target, vars)
	if err != nil {
		s.Ended(whole, row.Namespace, false)
	}
	return err
}

func (s *switcher) rename(
	ctx context.Context,
	from domain.Namespace,
	to domain.Namespace,
	left *domain.Arrow,
	known *domain.Arrow,
) error {
	if err := s.arrow.MoveWorkDir(ctx, from, to); err != nil {
		return errors.Join(err, s.putBack(ctx, to, known))
	}
	if err := s.inherit(ctx, from, to); err != nil {
		return err
	}
	if err := s.runtime.Forget(ctx, from); err != nil {
		return err
	}
	return s.putBack(ctx, from, left)
}

func (s *switcher) putBack(
	ctx context.Context,
	ns domain.Namespace,
	row *domain.Arrow,
) error {
	if row == nil {
		return s.arrow.Remove(ctx, ns)
	}
	return s.arrow.Save(ctx, *row)
}

func (s *switcher) inherit(
	ctx context.Context,
	from domain.Namespace,
	to domain.Namespace,
) error {
	rt, err := s.runtime.GetRuntime(ctx, from)
	if err != nil || rt == nil || !isAtRest(rt.State) {
		return err
	}
	row, err := s.arrow.Get(ctx, from)
	if err != nil {
		return err
	}
	if err := s.finishRemovals(ctx); err != nil {
		slog.WarnContext(ctx, "switch: finish what removed arrows left", "ns", to, "err", err)
	}
	next := *rt
	next.Ref = to
	if rt.LastReturn != nil {
		lastRun := *rt.LastReturn
		lastRun.Variables = maps.Clone(lastRun.Variables)
		for _, port := range row.Netbridge {
			delete(lastRun.Variables, port.Name)
		}
		next.LastReturn = &lastRun
	}
	return s.runtime.Inherit(ctx, next)
}

func (s *switcher) Ended(
	ctx context.Context,
	ns domain.Namespace,
	succeeded bool,
) (isSwitchedBack bool) {
	state, err := s.runtime.GetState(ctx, ns)
	if err == nil && state == domain.ArrowStateUpdating {
		return false
	}
	s.mu.Lock()
	way, isKnown := s.waysBack[ns]
	delete(s.waysBack, ns)
	s.mu.Unlock()
	if !isKnown || succeeded {
		return false
	}
	if err == nil && isAtRest(state) {
		err = s.goBack(ctx, ns, way)
	}
	if err != nil {
		slog.ErrorContext(ctx, "switch: the old version keeps the new name", "ns", ns, "old", way.old.Namespace, "err", err)
	}
	return err == nil && isAtRest(state)
}

func (s *switcher) goBack(
	ctx context.Context,
	ns domain.Namespace,
	way wayBack,
) error {
	old := way.old.Namespace
	added, _, err := s.admitName(ctx, &domain.Arrow{Namespace: ns}, old)
	if err != nil {
		return err
	}
	if err := s.arrow.Save(ctx, way.old); err != nil {
		return err
	}
	if err := s.rename(ctx, ns, old, way.known, added); err != nil {
		return err
	}
	return s.runtime.ReconcileVersionBadge(ctx, old)
}
