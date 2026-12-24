package runtime_test

import (
	"cmp"
	"context"
	"sync"
	"testing"

	"github.com/char2cs/asynx"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/runtime"
	runtimeMocks "github.com/rabbytesoftware/quiver.core/internal/app/repositories/runtime/internal/mocks"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard"
	"github.com/rabbytesoftware/quiver.core/internal/mocks"
)

func TestEndRuns_EndsWhatTheJobRuns(
	t *testing.T,
) {
	h := hostServer(t, &mocks.Netbridge{})
	h.be(t, domain.ArrowStateAbsent, nil)
	h.wizard.StartFn = func(
		ctx context.Context,
		_ wizard.RunRequest,
	) wizard.Execution {
		run := mocks.NewLiveExecution()
		context.AfterFunc(ctx, func() { run.End(domainRuntime.ExecutionOutcomeCancelled) })
		return run
	}
	ended, unsubscribe, err := h.repo.ListenEnded(t.Context(), gameServer)
	require.NoError(t, err)
	defer unsubscribe()
	order := installOrder(gameServer)
	order.JobID = "a"
	require.NoError(t, h.repo.BeginInstall(t.Context(), order))

	require.NoError(t, h.repo.EndRuns(t.Context(), "a"))

	assert.Equal(t, domainRuntime.ExecutionOutcomeCancelled, (<-ended).LastReturn.Outcome)
}

type hookedRows struct {
	asynx.Asynx[domainRuntime.ArrowRuntime]
	readErr error
	onRead  func()
}

func (r *hookedRows) Get(
	ctx context.Context,
	id string,
) (domainRuntime.ArrowRuntime, error) {
	row, err := r.Asynx.Get(ctx, id)
	r.onRead()
	return row, cmp.Or(r.readErr, err)
}

func (r *hookedRows) endOnRead(
	t *testing.T,
	ends bool,
	over domainRuntime.ArrowRuntime,
) {
	t.Helper()
	if !ends {
		return
	}
	r.onRead = sync.OnceFunc(func() { writeRow(t, r, over) })
}

func notWatched(
	t *testing.T,
	ax asynx.Asynx[domainRuntime.ArrowRuntime],
	listErr error,
) runtime.Runtime {
	t.Helper()
	f := catToFuncs(&runtimeMocks.MockArrow{})
	repo, err := runtime.NewTestable(ax, nil, successAssembler(), f.markInstalled, f.markUninstalled, f.markLastUsed, f.listArrows, func(
		context.Context,
	) ([]domain.Namespace, error) {
		return []domain.Namespace{gameServer}, listErr
	})
	require.NoError(t, err)
	return repo
}

func TestEndRuns_ARunThatIsNotWatchedYet_IsWaitedFor(
	t *testing.T,
) {
	running := domainRuntime.ArrowRuntime{Ref: gameServer, State: domain.ArrowStateUpdating, Execution: &domainRuntime.Execution{ID: "run", JobID: "a"}}
	over := domainRuntime.ArrowRuntime{Ref: gameServer, State: domain.ArrowStateReady}
	testCases := []struct {
		name    string
		jobID   string
		isOver  bool
		readErr error
		listErr error
		want    error
	}{
		{name: "it goes on", jobID: "a", want: context.Canceled},
		{name: "it is over, whatever told it", jobID: "a", isOver: true},
		{name: "it is one of another job", jobID: "b", isOver: true},
		{name: "a row that can't be read holds nobody up", jobID: "a", isOver: true, readErr: assert.AnError},
		{name: "what runs can't be listed", jobID: "a", listErr: assert.AnError, want: assert.AnError},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			ctx, leave := context.WithCancel(t.Context())
			defer leave()
			rows := &hookedRows{Asynx: newTestAsynxRuntime(t), readErr: tc.readErr, onRead: leave}
			writeRow(t, rows, running)
			rows.endOnRead(t, tc.isOver, over)

			assert.ErrorIs(t, notWatched(t, rows, tc.listErr).EndRuns(ctx, tc.jobID), tc.want)
		})
	}
}
