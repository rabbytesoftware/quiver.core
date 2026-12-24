package mocks

import (
	"context"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/domain/downloadjob"
)

type MockLifecycleSwitch struct {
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
