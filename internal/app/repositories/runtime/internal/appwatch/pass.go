package appwatch

import (
	"context"
	"errors"
	"io/fs"
	"log/slog"
	"slices"

	"github.com/google/uuid"

	"github.com/rabbytesoftware/quiver.core/internal/app/models"
	runtimecmds "github.com/rabbytesoftware/quiver.core/internal/app/repositories/runtime/internal/commands"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
	wizardPkg "github.com/rabbytesoftware/quiver.core/internal/engine/wizard"
)

type pass struct {
	watch    *appWatch
	resting  map[domain.Namespace]bool
	taken    map[domainRuntime.ProcessID]bool
	requests []wizardPkg.DetectRequest
}

func newPass(
	w *appWatch,
) *pass {
	return &pass{
		watch:   w,
		resting: make(map[domain.Namespace]bool),
		taken:   make(map[domainRuntime.ProcessID]bool),
	}
}

func (p *pass) collect(
	ctx context.Context,
	views []models.ArrowView,
) {
	for _, view := range views {
		p.versions(ctx, view)
	}
}

func (p *pass) versions(
	ctx context.Context,
	view models.ArrowView,
) {
	for _, version := range view.Versions {
		p.version(ctx, version)
	}
}

func (p *pass) version(
	ctx context.Context,
	version models.VersionView,
) {
	desktop := version.Metadata.Targets[p.watch.os].Expose.Desktop
	ns := version.Namespace
	if len(desktop) == 0 || p.watch.left[ns] > 0 {
		return
	}
	rt, err := p.watch.axRuntime.Get(ctx, ns.String())
	if err != nil {
		return
	}
	if !isInstalled(rt.State) {
		return
	}
	workDir, err := p.watch.folders.FindWorkDir(ctx, ns)
	if errors.Is(err, fs.ErrNotExist) {
		return
	}
	if err != nil {
		slog.WarnContext(ctx, "app watch: folder of the arrow", "ns", ns, "err", err)
		return
	}
	p.note(rt)
	p.requests = append(p.requests, wizardPkg.DetectRequest{Namespace: ns, WorkDir: workDir, Desktop: desktop})
}

func (p *pass) note(
	rt domainRuntime.ArrowRuntime,
) {
	if isResting(rt) {
		p.resting[rt.Ref] = true
		return
	}
	if rt.Process != nil {
		p.taken[rt.Process.ProcessID] = true
	}
}

func (p *pass) adopt(
	ctx context.Context,
) {
	if len(p.resting) == 0 {
		return
	}
	found, err := p.watch.detector.Detect(ctx, p.requests)
	if err != nil {
		slog.WarnContext(ctx, "app watch: list running programs", "err", err)
		return
	}
	for _, detection := range p.free(found) {
		p.one(ctx, detection)
	}
}

func (p *pass) free(
	found []wizardPkg.Detection,
) []wizardPkg.Detection {
	for _, detection := range found {
		p.taken[detection.Process.ProcessID] = p.taken[detection.Process.ProcessID] || !p.resting[detection.Namespace]
	}
	return slices.DeleteFunc(found, func(
		detection wizardPkg.Detection,
	) bool {
		return p.taken[detection.Process.ProcessID]
	})
}

func (p *pass) one(
	ctx context.Context,
	found wizardPkg.Detection,
) {
	if p.taken[found.Process.ProcessID] {
		return
	}
	p.taken[found.Process.ProcessID] = true
	_, err := p.watch.axRuntime.SendWait(ctx, runtimecmds.AdoptProcess{
		Namespace:   found.Namespace,
		ExecutionID: uuid.NewString(),
		Process:     found.Process,
	})
	if err != nil {
		slog.DebugContext(ctx, "app watch: the arrow moved on", "ns", found.Namespace, "pid", found.Process.PID, "err", err)
		return
	}
	slog.InfoContext(ctx, "app watch: following an app opened outside Quiver", "ns", found.Namespace, "pid", found.Process.PID)
}

func isInstalled(
	state domain.ArrowState,
) bool {
	missing := []domain.ArrowState{domain.ArrowStateAbsent, domain.ArrowStateInstalling, domain.ArrowStateRemoved}
	return !slices.Contains(missing, state)
}

func isResting(
	rt domainRuntime.ArrowRuntime,
) bool {
	isOutdated := rt.State == domain.ArrowStateOutdated && rt.PendingDepSync == nil
	return isOutdated || rt.State == domain.ArrowStateReady || rt.State == domain.ArrowStateDetached
}
