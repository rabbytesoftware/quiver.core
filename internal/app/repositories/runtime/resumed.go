package runtime

import (
	"context"

	runtimecmds "github.com/rabbytesoftware/quiver.core/internal/app/repositories/runtime/internal/commands"
	"github.com/rabbytesoftware/quiver.core/internal/domain"

	runtimeinternal "github.com/rabbytesoftware/quiver.core/internal/app/repositories/runtime/internal"
)

type Resumed interface {
	ResumeRecovery(
		ctx context.Context,
	) error
	TakeNeeds(
		ctx context.Context,
		ns domain.Namespace,
	) error
}

func (s *runtimeRepository) ResumeRecovery(
	ctx context.Context,
) error {
	if s.recovery == nil {
		return nil
	}
	return s.recovery.Resume(ctx)
}

func (s *runtimeRepository) settle(
	ctx context.Context,
	ns domain.Namespace,
) error {
	if s.recovery == nil {
		return nil
	}
	return s.recovery.Settle(ctx, ns)
}

func (s *runtimeRepository) TakeNeeds(
	ctx context.Context,
	ns domain.Namespace,
) error {
	return runtimeinternal.SendRetryingConflicts(ctx, s.axRuntime, runtimecmds.TakeNeeds{Namespace: ns})
}
