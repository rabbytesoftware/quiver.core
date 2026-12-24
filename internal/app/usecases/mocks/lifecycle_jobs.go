package mocks

import (
	"context"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/domain/downloadjob"
)

type MockLifecycleJobs struct {
	InstallFn func(
		ctx context.Context,
		ns domain.Namespace,
		vars map[string]string,
	) (downloadjob.Job, bool, error)
	UpdateFn func(
		ctx context.Context,
		ns domain.Namespace,
		vars map[string]string,
	) (downloadjob.Job, bool, error)
	WithdrawFn func(
		ctx context.Context,
		ns domain.Namespace,
	) error
}

func (m *MockLifecycleJobs) Install(
	ctx context.Context,
	ns domain.Namespace,
	vars map[string]string,
) (job downloadjob.Job, queued bool, err error) {
	if m.InstallFn != nil {
		return m.InstallFn(ctx, ns, vars)
	}
	return downloadjob.Job{}, false, nil
}

func (m *MockLifecycleJobs) Update(
	ctx context.Context,
	ns domain.Namespace,
	vars map[string]string,
) (job downloadjob.Job, queued bool, err error) {
	if m.UpdateFn != nil {
		return m.UpdateFn(ctx, ns, vars)
	}
	return downloadjob.Job{}, false, nil
}

func (m *MockLifecycleJobs) Withdraw(
	ctx context.Context,
	ns domain.Namespace,
) error {
	if m.WithdrawFn != nil {
		return m.WithdrawFn(ctx, ns)
	}
	return nil
}

func (m *MockLifecycleJobs) MoveJob(
	context.Context,
	string,
	int,
) error {
	return nil
}

func (m *MockLifecycleJobs) StartJobs(
	context.Context,
) {
}

func (m *MockLifecycleJobs) StopJobs(
	context.Context,
) error {
	return nil
}
