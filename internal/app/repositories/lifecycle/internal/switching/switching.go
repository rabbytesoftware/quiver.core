package switching

import (
	"context"
	"errors"
	"fmt"
	"time"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/bracket"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/commits"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/deps"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/switching/internal/exchange"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

const switchTimeout = time.Hour

type Arrow interface {
	deps.Arrow
	Add(
		ctx context.Context,
		ns domain.Namespace,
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
	deps.Runtime
}

type Switcher interface {
	Switch(
		ctx context.Context,
		ns domain.Namespace,
		selector string,
		vars map[string]string,
	) (row domain.Namespace, installing bool, err error)
}

type switcher struct {
	arrow   Arrow
	runtime Runtime
	graph   deps.Graph
	targets bracket.Targets
	commits commits.Commits
	deps    deps.Deps
}

func New(
	arrow Arrow,
	runtime Runtime,
	graph deps.Graph,
	targets bracket.Targets,
	inFlight commits.Commits,
	verbs deps.Deps,
) Switcher {
	return &switcher{arrow: arrow, runtime: runtime, graph: graph, targets: targets, commits: inFlight, deps: verbs}
}

func (s *switcher) Switch(
	ctx context.Context,
	ns domain.Namespace,
	selector string,
	vars map[string]string,
) (row domain.Namespace, installing bool, err error) {
	from, err := s.arrow.ResolveCatalogued(ctx, ns)
	if err != nil {
		return "", false, fmt.Errorf("switch: %w", err)
	}
	if s.targets.Pending(from) || s.commits.InFlight(from) || !s.commits.Begin(from) {
		return "", false, fmt.Errorf("switch: %s is settling: %w", from, apperrors.ErrStateViolation)
	}
	defer s.commits.Done(from)
	lasting, cancel := s.commits.Bound(context.WithoutCancel(ctx), switchTimeout)
	defer cancel()

	release, err := s.targets.Open(ctx, from)
	if err != nil {
		return "", false, fmt.Errorf("switch: %w", err)
	}
	old, next, installed, added, err := s.register(ctx, from, from.WithRef(selector))
	if err != nil {
		release()
		return "", false, fmt.Errorf("switch %s: %w", from, err)
	}
	row = next.Namespace
	arrived := s.targets.Put(row, domain.Available{Ref: next.Resolved.Ref, Commit: next.Resolved.Commit})
	defer arrived()
	lastRun, err := s.leave(lasting, from, next, installed, added)
	release()
	if err == nil && installed {
		installing, err = s.deps.Install(lasting, row, exchange.Answers(old, next, lastRun, vars))
	}
	if err != nil {
		return "", false, fmt.Errorf("switch %s: %w", from, err)
	}
	return row, installing, nil
}

func (s *switcher) register(
	ctx context.Context,
	from domain.Namespace,
	to domain.Namespace,
) (old, next *domain.Arrow, installed, added bool, err error) {
	if old, err = s.arrow.Get(ctx, from); err != nil {
		return nil, nil, false, false, err
	}
	if installed, err = s.admit(ctx, from); err != nil {
		return nil, nil, false, false, err
	}
	if added, err = s.admitName(ctx, from, to); err != nil {
		return nil, nil, false, false, err
	}
	if err = s.arrow.Add(ctx, to); err != nil {
		return nil, nil, false, false, err
	}
	next, err = s.arrow.Get(ctx, to)
	return old, next, installed, added, err
}

func (s *switcher) admit(
	ctx context.Context,
	from domain.Namespace,
) (installed bool, err error) {
	state, err := s.runtime.GetState(ctx, from)
	if err != nil {
		return false, err
	}
	installed = state == domain.ArrowStateReady || state == domain.ArrowStateOutdated
	if !installed && !isAbsent(state) {
		return false, apperrors.NewStateViolation("switch", string(state))
	}
	dependents, err := s.graph.GetDependents(ctx, from)
	if err != nil {
		return false, fmt.Errorf("name dependents: %w", err)
	}
	if len(dependents) > 0 {
		return false, apperrors.NewAffectedArrows(apperrors.ErrDependentsExist, dependents)
	}
	return installed, nil
}

func (s *switcher) admitName(
	ctx context.Context,
	from domain.Namespace,
	to domain.Namespace,
) (isNew bool, err error) {
	known, err := s.arrow.ResolveCatalogued(ctx, to)
	if errors.Is(err, apperrors.ErrNotFound) {
		return true, nil
	}
	if err != nil {
		return false, err
	}
	state, err := s.runtime.GetState(ctx, known)
	if err != nil {
		return false, err
	}
	if known == from || !isAbsent(state) {
		return false, fmt.Errorf("%s: %w", known, apperrors.ErrAlreadyExists)
	}
	return false, s.arrow.AdmitWorkDirMove(ctx, from, known)
}

func isAbsent(
	state domain.ArrowState,
) bool {
	return state == "" || state == domain.ArrowStateAbsent || state == domain.ArrowStateRemoved
}

func (s *switcher) leave(
	ctx context.Context,
	from domain.Namespace,
	next *domain.Arrow,
	installed bool,
	added bool,
) (lastRun map[string]string, err error) {
	if installed {
		lastRun, err = s.uninstall(ctx, from, next)
	}
	if err != nil && added {
		err = errors.Join(err, s.arrow.Remove(context.WithoutCancel(ctx), next.Namespace))
	}
	if err != nil {
		return nil, err
	}
	if err := s.runtime.Forget(ctx, from); err != nil {
		return nil, err
	}
	if err := s.arrow.MoveWorkDir(ctx, from, next.Namespace); err != nil {
		return nil, err
	}
	return lastRun, s.arrow.Remove(ctx, from)
}

func (s *switcher) uninstall(
	ctx context.Context,
	from domain.Namespace,
	next *domain.Arrow,
) (lastRun map[string]string, err error) {
	target, isCovered := next.Targets[domain.CurrentOS()]
	if !isCovered {
		return nil, fmt.Errorf("%s: %w", next.Namespace, apperrors.ErrPlatformNotSupported)
	}
	if len(target.Lifecycle.Install) > 0 {
		err = s.runtime.Forget(ctx, next.Namespace)
	}
	if err != nil {
		return nil, err
	}
	ended, stopListening, err := s.runtime.ListenEnded(ctx, from)
	if err != nil {
		return nil, fmt.Errorf("listen: %w", err)
	}
	defer stopListening()
	if err := s.deps.Uninstall(ctx, from, nil); err != nil {
		return nil, err
	}
	select {
	case run := <-ended:
		if run.State != domain.ArrowStateAbsent {
			return nil, fmt.Errorf("the uninstall of %s did not end well: %w", from, apperrors.ErrStateViolation)
		}
		return run.LastReturn.Variables, nil
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}
