package lifecycle

import (
	"context"
	"errors"
	"fmt"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	"github.com/rabbytesoftware/quiver.core/internal/app/models/manifest"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/answer"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/hold"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/domain/downloadjob"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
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
	version, err := s.admit(ctx, asked)
	if err != nil {
		return downloadjob.Job{}, false, fmt.Errorf("switch: %w", err)
	}
	return s.follow(ctx, version.Arrow.Namespace, vars)
}

func (s *ownSwitcher) admit(
	ctx context.Context,
	asked downloadjob.Job,
) (manifest.Fetched, error) {
	current, isWaiting, err := s.queue.Find(ctx, asked.Namespace)
	if err != nil {
		return manifest.Fetched{}, err
	}
	if isWaiting {
		return manifest.Fetched{}, apperrors.NewStateViolation("switch", answer.WaitingFor(current))
	}
	version, err := s.arrow.FetchVersion(ctx, asked.SwitchTo)
	if err != nil {
		return manifest.Fetched{}, err
	}
	if err := refuseVersion(asked.Namespace, *version.Arrow); err != nil {
		return manifest.Fetched{}, err
	}
	if err := s.refuseBusy(ctx, asked.Namespace); err != nil {
		return manifest.Fetched{}, err
	}
	return version, s.runtime.Prepare(ctx, domainRuntime.RunOrder{
		Namespace: asked.Namespace,
		Method:    domain.MethodUpdate,
		Variables: asked.Variables,
		Manifest:  version.Arrow,
		TargetRef: version.Release.Ref,
	})
}

func refuseVersion(
	row domain.Namespace,
	version domain.Arrow,
) error {
	if version.Namespace == row {
		return fmt.Errorf("%s: %w", row, apperrors.ErrAlreadyExists)
	}
	if version.SelectorKind.Family() != domain.SelectorChannel {
		return fmt.Errorf("%s: %w", version.Namespace.Ref(), apperrors.ErrChannelNotFound)
	}
	return nil
}

func (s *ownSwitcher) follow(
	ctx context.Context,
	row domain.Namespace,
	vars map[string]string,
) (job downloadjob.Job, queued bool, err error) {
	goBack, err := s.own.Follow(ctx, row.Ref())
	if err != nil {
		return downloadjob.Job{}, false, fmt.Errorf("switch: %w", err)
	}
	job, queued, err = s.Update(ctx, row, vars)
	if err != nil {
		return downloadjob.Job{}, false, errors.Join(fmt.Errorf("switch: %w", err), goBack(ctx))
	}
	job.Namespace = row
	return job, queued, nil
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
