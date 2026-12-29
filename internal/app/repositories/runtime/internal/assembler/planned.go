package assembler

import (
	"context"
	"fmt"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/domain/openport"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
	"github.com/rabbytesoftware/quiver.core/internal/engine/surface"
	wizardPkg "github.com/rabbytesoftware/quiver.core/internal/engine/wizard"
)

func NewPlanned(
	inner Assembler,
	getArrow GetArrowFn,
	opens openport.OpensFn,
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
	opens    openport.OpensFn
	os       domain.OS
}

func (a plannedAssembler) Assemble(
	ctx context.Context,
	ns domain.Namespace,
	method string,
	userVars map[string]string,
	opts ...AssembleOption,
) (ResolvedExecution, error) {
	resolved, err := a.Assembler.Assemble(ctx, ns, method, userVars, opts...)
	if err != nil {
		return resolved, err
	}
	arrow, err := a.getArrow(ctx, ns)
	if err != nil {
		return ResolvedExecution{}, fmt.Errorf("plan: %w", err)
	}
	resolved.Opens = a.opens(*arrow, arrow.Targets[a.os], method)
	resolved.Steps = wizardPkg.Plan(method, arrow, a.os, resolved.Steps)
	return resolved, nil
}
