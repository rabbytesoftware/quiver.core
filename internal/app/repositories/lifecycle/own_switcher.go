package lifecycle

import (
	"context"
	"fmt"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/hold"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/domain/downloadjob"
)

type ownSwitcher struct {
	*switcher

	own     OwnRow
	runtime Runtime
	names   hold.Hold
}

func (s *ownSwitcher) Switch(
	ctx context.Context,
	ns domain.Namespace,
	selector string,
	vars map[string]string,
) (job downloadjob.Job, queued bool, err error) {
	if !s.own.IsOwn(ns) {
		return s.switcher.Switch(ctx, ns, selector, vars)
	}
	asked, err := s.asked(ctx, ns, selector, vars)
	if err != nil {
		return downloadjob.Job{}, false, fmt.Errorf("switch: %w", err)
	}
	letGo, err := s.names.Take(ctx, asked.Namespace)
	if err != nil {
		return downloadjob.Job{}, false, fmt.Errorf("switch: %w", err)
	}
	defer letGo()
	current, isWaiting, err := s.queue.Find(ctx, asked.Namespace)
	if err != nil {
		return downloadjob.Job{}, false, fmt.Errorf("switch: %w", err)
	}
	if isWaiting {
		return answerOwn(current, asked)
	}
	row, err := s.follow(ctx, asked)
	if err != nil {
		return downloadjob.Job{}, false, fmt.Errorf("switch: %w", err)
	}
	return s.Update(ctx, row, vars)
}

func answerOwn(
	current downloadjob.Job,
	asked downloadjob.Job,
) (job downloadjob.Job, queued bool, err error) {
	if asked.SwitchTo != asked.Namespace {
		return downloadjob.Job{}, false, apperrors.NewStateViolation("switch", waitingFor(current))
	}
	return current, true, nil
}

func (s *ownSwitcher) follow(
	ctx context.Context,
	asked downloadjob.Job,
) (row domain.Namespace, err error) {
	version, err := s.arrow.FetchVersion(ctx, asked.SwitchTo)
	if err != nil {
		return "", err
	}
	row = version.Arrow.Namespace
	if row == asked.Namespace {
		return "", fmt.Errorf("%s: %w", row, apperrors.ErrAlreadyExists)
	}
	if version.Arrow.SelectorKind.Family() != domain.SelectorChannel {
		return "", fmt.Errorf("%s: %w", row.Ref(), apperrors.ErrChannelNotFound)
	}
	if err := s.refuseBusy(ctx, asked.Namespace); err != nil {
		return "", err
	}
	return row, s.own.Follow(ctx, row.Ref())
}

func (s *ownSwitcher) refuseBusy(
	ctx context.Context,
	ns domain.Namespace,
) error {
	state, err := s.runtime.GetState(ctx, ns)
	if err != nil {
		return fmt.Errorf("get state of %s: %w", ns, err)
	}
	if state.IsActive() {
		return apperrors.NewStateViolation("switch", string(state))
	}
	return nil
}
