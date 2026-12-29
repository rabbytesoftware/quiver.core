package runtime

import (
	"context"
	"fmt"

	asynxModels "github.com/char2cs/asynx/models"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

func (s *runtimeRepository) ListenEnded(
	_ context.Context,
	ns domain.Namespace,
) (<-chan domainRuntime.ArrowRuntime, func(), error) {
	gone := s.forgotten.Of(ns)
	events, unsub, err := s.axRuntime.Listen("runtime.ended."+ns.String(), 1)
	if err != nil {
		return nil, nil, err
	}
	ended := make(chan domainRuntime.ArrowRuntime, 1)
	go tellEnd(events, gone, ended)
	return ended, unsub, nil
}

func tellEnd(
	events <-chan asynxModels.Event[domainRuntime.ArrowRuntime],
	gone <-chan struct{},
	ended chan<- domainRuntime.ArrowRuntime,
) {
	select {
	case event, isOpen := <-events:
		if isOpen {
			ended <- event.Aggregate
		}
	case <-gone:
		ended <- domainRuntime.ArrowRuntime{}
	}
}

func (s *runtimeRepository) AwaitStopped(
	ctx context.Context,
	ns domain.Namespace,
) error {
	for {
		isOver, err := s.awaitEnd(ctx, ns)
		if err != nil || isOver {
			return err
		}
	}
}

func (s *runtimeRepository) awaitEnd(
	ctx context.Context,
	ns domain.Namespace,
) (isOver bool, err error) {
	ended, unsub, err := s.ListenEnded(ctx, ns)
	if err != nil {
		return false, fmt.Errorf("await the end of a stop: %w", err)
	}
	defer unsub()
	state, err := s.GetState(ctx, ns)
	if err != nil {
		return false, fmt.Errorf("await the end of a stop: %w", err)
	}
	if state != domain.ArrowStateStopping && state != domain.ArrowStateDraining {
		return true, nil
	}
	select {
	case <-ended:
		return false, nil
	case <-ctx.Done():
		return false, ctx.Err()
	}
}
