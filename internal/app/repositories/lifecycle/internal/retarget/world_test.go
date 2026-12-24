package retarget

import (
	"context"
	"slices"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	"github.com/rabbytesoftware/quiver.core/internal/app/models"
	"github.com/rabbytesoftware/quiver.core/internal/app/models/manifest"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/domain/downloadjob"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

const (
	stable  = domain.Namespace("github.com/user/app@stable")
	nightly = domain.Namespace("github.com/user/app@nightly")
	shop    = domain.Namespace("github.com/user/shop@stable")
	java    = domain.Namespace("github.com/user/java@v21")
	redis   = domain.Namespace("github.com/user/redis@v7")
	jobID   = "job-1"
)

type world struct {
	rows     map[domain.Namespace]*domain.Arrow
	runtimes map[domain.Namespace]*domainRuntime.ArrowRuntime
	folders  map[domain.Namespace]string
	ports    map[domain.Namespace]string
	outputs  map[domain.Namespace]string
	installs []domain.Namespace
	kept     map[domain.Namespace]manifest.Fetched
	names    *takenNames

	newest     manifest.Fetched
	needing    []domain.Namespace
	added      []domain.Namespace
	retired    []domain.Namespace
	cannotGo   []domain.Namespace
	needed     []domain.Namespace
	isSettling bool
	outcome    domainRuntime.ExecutionOutcome
	failing    map[string]error
	calls      []string
	onCall     func(
		name string,
	)
}

type takenNames struct {
	taken []domain.Namespace
	err   error
}

func (n *takenNames) Take(
	_ context.Context,
	names ...domain.Namespace,
) (letGo func(), err error) {
	if n.err != nil {
		return nil, n.err
	}
	n.taken = names
	return func() { n.taken = nil }, nil
}

func (n *takenNames) IsTaken(
	ns domain.Namespace,
) bool {
	return slices.Contains(n.taken, ns)
}

func (w *world) Add(
	names []domain.Namespace,
) (drop func()) {
	w.needed = names
	return func() { w.needed = nil }
}

func versionOf(
	ns domain.Namespace,
	commit string,
) manifest.Fetched {
	return manifest.Fetched{
		Arrow:    &domain.Arrow{Namespace: ns, SelectorKind: domain.SelectorPointerChannel},
		Raw:      []byte(ns.Ref() + " " + commit),
		Filename: "ARROW.md",
		Release:  domain.Available{Ref: ns.Ref(), Commit: commit},
	}
}

func newWorld() *world {
	return &world{
		rows:     map[domain.Namespace]*domain.Arrow{stable: {Namespace: stable, UserInstalled: true}},
		runtimes: map[domain.Namespace]*domainRuntime.ArrowRuntime{stable: {Ref: stable, State: domain.ArrowStateReady}},
		folders:  map[domain.Namespace]string{stable: "saves"},
		ports:    map[domain.Namespace]string{stable: "7777"},
		outputs:  map[domain.Namespace]string{stable: "it ran"},
		kept:     map[domain.Namespace]manifest.Fetched{},
		names:    &takenNames{},
		newest:   versionOf(nightly, "c9"),
		outcome:  domainRuntime.ExecutionOutcomeSuccess,
		failing:  map[string]error{},
	}
}

func (w *world) retarget() *retarget {
	return New(w, w, w, w, w, w, w, w.names, w, func(domain.Namespace) bool { return w.isSettling }).(*retarget)
}

func (w *world) call(
	name string,
) error {
	w.calls = append(w.calls, name)
	if w.onCall != nil {
		w.onCall(name)
	}
	return w.failing[name]
}

func (w *world) Get(
	_ context.Context,
	ns domain.Namespace,
) (*domain.Arrow, error) {
	if w.rows[ns] == nil {
		return nil, apperrors.ErrNotFound
	}
	return w.rows[ns], w.failing["get"]
}

func (w *world) Exists(
	_ context.Context,
	ns domain.Namespace,
) (bool, error) {
	return w.rows[ns] != nil, w.failing["exists"]
}

func (w *world) ListRows(
	context.Context,
) ([]domain.Namespace, error) {
	return []domain.Namespace{stable}, nil
}

func (w *world) FetchVersion(
	context.Context,
	domain.Namespace,
) (manifest.Fetched, error) {
	return w.newest, w.failing["fetch"]
}

func (w *world) Retarget(
	_ context.Context,
	from domain.Namespace,
	to domain.Namespace,
	release models.Release,
) error {
	if err := w.call("retarget"); err != nil {
		return err
	}
	if w.rows[to] != nil {
		return nil
	}
	next := *w.rows[from]
	next.Namespace = to
	next.SelectorKind = release.SelectorKind
	next.Resolved = domain.Resolved{Ref: release.Target.Ref, Commit: release.Target.Commit}
	w.rows[to] = &next
	return nil
}

func (w *world) Remove(
	_ context.Context,
	ns domain.Namespace,
) error {
	if err := w.call("remove"); err != nil {
		return err
	}
	if w.rows[ns] == nil {
		return apperrors.ErrNotFound
	}
	delete(w.rows, ns)
	delete(w.folders, ns)
	return nil
}

func (w *world) RecordUsage(
	_ context.Context,
	ns domain.Namespace,
) error {
	return w.call("measure " + ns.Ref())
}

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
	w.runtimes[order.Namespace].LastReturn = &domainRuntime.Return{ExecutionID: "run", JobID: order.JobID, Outcome: w.outcome}
	return nil
}

func (w *world) RunAwaited(
	ctx context.Context,
	order domainRuntime.RunOrder,
	begin func(
		ctx context.Context,
		order domainRuntime.RunOrder,
	) error,
) error {
	if err := begin(ctx, order); err != nil {
		return err
	}
	if w.outcome != domainRuntime.ExecutionOutcomeSuccess {
		return apperrors.ErrStepFailed
	}
	return nil
}

func handOver(
	things map[domain.Namespace]string,
	from domain.Namespace,
	to domain.Namespace,
) {
	thing, isThere := things[from]
	if !isThere {
		return
	}
	delete(things, from)
	things[to] = thing
}

func (w *world) Rehome(
	_ context.Context,
	from domain.Namespace,
	to domain.Namespace,
	_ func(
		ctx context.Context,
	) ([]domain.Namespace, error),
) error {
	if err := w.call("folder"); err != nil {
		return err
	}
	handOver(w.folders, from, to)
	return nil
}

func (w *world) Reassign(
	_ context.Context,
	from string,
	to string,
) error {
	if err := w.call("ports"); err != nil {
		return err
	}
	handOver(w.ports, domain.Namespace(from), domain.Namespace(to))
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
	w.runtimes[to] = &domainRuntime.ArrowRuntime{Ref: to, State: domain.ArrowStateReady, LastReturn: left.LastReturn}
	return nil
}

func (w *world) SettleDepSync(
	_ context.Context,
	ns domain.Namespace,
	pending domainRuntime.DepSyncInfo,
) error {
	w.runtimes[ns].PendingDepSync = &pending
	return w.failing["settle"]
}

func (w *world) ReconcileVersionBadge(
	_ context.Context,
	ns domain.Namespace,
) error {
	return w.call("badge " + ns.Ref())
}

func (w *world) VersionDependents(
	context.Context,
	domain.Namespace,
) ([]domain.Namespace, error) {
	return w.needing, w.failing["dependents"]
}

func (w *world) OrdersOf(
	_ context.Context,
	job downloadjob.Job,
	declared []domain.Namespace,
) ([]domainRuntime.RunOrder, error) {
	orders := make([]domainRuntime.RunOrder, len(declared))
	for i, ns := range declared {
		orders[i] = domainRuntime.RunOrder{Namespace: ns, JobID: job.ID}
	}
	return orders, w.failing["orders"]
}

func (w *world) InstallAdded(
	_ context.Context,
	_ downloadjob.Job,
	added []domain.Namespace,
) error {
	w.installs = append(w.installs, added...)
	return w.call("install added")
}

func (w *world) Compare(
	_ domainRuntime.DepSyncInfo,
	_ *domain.Arrow,
	_ *domain.Arrow,
) (added, retired []domain.Namespace, err error) {
	return w.added, w.retired, w.failing["compare"]
}

func (w *world) Retire(
	_ context.Context,
	owner domain.Namespace,
	names []domain.Namespace,
	_ []domain.Namespace,
) ([]domain.Namespace, error) {
	err := w.call("retire for " + owner.Ref())
	if err == nil {
		w.installs = slices.DeleteFunc(w.installs, func(ns domain.Namespace) bool {
			return slices.Contains(names, ns) && !slices.Contains(w.cannotGo, ns)
		})
	}
	return w.cannotGo, err
}

func (w *world) KeepTarget(
	ns domain.Namespace,
	target manifest.Fetched,
) error {
	w.kept[ns] = target
	return w.failing["keep"]
}

func (w *world) Target(
	ns domain.Namespace,
	release domain.Available,
) *manifest.Fetched {
	kept, isKept := w.kept[ns]
	if !isKept || kept.Release != release {
		return nil
	}
	return &kept
}

func switchJob() downloadjob.Job {
	return downloadjob.Job{
		ID: jobID, Namespace: stable, SwitchTo: nightly, Verb: downloadjob.VerbSwitch,
		Target: domain.Available{Ref: "nightly", Commit: "c9"},
	}
}

func (n *takenNames) areFree() bool {
	return len(n.taken) == 0
}
