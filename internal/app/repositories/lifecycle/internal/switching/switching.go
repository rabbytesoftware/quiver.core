package switching

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"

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
	TakeOver(
		ctx context.Context,
		from domain.Namespace,
		row *domain.Arrow,
		lastRun *domainRuntime.Return,
	) error
}

type Graph interface {
	deps.Graph
	ParentOf(
		ctx context.Context,
		extension domain.Namespace,
	) (parent domain.Namespace, isPlaced bool, err error)
	PlaceExtension(
		ctx context.Context,
		extension domain.Namespace,
		parent domain.Namespace,
	) error
}

type Switcher interface {
	Switch(
		ctx context.Context,
		ns domain.Namespace,
		selector string,
		vars map[string]string,
	) (row domain.Namespace, updating bool, err error)
}

type switcher struct {
	arrow   Arrow
	runtime Runtime
	graph   Graph
	targets bracket.Targets
	commits commits.Commits
	updater bracket.Updater
}

func New(
	arrow Arrow,
	runtime Runtime,
	graph Graph,
	targets bracket.Targets,
	inFlight commits.Commits,
	updater bracket.Updater,
) Switcher {
	return &switcher{arrow: arrow, runtime: runtime, graph: graph, targets: targets, commits: inFlight, updater: updater}
}

func (s *switcher) Switch(
	ctx context.Context,
	ns domain.Namespace,
	selector string,
	vars map[string]string,
) (row domain.Namespace, updating bool, err error) {
	from, err := s.arrow.ResolveCatalogued(ctx, ns)
	if err != nil {
		return ns, false, fmt.Errorf("switch: %w", err)
	}
	if s.targets.Pending(from) || s.commits.InFlight(from) || !s.commits.Begin(from) {
		return from, false, fmt.Errorf("switch: %s is settling: %w", from, apperrors.ErrStateViolation)
	}
	defer s.commits.Done(from)
	next, installed, err := s.follow(ctx, from, selector)
	if err != nil {
		return from, false, fmt.Errorf("switch %s: %w", from, err)
	}
	if !installed {
		return next.Namespace, false, nil
	}
	if err := s.updater.UpdateTo(ctx, next.Namespace, *targetOf(next), vars); err != nil {
		return next.Namespace, false, fmt.Errorf("switch %s: %w", from, err)
	}
	return next.Namespace, true, nil
}

func targetOf(
	next *domain.Arrow,
) *domain.Available {
	return &domain.Available{Ref: next.Resolved.Ref, Commit: next.Resolved.Commit}
}

func (s *switcher) follow(
	ctx context.Context,
	from domain.Namespace,
	selector string,
) (next *domain.Arrow, installed bool, err error) {
	release, err := s.targets.Open(ctx, from)
	if err != nil {
		return nil, false, err
	}
	defer release()
	old, err := s.arrow.Get(ctx, from)
	if err != nil {
		return nil, false, err
	}
	state, err := s.runtime.GetState(ctx, from)
	if err != nil {
		return nil, false, err
	}
	installed = isAtRest(state)
	if !installed && !state.IsGone() {
		return nil, false, apperrors.NewStateViolation("switch", string(state))
	}
	to := from.WithRef(selector)
	if err := s.admitLeaving(ctx, from, to); err != nil {
		return nil, false, err
	}
	next, err = s.arrow.ResolveRelease(ctx, to)
	if err != nil {
		return nil, false, err
	}
	if _, isCovered := next.Targets[domain.CurrentOS()]; installed && !isCovered {
		return nil, false, fmt.Errorf("%s: %w", next.Namespace, apperrors.ErrPlatformNotSupported)
	}
	isBehind := old.Resolved.Ref != next.Resolved.Ref || old.Resolved.Commit != next.Resolved.Commit
	if next.Namespace == from && installed && isBehind {
		return next, true, nil
	}
	if err := s.admitName(ctx, old, next.Namespace); err != nil {
		return nil, false, err
	}
	return next, installed, s.rename(context.WithoutCancel(ctx), *old, next, installed)
}

func isAtRest(
	state domain.ArrowState,
) bool {
	return state == domain.ArrowStateReady || state == domain.ArrowStateOutdated
}

func (s *switcher) admitLeaving(
	ctx context.Context,
	from domain.Namespace,
	to domain.Namespace,
) error {
	if from == to {
		return nil
	}
	dependents, err := s.graph.GetDependents(ctx, from)
	if err != nil {
		return fmt.Errorf("name dependents: %w", err)
	}
	extensions, err := s.graph.ExtensionsOf(ctx, from)
	if err != nil {
		return err
	}
	others := slices.DeleteFunc(dependents, func(ns domain.Namespace) bool { return slices.Contains(extensions, ns) })
	if len(others) > 0 {
		return apperrors.NewAffectedArrows(apperrors.ErrDependentsExist, others)
	}
	return s.admitExtensions(ctx, extensions)
}

func (s *switcher) admitExtensions(
	ctx context.Context,
	extensions []domain.Namespace,
) error {
	var busy []domain.Namespace
	for _, extension := range extensions {
		state, err := s.runtime.GetState(ctx, extension)
		if err != nil {
			return fmt.Errorf("get state of %s: %w", extension, err)
		}
		if !isAtRest(state) && !state.IsGone() {
			busy = append(busy, extension)
		}
	}
	if len(busy) > 0 {
		return apperrors.NewAffectedArrows(apperrors.ErrStateViolation, busy)
	}
	return nil
}

func (s *switcher) admitName(
	ctx context.Context,
	old *domain.Arrow,
	to domain.Namespace,
) error {
	known, err := s.arrow.Get(ctx, to)
	if errors.Is(err, apperrors.ErrNotFound) {
		return nil
	}
	if err != nil {
		return err
	}
	state, err := s.runtime.GetState(ctx, to)
	isCopy := isAtRest(state) && !old.InstalledAt.IsZero() && known.InstalledAt.Equal(old.InstalledAt)
	if err == nil && (to == old.Namespace || !state.IsGone() && !isCopy) {
		err = fmt.Errorf("%s: %w", to, apperrors.ErrAlreadyExists)
	}
	return err
}

func (s *switcher) rename(
	ctx context.Context,
	old domain.Arrow,
	next *domain.Arrow,
	installed bool,
) (err error) {
	from, to := old.Namespace, next.Namespace
	if err := s.arrow.MoveWorkDir(ctx, from, to); err != nil {
		return err
	}
	row := old
	row.Namespace, row.SelectorKind, row.Available = to, next.SelectorKind, targetOf(next)
	if installed {
		err = s.arrow.Save(ctx, row)
	} else {
		err = s.arrow.Add(ctx, to)
	}
	if err != nil {
		return errors.Join(err, s.arrow.MoveWorkDir(ctx, to, from))
	}
	if installed {
		err = s.moveInstallation(ctx, old, &row)
	}
	if err != nil {
		return err
	}
	if err := s.runtime.Forget(ctx, from); err != nil {
		return err
	}
	return s.arrow.Remove(ctx, from)
}

func (s *switcher) moveInstallation(
	ctx context.Context,
	old domain.Arrow,
	row *domain.Arrow,
) error {
	if err := s.takeOver(ctx, old, row); err != nil {
		return err
	}
	return s.moveExtensions(ctx, old.Namespace, row.Namespace)
}

func (s *switcher) moveExtensions(
	ctx context.Context,
	from domain.Namespace,
	to domain.Namespace,
) error {
	extensions, err := s.graph.ExtensionsOf(ctx, from)
	if err != nil {
		return err
	}
	for _, extension := range extensions {
		if err := s.graph.PlaceExtension(ctx, extension, to); err != nil {
			return fmt.Errorf("move extension %s: %w", extension, err)
		}
	}
	parent, isPlaced, err := s.graph.ParentOf(ctx, from)
	if err != nil || !isPlaced {
		return err
	}
	return s.graph.PlaceExtension(ctx, to, parent)
}

func (s *switcher) takeOver(
	ctx context.Context,
	old domain.Arrow,
	row *domain.Arrow,
) error {
	state, err := s.runtime.GetState(ctx, row.Namespace)
	if err != nil || isAtRest(state) {
		return err
	}
	rt, err := s.runtime.GetRuntime(ctx, old.Namespace)
	if err != nil {
		return err
	}
	if rt.LastReturn == nil {
		return s.runtime.TakeOver(ctx, old.Namespace, row, nil)
	}
	lastRun := *rt.LastReturn
	lastRun.Variables = maps.Clone(lastRun.Variables)
	for _, port := range old.Netbridge {
		delete(lastRun.Variables, port.Name)
	}
	return s.runtime.TakeOver(ctx, old.Namespace, row, &lastRun)
}
