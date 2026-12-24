package lifecycle_test

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rabbytesoftware/quiver.core/internal/app/models"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/downloadqueue"
	queuemocks "github.com/rabbytesoftware/quiver.core/internal/app/repositories/downloadqueue/mocks"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/mocks"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/domain/downloadjob"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

const row = domain.Namespace("github.com/user/app@stable")

type harness struct {
	lc      lifecycle.Lifecycle
	queue   downloadqueue.DownloadQueue
	root    string
	changes chan downloadjob.Queue
	ready   func()
}

func openQueue(
	t *testing.T,
) *queuemocks.StoredQueue {
	t.Helper()
	queue, err := queuemocks.OpenQueue(t.TempDir())
	require.NoError(t, err)
	t.Cleanup(func() { assert.NoError(t, queue.Close(context.Background())) })
	return queue
}

func newLifecycle(
	t *testing.T,
	a *mocks.MockArrow,
	rt *mocks.MockRuntime,
	g *mocks.MockGraph,
) *harness {
	t.Helper()
	queue := openQueue(t)
	h := &harness{queue: queue, root: t.TempDir(), changes: make(chan downloadjob.Queue, 100), ready: queue.Ready}
	h.lc = lifecycle.New(a, rt, g, queue, h.root)
	return h
}

func (h *harness) start(
	t *testing.T,
) {
	t.Helper()
	require.NoError(t, h.lc.Start())
	require.NoError(t, h.queue.OnChanged(func(_ context.Context, queue downloadjob.Queue) { h.changes <- queue }))
	h.ready()
	h.lc.StartJobs(context.Background())
	t.Cleanup(func() { require.NoError(t, h.lc.StopJobs(context.Background())) })
}

func (h *harness) ending(
	id string,
) *downloadjob.Ending {
	job, _ := (<-h.changes).Find(id)
	for job.Ending == nil {
		job, _ = (<-h.changes).Find(id)
	}
	return job.Ending
}

func TestContainerNew_OnRuntimeEndedError(
	t *testing.T,
) {
	expected := errors.New("subscribe error")
	rt := &mocks.MockRuntime{
		OnRuntimeEndedFn: func(func(context.Context, domainRuntime.ArrowRuntime)) error {
			return expected
		},
	}

	err := newLifecycle(t, &mocks.MockArrow{}, rt, &mocks.MockGraph{}).lc.Start()

	require.ErrorIs(t, err, expected)
}

func TestContainerNew_WiresOnRuntimeEnded(
	t *testing.T,
) {
	var reaction func(context.Context, domainRuntime.ArrowRuntime)
	stopped := false
	rt := &mocks.MockRuntime{
		OnRuntimeEndedFn: func(fn func(context.Context, domainRuntime.ArrowRuntime)) error {
			reaction = fn
			return nil
		},
		GetStateFn: func(context.Context, domain.Namespace) (domain.ArrowState, error) {
			return domain.ArrowStateRunning, nil
		},
		BeginStopFn: func(context.Context, domain.Namespace) error {
			stopped = true
			return nil
		},
	}
	g := &mocks.MockGraph{
		ResolveFn: func(context.Context, domain.Namespace) (models.Plan, error) {
			return models.Plan{{Namespace: "github.com/user/svc@v1", Type: domain.ServiceDep}}, nil
		},
	}

	require.NoError(t, newLifecycle(t, &mocks.MockArrow{}, rt, g).lc.Start())
	require.NotNil(t, reaction, "the reaction to a runtime's end is subscribed")

	reaction(context.Background(), domainRuntime.ArrowRuntime{
		Ref:        row,
		LastReturn: &domainRuntime.Return{Method: domain.MethodStop},
	})

	assert.True(t, stopped, "a stop cascades to the service it no longer needs")
}

func TestLifecycle_VerbsReachTheRuntime(
	t *testing.T,
) {
	var calls []string
	record := func(call string) { calls = append(calls, call) }
	a := &mocks.MockArrow{
		ExistsFn: func(context.Context, domain.Namespace) (bool, error) { return true, nil },
		GetFn: func(_ context.Context, ns domain.Namespace) (*domain.Arrow, error) {
			return &domain.Arrow{Namespace: ns}, nil
		},
	}
	rt := &mocks.MockRuntime{
		BeginUninstallFn: func(context.Context, domain.Namespace, map[string]string) error {
			record("uninstall")
			return nil
		},
		BeginExecutionFn: func(_ context.Context, _ domain.Namespace, method string, _ map[string]string) error {
			record(method)
			return nil
		},
		BeginStopFn: func(context.Context, domain.Namespace) error {
			record("stop")
			return nil
		},
		ForgetFn: func(context.Context, domain.Namespace) error {
			record("forget")
			return nil
		},
	}
	lc := newLifecycle(t, a, rt, &mocks.MockGraph{}).lc
	ctx := context.Background()

	require.NoError(t, lc.Uninstall(ctx, row, nil))
	require.NoError(t, lc.Execute(ctx, row, domain.MethodExecute, nil))
	require.NoError(t, lc.Stop(ctx, row))
	require.NoError(t, lc.Reset(ctx, row))

	assert.Equal(t, []string{"uninstall", domain.MethodExecute, "stop", "forget"}, calls)
}

func TestLifecycle_Execute_AnUpdateIsAJob(
	t *testing.T,
) {
	unresolved := &mocks.MockArrow{
		ResolveCataloguedFn: func(context.Context, domain.Namespace) (domain.Namespace, error) { return "", assert.AnError },
	}
	lc := newLifecycle(t, unresolved, &mocks.MockRuntime{}, &mocks.MockGraph{}).lc

	err := lc.Execute(t.Context(), row, domain.MethodUpdate, nil)

	assert.ErrorIs(t, err, assert.AnError)
}

func TestLifecycle_Recheck_AdvancesARowNothingIsInstalledFrom(
	t *testing.T,
) {
	target := domain.Available{Ref: "stable", Commit: "c2"}
	var advanced []domain.Available
	a := &mocks.MockArrow{
		GetFn: func(_ context.Context, ns domain.Namespace) (*domain.Arrow, error) {
			return &domain.Arrow{Namespace: ns}, nil
		},
		CheckAvailableFn: func(context.Context, domain.Namespace) (*domain.Available, error) { return &target, nil },
		AdvanceFn: func(_ context.Context, _ domain.Namespace, got domain.Available) error {
			advanced = append(advanced, got)
			return nil
		},
	}

	_, err := newLifecycle(t, a, &mocks.MockRuntime{}, &mocks.MockGraph{}).lc.Recheck(context.Background(), row)

	require.NoError(t, err)
	assert.Equal(t, []domain.Available{target}, advanced)
}

func TestLifecycle_NothingSettling_HoldsNoBadgeAndDrainsAtOnce(
	t *testing.T,
) {
	lc := newLifecycle(t, &mocks.MockArrow{}, &mocks.MockRuntime{}, &mocks.MockGraph{}).lc

	assert.False(t, lc.Settling(row))
	assert.False(t, lc.HoldBadge(row))
	_, updating := lc.UpdateTarget(row)
	assert.False(t, updating)
	require.NoError(t, lc.Drain(context.Background()))
}

func TestLifecycle_AResetLeavesTheJobInterrupted(
	t *testing.T,
) {
	installing := make(chan struct{})
	a := &mocks.MockArrow{ExistsFn: func(context.Context, domain.Namespace) (bool, error) { return true, nil }}
	rt := &mocks.MockRuntime{
		BeginInstallFn: func(context.Context, domainRuntime.RunOrder) error {
			close(installing)
			return nil
		},
		ListenEndedFn: func(context.Context, domain.Namespace) (<-chan domainRuntime.ArrowRuntime, func(), error) {
			return make(chan domainRuntime.ArrowRuntime), func() {}, nil
		},
	}
	h := newLifecycle(t, a, rt, &mocks.MockGraph{})
	h.start(t)
	job, queued, err := h.lc.Install(t.Context(), row, nil)
	require.NoError(t, err)
	require.True(t, queued)
	<-installing

	require.NoError(t, h.lc.Reset(t.Context(), row))

	assert.Equal(t, &downloadjob.Ending{
		Outcome: downloadjob.StageFailed, Code: "interrupted", Message: "quiver stopped while the steps ran",
	}, h.ending(job.ID))
}

func TestLifecycle_AResetThatFailsLeavesTheJobAlone(
	t *testing.T,
) {
	rt := &mocks.MockRuntime{ForgetErr: assert.AnError}
	h := newLifecycle(t, &mocks.MockArrow{}, rt, &mocks.MockGraph{})

	assert.ErrorIs(t, h.lc.Reset(t.Context(), row), assert.AnError)
}
