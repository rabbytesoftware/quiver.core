package runtime

import (
	"context"
	"errors"
	"fmt"

	"github.com/char2cs/asynx"
	asynxModels "github.com/char2cs/asynx/models"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	runtimecmds "github.com/rabbytesoftware/quiver.core/internal/app/repositories/runtime/internal/commands"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

// MarkPreinstalled returns a function that lands ns's runtime aggregate at
// Ready without an install, for an arrow whose preinstalled lifecycle found it
// already present on this machine. It is idempotent: a namespace already Ready
// stays Ready, with whatever return history it had.
//
// It is a function over the aggregate rather than a method on Runtime because
// the arrow repository needs it before runtime.New can be called at all —
// runtime.New itself takes the arrow repository's MarkInstalled and friends, so
// the two cannot each be constructed first. Handing out a closure over
// axRuntime breaks that cycle in the same shape repositories/container.go's
// arrowGetter already breaks it in the other direction.
//
// The send is a SendWait. Its one caller is arrowService.Add, running on the
// caller's own goroutine rather than inside an asynx worker, so waiting here
// blocks nobody: the cross-instance circular wait documented on
// internal/app/container.go's newAsynx needs an arrow worker blocked on a
// runtime send, which this deliberately is not. Waiting is also the point —
// Add must not write the catalog row until the runtime already reads Ready.
func MarkPreinstalled(
	axRuntime asynx.Asynx[domainRuntime.ArrowRuntime],
) func(ctx context.Context, ns domain.Namespace) error {
	return func(ctx context.Context, ns domain.Namespace) error {
		_, err := axRuntime.SendWait(ctx, runtimecmds.RecordPreinstalled{Namespace: ns})
		if err == nil {
			return nil
		}
		if errors.Is(err, asynxModels.ErrValidation) || errors.Is(err, asynxModels.ErrPipelineFailed) {
			return fmt.Errorf("mark preinstalled %s: %w", ns, apperrors.ErrStateViolation)
		}

		return fmt.Errorf("mark preinstalled %s: %w", ns, err)
	}
}

// ForgetPreinstalled returns a function that clears ns's runtime aggregate
// entirely, for the one moment Add's preinstalled path needs it: a probe that
// finds nothing for a namespace that is not yet catalogued. Without this, a
// prior Add that reached MarkPreinstalled but died before its catalog row was
// ever written (a crash, a store error) leaves a Ready runtime behind that no
// later Add — including one whose own probe finds nothing — ever revisits,
// because nothing in this codebase reconciles a runtime against a catalog row
// that was never written. A negative probe on an uncatalogued namespace is the
// one place that orphan can still be observed, so it is the one place that
// clears it.
//
// It is built the same way MarkPreinstalled is, as a closure over axRuntime
// rather than a method on Runtime, for the same construction-order reason:
// the arrow repository needs this before runtime.New can be called at all.
// The existence check mirrors Runtime.Forget's own — Asynx's Forget on an
// aggregate that was never written is not something this path needs to ask
// for, and the common case (no prior attempt ever detected anything) hits
// exactly that branch.
func ForgetPreinstalled(
	axRuntime asynx.Asynx[domainRuntime.ArrowRuntime],
) func(ctx context.Context, ns domain.Namespace) error {
	return func(ctx context.Context, ns domain.Namespace) error {
		exists, err := axRuntime.Exists(ctx, ns.String())
		if err != nil {
			return fmt.Errorf("forget preinstalled %s: %w", ns, err)
		}
		if !exists {
			return nil
		}
		if err := axRuntime.Forget(ctx, ns.String()); err != nil {
			return fmt.Errorf("forget preinstalled %s: %w", ns, err)
		}
		return nil
	}
}
