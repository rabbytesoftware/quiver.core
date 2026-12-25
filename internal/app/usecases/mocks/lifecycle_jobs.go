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
	CancelJobFn func(
		ctx context.Context,
		id string,
	) error
	AnsweredFn        func()
	ForgetInstalledFn func(
		ctx context.Context,
		ns domain.Namespace,
	)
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

func (m *MockLifecycleJobs) CancelJob(
	ctx context.Context,
	id string,
) error {
	if m.CancelJobFn != nil {
		return m.CancelJobFn(ctx, id)
	}
	return nil
}

func (m *MockLifecycleJobs) StartJobs(
	context.Context,
	domain.Namespace,
	string,
) {
}

func (m *MockLifecycleJobs) Answered() {
	if m.AnsweredFn != nil {
		m.AnsweredFn()
	}
}

func (m *MockLifecycleJobs) StopJobs(
	context.Context,
) error {
	return nil
}

func (m *MockLifecycleJobs) ForgetInstalled(
	ctx context.Context,
	ns domain.Namespace,
) {
	if m.ForgetInstalledFn != nil {
		m.ForgetInstalledFn(ctx, ns)
	}
}
