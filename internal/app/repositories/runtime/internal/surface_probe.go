package runtimeinternal

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"github.com/char2cs/asynx"
	asynxModels "github.com/char2cs/asynx/models"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	runtimecmds "github.com/rabbytesoftware/quiver.core/internal/app/repositories/runtime/internal/commands"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

const (
	surfaceProbeInterval    = 250 * time.Millisecond
	surfaceProbeMaxInterval = 2 * time.Second
)

type surfaceProbe struct {
	axRuntime   asynx.Asynx[domainRuntime.ArrowRuntime]
	ns          domain.Namespace
	executionID string
	surface     domainRuntime.Surface
	isReady     func(
		ctx context.Context,
		ns domain.Namespace,
		s domainRuntime.Surface,
	) bool
	pause func(
		ctx context.Context,
		length time.Duration,
	) bool
}

func (p *surfaceProbe) run(
	ctx context.Context,
) {
	wait := surfaceProbeInterval
	for p.isOpen(ctx) {
		if p.recordIfReady(ctx) || !p.pause(ctx, wait) {
			return
		}
		wait = min(wait*2, surfaceProbeMaxInterval)
	}
	slog.DebugContext(ctx, "runtime: surface probe stopped, surface gone", "ns", p.ns)
}

func (p *surfaceProbe) recordIfReady(
	ctx context.Context,
) bool {
	if !p.isReady(ctx, p.ns, p.surface) {
		return false
	}
	p.recordReady(ctx)
	return true
}

func (p *surfaceProbe) isOpen(
	ctx context.Context,
) bool {
	rt, err := p.axRuntime.Get(ctx, p.ns.String())
	if err != nil {
		return false
	}
	run := rt.Run(p.executionID)
	if run == nil || run.Surface == nil {
		return false
	}
	open := *run.Surface
	open.Ready = p.surface.Ready
	return open == p.surface
}

func (p *surfaceProbe) recordReady(
	ctx context.Context,
) {
	ready := p.surface
	ready.Ready = true
	err := SendRetryingConflicts(ctx, p.axRuntime, runtimecmds.SetSurface{
		Namespace:   p.ns,
		ExecutionID: p.executionID,
		Surface:     ready,
	})
	switch {
	case err == nil:
	case errors.Is(err, asynxModels.ErrValidation), errors.Is(err, asynxModels.ErrShuttingDown), ctx.Err() != nil:
		slog.DebugContext(ctx, "runtime: surface ready dropped, execution gone", "ns", p.ns, "err", err)
	default:
		slog.ErrorContext(ctx, "runtime: recording surface ready failed", "ns", p.ns, "err", err)
	}
}

// sendSurface reports whether the aggregate has moved on to another execution.
func sendSurface(
	ctx context.Context,
	axRuntime asynx.Asynx[domainRuntime.ArrowRuntime],
	ns domain.Namespace,
	executionID string,
	s domainRuntime.Surface,
) bool {
	err := SendRetryingConflicts(ctx, axRuntime, runtimecmds.SetSurface{
		Namespace:   ns,
		ExecutionID: executionID,
		Surface:     s,
	})
	if err == nil {
		return false
	}
	if errors.Is(err, apperrors.ErrExecutionSuperseded) {
		slog.DebugContext(ctx, "runtime: surface dropped, execution superseded", "ns", ns)
		return true
	}
	if isRefusedByAGoneRow(ctx, axRuntime, ns, err) {
		slog.DebugContext(ctx, "runtime: surface dropped, its row is gone", "ns", ns)
		return false
	}
	slog.ErrorContext(ctx, "runtime: sendSurface failed", "ns", ns, "err", err)
	return false
}

// closeSurface clears the surface of executionID and reports whether the
// aggregate has moved on to another execution, in which case the surface
// was never this drain's to clear nor its socket to release.
func closeSurface(
	ctx context.Context,
	hooks CatalogHooks,
	axRuntime asynx.Asynx[domainRuntime.ArrowRuntime],
	ns domain.Namespace,
	executionID string,
) bool {
	err := SendRetryingConflicts(ctx, axRuntime, runtimecmds.ClearSurface{
		Namespace:   ns,
		ExecutionID: executionID,
	})
	if errors.Is(err, apperrors.ErrExecutionSuperseded) {
		slog.DebugContext(ctx, "runtime: surface clear dropped, execution superseded", "ns", ns)
		return true
	}
	if err != nil && !isRefusedByAGoneRow(ctx, axRuntime, ns, err) {
		slog.ErrorContext(ctx, "runtime: clearing surface failed", "ns", ns, "err", err)
	}
	if hooks.CloseSurface != nil {
		hooks.CloseSurface(ns)
	}
	return false
}
