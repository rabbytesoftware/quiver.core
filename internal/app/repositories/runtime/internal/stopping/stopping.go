package stopping

import (
	"context"
	"fmt"
	"slices"
	"sync"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

type Stopping interface {
	Await(
		ctx context.Context,
		ns domain.Namespace,
	) error
	AwaitUninstall(
		ctx context.Context,
		ns domain.Namespace,
	) error
	Changed(
		ns domain.Namespace,
	)
}

type stopping struct {
	state   StateFn
	mu      sync.Mutex
	waiting map[domain.Namespace][]chan struct{}
}

func New(
	state StateFn,
) Stopping {
	return &stopping{state: state, waiting: make(map[domain.Namespace][]chan struct{})}
}

func (s *stopping) Await(
	ctx context.Context,
	ns domain.Namespace,
) error {
	if err := s.awaitEnd(ctx, ns, isStopping); err != nil {
		return fmt.Errorf("await the end of a stop: %w", err)
	}
	return nil
}

func (s *stopping) AwaitUninstall(
	ctx context.Context,
	ns domain.Namespace,
) error {
	if err := s.awaitEnd(ctx, ns, isUninstalling); err != nil {
		return fmt.Errorf("await the end of an uninstall: %w", err)
	}
	return nil
}

func (s *stopping) awaitEnd(
	ctx context.Context,
	ns domain.Namespace,
	isGoingOn func(state domain.ArrowState) bool,
) error {
	changed := s.listen(ns)
	defer s.leave(ns, changed)
	for {
		state, err := s.state(ctx, ns)
		if err != nil {
			return err
		}
		if !isGoingOn(state) {
			return nil
		}
		err = nextChange(ctx, changed)
		if err != nil {
			return err
		}
	}
}

func nextChange(
	ctx context.Context,
	changed <-chan struct{},
) error {
	select {
	case <-changed:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (s *stopping) listen(
	ns domain.Namespace,
) chan struct{} {
	s.mu.Lock()
	defer s.mu.Unlock()
	changed := make(chan struct{}, 1)
	s.waiting[ns] = append(s.waiting[ns], changed)
	return changed
}

func (s *stopping) leave(
	ns domain.Namespace,
	changed chan struct{},
) {
	s.mu.Lock()
	defer s.mu.Unlock()
	others := slices.DeleteFunc(s.waiting[ns], func(other chan struct{}) bool { return other == changed })
	if len(others) == 0 {
		delete(s.waiting, ns)
		return
	}
	s.waiting[ns] = others
}

func (s *stopping) Changed(
	ns domain.Namespace,
) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, changed := range s.waiting[ns] {
		tell(changed)
	}
}

func tell(
	changed chan struct{},
) {
	select {
	case changed <- struct{}{}:
	default:
	}
}

func isStopping(
	state domain.ArrowState,
) bool {
	return state == domain.ArrowStateStopping || state == domain.ArrowStateDraining
}

func isUninstalling(
	state domain.ArrowState,
) bool {
	return state == domain.ArrowStateUninstalling
}
