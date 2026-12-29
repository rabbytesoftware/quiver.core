package library

import (
	"context"
	"log/slog"
	"slices"

	"github.com/char2cs/asynx"
	"github.com/google/uuid"

	"github.com/rabbytesoftware/quiver.core/internal/app/models"
	runtimecmds "github.com/rabbytesoftware/quiver.core/internal/app/repositories/runtime/internal/commands"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
	"github.com/rabbytesoftware/quiver.core/internal/engine/vault"
	wizardPkg "github.com/rabbytesoftware/quiver.core/internal/engine/wizard"
)

type library struct {
	axRuntime asynx.Asynx[domainRuntime.ArrowRuntime]
	arrows    func(ctx context.Context) ([]models.ArrowView, error)
	vault     vault.Vault
	os        domain.OS
}

func New(
	axRuntime asynx.Asynx[domainRuntime.ArrowRuntime],
	arrows func(ctx context.Context) ([]models.ArrowView, error),
	workDirs vault.Vault,
	os domain.OS,
) wizardPkg.Library {
	return &library{axRuntime: axRuntime, arrows: arrows, vault: workDirs, os: os}
}

func (l *library) WorkDirs(
	ctx context.Context,
) map[domain.Namespace]string {
	views, err := l.arrows(ctx)
	if err != nil {
		slog.WarnContext(ctx, "runtime: list arrows to look for open apps", "err", err)
		return nil
	}

	workDirs := make(map[domain.Namespace]string)
	for _, view := range views {
		for _, version := range view.Versions {
			if !l.canBeOpened(ctx, version) {
				continue
			}
			if workDir, err := l.vault.WorkDir(ctx, version.Namespace); err == nil {
				workDirs[version.Namespace] = workDir
			}
		}
	}
	return workDirs
}

func (l *library) canBeOpened(
	ctx context.Context,
	version models.VersionView,
) bool {
	target := version.Metadata.Targets[l.os]
	if len(target.Expose.Desktop) == 0 || slices.ContainsFunc(target.Lifecycle.Execute, runtimecmds.HasSurface) {
		return false
	}
	row, err := l.axRuntime.Get(ctx, version.Namespace.String())
	return err == nil && row.State != domain.ArrowStateAbsent && row.State != domain.ArrowStateRemoved
}

func (l *library) RecordOpened(
	ctx context.Context,
	ns domain.Namespace,
	workDir string,
	program wizardPkg.Program,
) {
	row, err := l.axRuntime.Get(ctx, ns.String())
	if err != nil {
		return
	}
	begin := runtimecmds.BeginExecution{
		Namespace:   ns,
		ExecutionID: uuid.NewString(),
		Method:      domain.MethodExecute,
		WorkDir:     workDir,
		PID:         program.PID,
		StartedAt:   program.StartedAt,
	}
	if row.LastReturn != nil {
		begin.Variables = row.LastReturn.Variables
	}
	if begin.Validate(&row) != nil {
		return
	}
	if _, err := l.axRuntime.Send(ctx, begin); err != nil {
		slog.InfoContext(ctx, "runtime: an open app isn't recorded", "ns", ns, "err", err)
	}
}
