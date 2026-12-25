package admission

import (
	"context"
	"fmt"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	"github.com/rabbytesoftware/quiver.core/internal/app/models/manifest"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/domain/downloadjob"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

type Admission interface {
	Admit(
		ctx context.Context,
		job downloadjob.Job,
		target manifest.Fetched,
	) (Plan, error)
	Compare(
		ctx context.Context,
		ns domain.Namespace,
		rt *domainRuntime.ArrowRuntime,
		target *domain.Arrow,
	) (added, retired []domain.Namespace, err error)
}

type admission struct {
	arrow      Arrow
	runtime    Runtime
	dependents Dependents
	extensions Extensions
	changes    Changes
	settling   func(
		ns domain.Namespace,
	) bool
}

func New(
	arrow Arrow,
	runtime Runtime,
	dependents Dependents,
	extensions Extensions,
	changes Changes,
	settling func(
		ns domain.Namespace,
	) bool,
) Admission {
	return &admission{
		arrow: arrow, runtime: runtime, dependents: dependents, extensions: extensions, changes: changes, settling: settling,
	}
}

func (a *admission) Admit(
	ctx context.Context,
	job downloadjob.Job,
	target manifest.Fetched,
) (Plan, error) {
	rt, err := a.runtime.GetRuntime(ctx, job.Namespace)
	if err != nil {
		return Plan{}, fmt.Errorf("get runtime of %s: %w", job.Namespace, err)
	}
	if err := a.refuseBusy(job.Namespace, rt); err != nil {
		return Plan{}, err
	}
	if err := a.refuseNeeded(ctx, job.Namespace); err != nil {
		return Plan{}, err
	}
	if err := a.refuseListed(ctx, job, rt); err != nil {
		return Plan{}, err
	}
	if err := a.refuseUnfit(ctx, job.Namespace, target.Arrow); err != nil {
		return Plan{}, err
	}
	return a.plan(ctx, job, rt, target.Arrow)
}

func (a *admission) refuseUnfit(
	ctx context.Context,
	ns domain.Namespace,
	target *domain.Arrow,
) error {
	if err := a.arrow.RequireAccepted(ctx, ns, target); err != nil {
		return fmt.Errorf("is %s accepted: %w", target.Namespace, err)
	}
	if err := a.extensions.RequireNoneStranded(ctx, ns, target); err != nil {
		return fmt.Errorf("what extends %s: %w", ns, err)
	}
	return nil
}

func (a *admission) refuseBusy(
	ns domain.Namespace,
	rt *domainRuntime.ArrowRuntime,
) error {
	if a.settling(ns) {
		return apperrors.NewStateViolation("switch", string(domain.ArrowStateUpdating))
	}
	if rt == nil {
		return nil
	}
	if err := refuseState(rt.State); err != nil {
		return err
	}
	if rt.SideRun != nil {
		return apperrors.NewMethodRunning(rt.SideRun.Method)
	}
	return nil
}

func refuseState(
	state domain.ArrowState,
) error {
	switch state {
	case domain.ArrowStateRunning,
		domain.ArrowStateStopping,
		domain.ArrowStateDraining,
		domain.ArrowStateDetached:
		return apperrors.ErrArrowRunning
	case domain.ArrowStateInstalling,
		domain.ArrowStateUpdating,
		domain.ArrowStateUninstalling:
		return apperrors.NewStateViolation("switch", string(state))
	case domain.ArrowStateAbsent,
		domain.ArrowStateRemoved,
		domain.ArrowStateReady,
		domain.ArrowStateOutdated:
	}
	return nil
}

func (a *admission) refuseNeeded(
	ctx context.Context,
	ns domain.Namespace,
) error {
	needing, err := a.dependents.VersionDependents(ctx, ns)
	if err != nil {
		return fmt.Errorf("read who needs %s: %w", ns, err)
	}
	if len(needing) == 0 {
		return nil
	}
	return apperrors.NewAffectedArrows(apperrors.ErrVersionNeeded, needing)
}

func (a *admission) refuseListed(
	ctx context.Context,
	job downloadjob.Job,
	rt *domainRuntime.ArrowRuntime,
) error {
	isListed, err := a.arrow.Exists(ctx, job.SwitchTo)
	if err != nil {
		return fmt.Errorf("look for %s: %w", job.SwitchTo, err)
	}
	if !isListed {
		return nil
	}
	row, err := a.arrow.Get(ctx, job.SwitchTo)
	if err != nil {
		return fmt.Errorf("read %s: %w", job.SwitchTo, err)
	}
	if isInstalled(rt) || row.SwitchedFrom != job.Namespace {
		return fmt.Errorf("%s: %w", job.SwitchTo, apperrors.ErrAlreadyExists)
	}
	return nil
}

func isInstalled(
	rt *domainRuntime.ArrowRuntime,
) bool {
	return rt != nil && rt.State.IsInstalled()
}

func (a *admission) plan(
	ctx context.Context,
	job downloadjob.Job,
	rt *domainRuntime.ArrowRuntime,
	target *domain.Arrow,
) (Plan, error) {
	added, retired, err := a.Compare(ctx, job.Namespace, rt, target)
	if err != nil {
		return Plan{}, err
	}
	if !isInstalled(rt) {
		return Plan{}, nil
	}
	if err := a.runtime.Prepare(ctx, OrderOf(job, target)); err != nil {
		return Plan{}, fmt.Errorf("prepare %s: %w", job.SwitchTo, err)
	}
	return Plan{IsInstalled: true, Added: added, Retired: retired}, nil
}

func (a *admission) Compare(
	ctx context.Context,
	ns domain.Namespace,
	rt *domainRuntime.ArrowRuntime,
	target *domain.Arrow,
) (added, retired []domain.Namespace, err error) {
	current, err := a.arrow.Get(ctx, ns)
	if err != nil {
		return nil, nil, fmt.Errorf("read %s: %w", ns, err)
	}
	return a.changes.Compare(ctx, rt.PendingDeps(), current, target)
}

func OrderOf(
	job downloadjob.Job,
	target *domain.Arrow,
) domainRuntime.RunOrder {
	return domainRuntime.RunOrder{
		Namespace: job.Namespace,
		Method:    domain.MethodUpdate,
		Variables: job.Variables,
		Manifest:  target,
		TargetRef: job.Target.Ref,
		JobID:     job.ID,
		Holding:   job.Holding,
	}
}
