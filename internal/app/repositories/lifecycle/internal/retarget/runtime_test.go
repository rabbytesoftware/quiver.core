package retarget

import (
	"context"
	"errors"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

func (w *world) LookForApps(
	context.Context,
) {
	_ = w.call("look for apps")
}

func (w *world) GetRuntime(
	_ context.Context,
	ns domain.Namespace,
) (*domainRuntime.ArrowRuntime, error) {
	return w.runtimes[ns], w.failing["runtime"]
}

func (w *world) Prepare(
	context.Context,
	domainRuntime.RunOrder,
) error {
	return w.failing["prepare"]
}

func (w *world) SettlePorts(
	context.Context,
	domain.Namespace,
) error {
	return w.failing["settle ports"]
}

func (w *world) BeginUpdate(
	_ context.Context,
	order domainRuntime.RunOrder,
) error {
	if err := w.call("run"); err != nil {
		return err
	}
	if w.outcome == domainRuntime.ExecutionOutcomeSuccess {
		w.runtimes[order.Namespace].PendingDepSync = pendingOrNone(domainRuntime.DepSyncInfo{KeptDeps: w.runtimes[order.Namespace].PendingDeps().All()})
	}
	w.runtimes[order.Namespace].LastJobReturn = &domainRuntime.Return{ExecutionID: "run", JobID: order.JobID, Outcome: w.outcome}
	return nil
}

func (w *world) RenameOutput(
	_ context.Context,
	from domain.Namespace,
	to domain.Namespace,
) error {
	if err := w.call("output"); err != nil {
		return err
	}
	handOver(w.outputs, from, to)
	return nil
}

func (w *world) Inherit(
	_ context.Context,
	from domain.Namespace,
	to domain.Namespace,
) error {
	if err := w.call("inherit"); err != nil {
		return err
	}
	left := w.runtimes[from]
	if left == nil {
		return nil
	}
	delete(w.runtimes, from)
	w.runtimes[to] = &domainRuntime.ArrowRuntime{Ref: to, State: domain.ArrowStateReady, LastReturn: left.LastReturn, LastJobReturn: left.LastJobReturn, PendingDepSync: left.PendingDepSync}
	return nil
}

func pendingOrNone(
	pending domainRuntime.DepSyncInfo,
) *domainRuntime.DepSyncInfo {
	if len(pending.All()) == 0 {
		return nil
	}
	return &pending
}

func (w *world) SettleDepSync(
	_ context.Context,
	ns domain.Namespace,
	pending domainRuntime.DepSyncInfo,
) error {
	if w.runtimes[ns] == nil {
		return nil
	}
	w.runtimes[ns].PendingDepSync = pendingOrNone(pending)
	return errors.Join(w.failing["settle"], w.failing["settle "+ns.Ref()])
}

func (w *world) ReconcileVersionBadge(
	_ context.Context,
	ns domain.Namespace,
) error {
	return w.call("badge " + ns.Ref())
}

func (w *world) EndRuns(
	context.Context,
	string,
) error {
	return w.call("end runs")
}

func (w *world) LeaveApps(
	_ context.Context,
	names ...domain.Namespace,
) (letBack func()) {
	_ = w.call("look for apps")
	w.left = names
	return func() { w.left = nil }
}

func (w *world) IsAtRest(
	_ context.Context,
	ns domain.Namespace,
) (bool, error) {
	rt := w.runtimes[ns]
	return rt == nil || rt.State != domain.ArrowStateRunning, w.failing["rest"]
}

func (w *world) RequireEnded(
	context.Context,
	domain.Namespace,
) error {
	return w.failing["ended"]
}

func (w *world) AwaitRest(
	_ context.Context,
	ns domain.Namespace,
) error {
	if err := w.call("await rest"); err != nil {
		return err
	}
	w.runtimes[ns].State = domain.ArrowStateReady
	return nil
}

func (w *world) GetState(
	_ context.Context,
	ns domain.Namespace,
) (domain.ArrowState, error) {
	if w.runtimes[ns] == nil {
		return domain.ArrowStateAbsent, w.failing["runtime"]
	}
	return w.runtimes[ns].State, w.failing["runtime"]
}
