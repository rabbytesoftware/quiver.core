package bracket

import (
	"context"

	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/admission"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/deps"
<<<<<<< HEAD
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/entrance"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/hold"
=======
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/dropping"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/keeping"
>>>>>>> 0bde1c23
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/mocks"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/parentturn"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/removal"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/service"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/settle"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/domain/downloadjob"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

type harness struct {
	targets  *targets
	commits  *mocks.Commits
	settler  settle.Settler
	deps     deps.Deps
	updater  Updater
	kept     *mocks.Manifests
	failures *mocks.Failures
}

func newUC(
	a *mocks.MockArrow,
	rt *mocks.MockRuntime,
	g *mocks.MockGraph,
) *harness {
<<<<<<< HEAD
	h := &harness{targets: NewTargets().(*targets), commits: mocks.NewCommits(), kept: &mocks.Manifests{}, failures: &mocks.Failures{}}
	h.settler = settle.New(a, rt, h.targets, h.commits, deps.NewTargetDeps(a, rt, g, withdrawNothing), h.kept)
	h.deps = deps.New(a, rt, g, h.targets, entrance.New(hold.New(), g), service.New(a, rt, g), withdrawNothing, h.onUpdateEnded)
	h.updater = NewUpdater(a, rt, g, h.targets, h.settler, h.deps, h.deps, h.kept, h.failures, entrance.New(hold.New(), g))
=======
	h := &harness{targets: NewTargets().(*targets), commits: mocks.NewCommits(), kept: &mocks.Manifests{}}
	turns := parentturn.New(a, g)
	accepting := admission.New(a, rt, g, turns, domain.CurrentOS())
	keeps := keeping.New(keeping.Sources{Marker: a, States: rt, Kinship: g, Library: a, HasJob: noJob}, domain.CurrentOS())
	leaving := removal.New(rt, rt, rt, g, turns, withdrawNothing, withdrawNothing)
	drops := dropping.New(dropping.Sources{Library: a, Rows: a, Runtime: rt, Names: &mocks.MockRuntimeNames{}, Keeping: keeps, Removal: leaving}, domain.CurrentOS())
	h.settler = settle.New(a, rt, h.targets, h.commits, h.kept, drops)
	h.deps = deps.New(a, rt, service.New(a, rt, g), deps.Family{
		Brackets: h.targets,
		Plans:    g,
		Needs:    g,
		Choosing: accepting,
		Joining:  accepting,
		Keeping:  keeps,
		Removal:  leaving,
		Leaving:  rt,
		Dropping: drops,
	}, h.onUpdateEnded)
	stranding := admission.NewStranding(a, rt, g, domain.CurrentOS())
	h.updater = NewUpdater(a, rt, g, h.targets, h.settler, h.deps, h.deps, stranding, h.kept, drops, drops)
>>>>>>> 0bde1c23
	return h
}

func (h *harness) Install(
	ctx context.Context,
	ns domain.Namespace,
	vars map[string]string,
) (bool, error) {
	if err := h.deps.MarkWanted(ctx, ns); err != nil {
		return false, err
	}
	target, needed, err := h.deps.PlanInstall(ctx, ns, vars)
	if err != nil || !needed {
		return false, err
	}
	job := downloadjob.Job{Namespace: ns, Verb: downloadjob.VerbInstall, Target: target, Variables: vars}
	if err := h.deps.CarryOut(ctx, job); err != nil {
		return false, err
	}
	return true, nil
}

func (h *harness) Execute(
	ctx context.Context,
	ns domain.Namespace,
	method string,
	vars map[string]string,
) error {
	if method != domain.MethodUpdate {
		return h.updater.Execute(ctx, ns, method, vars)
	}
	_, err := h.Update(ctx, ns, vars)
	return err
}

func withdrawNothing(
	context.Context,
	domain.Namespace,
) error {
	return nil
}

func updateJob(
	ns domain.Namespace,
	target domain.Available,
	vars map[string]string,
) downloadjob.Job {
	return downloadjob.Job{ID: "job-1", Namespace: ns, Verb: downloadjob.VerbUpdate, Target: target, Variables: vars, Holding: "/held"}
}

func (h *harness) Update(
	ctx context.Context,
	ns domain.Namespace,
	vars map[string]string,
) (bool, error) {
	target, ahead, err := h.updater.PlanUpdate(ctx, ns, vars)
	if err != nil || !ahead {
		return false, err
	}
	leave, err := h.updater.(*updater).begin(ctx, updateJob(ns, target, vars))
	if err != nil {
		return false, err
	}
	leave()
	return true, nil
}

func (h *harness) Reset(
	ctx context.Context,
	ns domain.Namespace,
) error {
	return h.updater.Reset(ctx, ns)
}

func (h *harness) Settling(
	ns domain.Namespace,
) bool {
	return h.settler.Settling(ns)
}

func (h *harness) onUpdateEnded(
	ctx context.Context,
	rt domainRuntime.ArrowRuntime,
) {
	h.settler.OnUpdateEnded(ctx, rt)
	h.commits.Wait()
}

func noJob(
	context.Context,
	domain.Namespace,
) (bool, error) {
	return false, nil
}
