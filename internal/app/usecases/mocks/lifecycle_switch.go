package mocks

import (
	"context"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/domain/downloadjob"
)

type MockLifecycleSwitch struct {
	CancelJobFn func(
		ctx context.Context,
		id string,
	) error
	SwitchFn func(
		ctx context.Context,
		ns domain.Namespace,
		selector string,
		vars map[string]string,
	) (downloadjob.Job, bool, error)
}

func (m *MockLifecycleSwitch) Switch(
	ctx context.Context,
	ns domain.Namespace,
	selector string,
	vars map[string]string,
) (job downloadjob.Job, queued bool, err error) {
	if m.SwitchFn == nil {
		return downloadjob.Job{}, false, nil
	}
	return m.SwitchFn(ctx, ns, selector, vars)
}

func (m *MockLifecycleSwitch) GoOnWithJobs(
	context.Context,
) {
}

func (m *MockLifecycleSwitch) EnterName(
	string,
	domain.Namespace,
) (leave func(), err error) {
	return func() {}, nil
}

func (m *MockLifecycleSwitch) UseName(
	string,
	domain.Namespace,
) (leave func(), err error) {
	return func() {}, nil
}

func (m *MockLifecycleSwitch) EnterNeeds(
	string,
	...*domain.Arrow,
) (leave func(), err error) {
	return func() {}, nil
}

func (m *MockLifecycleSwitch) RefreshSwitch(
	context.Context,
	domain.Namespace,
) (version *domain.Arrow, isSwitching bool, err error) {
	return nil, false, nil
}

func (m *MockLifecycleSwitch) CancelJob(
	ctx context.Context,
	id string,
) error {
	if m.CancelJobFn == nil {
		return nil
	}
	return m.CancelJobFn(ctx, id)
}
