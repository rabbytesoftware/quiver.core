package retarget

import (
	"context"
	"slices"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/domain/downloadjob"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

func (w *world) Compare(
	context.Context,
	domainRuntime.DepSyncInfo,
	*domain.Arrow,
	*domain.Arrow,
) (added, retired []domain.Namespace, err error) {
	return w.added, w.retired, w.failing["compare"]
}

func (w *world) MakeWay(
	_ context.Context,
	job downloadjob.Job,
	_ domain.Arrow,
	_ []domain.Namespace,
) error {
	w.marked = append(w.marked, job.Retired...)
	return w.call("make way")
}

func (w *world) Return(
	context.Context,
	domain.Arrow,
) error {
	return w.call("return")
}

func (w *world) GiveBack(
	_ context.Context,
	ns domain.Namespace,
	_ domain.Arrow,
	_ []domain.Namespace,
) error {
	w.unmark(w.retired)
	return w.call("give back to " + ns.Ref())
}

func (w *world) HoldLook() (release func()) {
	return func() {}
}

func (w *world) unmark(
	names []domain.Namespace,
) {
	w.marked = slices.DeleteFunc(w.marked, func(ns domain.Namespace) bool { return slices.Contains(names, ns) })
}

func (w *world) staying() []domain.Namespace {
	return slices.DeleteFunc(slices.Clone(w.installs), func(ns domain.Namespace) bool {
		return slices.Contains(w.marked, ns) && !w.isKept(ns)
	})
}

func (w *world) isKept(
	ns domain.Namespace,
) bool {
	for _, rt := range w.runtimes {
		if slices.Contains(rt.PendingDeps().KeptDeps, ns) {
			return true
		}
	}
	return false
}
