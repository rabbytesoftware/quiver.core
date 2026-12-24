package runtimeinternal

import (
	"context"
	"log/slog"

	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/runtime/internal/savednumber"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
	wizardPkg "github.com/rabbytesoftware/quiver.core/internal/engine/wizard"
)

type processes interface {
	EndProcess(
		ctx context.Context,
		process domainRuntime.Process,
	) error
	IsTaken(
		pid int,
	) bool
	Recognise(
		ctx context.Context,
		request wizardPkg.RecogniseRequest,
	) (domainRuntime.Process, wizardPkg.Recognition)
	Successor(
		ctx context.Context,
		process domainRuntime.Process,
	) (domainRuntime.Process, bool)
	Living(
		process domainRuntime.Process,
	) *domainRuntime.Process
}

func (r *recoverer) whose(
	ctx context.Context,
	ns domain.Namespace,
	rt domainRuntime.ArrowRuntime,
	pid int,
) (domainRuntime.Process, wizardPkg.Recognition) {
	recorded, err := savednumber.SavedAt(ctx, r.axRuntime, ns, pid)
	if err != nil {
		slog.WarnContext(ctx, "crash recovery: when the number was saved isn't known", "ns", ns, "err", err)
		return domainRuntime.Process{}, wizardPkg.RecognitionStranger
	}
	return r.processes.Recognise(ctx, wizardPkg.RecogniseRequest{PID: pid, WorkDir: folderOf(rt), Before: recorded})
}

func folderOf(
	rt domainRuntime.ArrowRuntime,
) string {
	if rt.Execution != nil {
		return rt.Execution.WorkDir
	}
	if rt.Process == nil || len(rt.Process.Own) == 0 {
		return ""
	}
	return rt.Process.Own[0]
}
