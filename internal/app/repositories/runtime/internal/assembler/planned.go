package assembler

import (
	"context"
	"fmt"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
	"github.com/rabbytesoftware/quiver.core/internal/engine/surface"
	wizardPkg "github.com/rabbytesoftware/quiver.core/internal/engine/wizard"
)

func NewPlanned(
	inner Assembler,
	getArrow GetArrowFn,
	opens OpensFn,
	os domain.OS,
) Assembler {
	return plannedAssembler{Assembler: inner, getArrow: getArrow, opens: opens, os: os}
}

func SurfaceHooks(
	surfaces surface.Surface,
) (
	ready func(ctx context.Context, ns domain.Namespace, s domainRuntime.Surface) bool,
	closeSurface func(ns domain.Namespace),
) {
	if surfaces == nil {
		return nil, nil
	}
	ready = func(ctx context.Context, ns domain.Namespace, s domainRuntime.Surface) bool {
		return surfaces.Ready(ctx, surface.Spec{Mode: s.Mode, Namespace: ns, Dir: s.Dir}, s.Path)
	}
	return ready, surfaces.Cleanup
}

type plannedAssembler struct {
	Assembler
	getArrow GetArrowFn
	opens    OpensFn
	os       domain.OS
}

func (a plannedAssembler) Assemble(
	ctx context.Context,
	order domainRuntime.RunOrder,
) (domainRuntime.ResolvedExecution, error) {
	resolved, err := a.Assembler.Assemble(ctx, order)
	if err != nil {
		return resolved, err
	}
	return a.planned(ctx, order, resolved)
}

func (a plannedAssembler) Preview(
	ctx context.Context,
	order domainRuntime.RunOrder,
) (domainRuntime.ResolvedExecution, error) {
	resolved, err := a.Assembler.Preview(ctx, order)
	if err != nil {
		return resolved, err
	}
	return a.planned(ctx, order, resolved)
}

func (a plannedAssembler) planned(
	ctx context.Context,
	order domainRuntime.RunOrder,
	resolved domainRuntime.ResolvedExecution,
) (domainRuntime.ResolvedExecution, error) {
	arrow, err := a.getArrow.ManifestOf(ctx, order)
	if err != nil {
		return domainRuntime.ResolvedExecution{}, fmt.Errorf("plan: %w", err)
	}
	resolved.Opens = a.opens(*arrow, arrow.Targets[a.os], order.Method)
	resolved.Steps = wizardPkg.Plan(order.Method, arrow, a.os, resolved.Steps)
	return resolved, nil
}
