package runtime_test

import (
	"context"
	"errors"
	"testing"

	asynxModels "github.com/char2cs/asynx/models"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	appMocks "github.com/rabbytesoftware/quiver.core/internal/app/mocks"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/runtime"
	runtimeMocks "github.com/rabbytesoftware/quiver.core/internal/app/repositories/runtime/internal/mocks"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
	"github.com/rabbytesoftware/quiver.core/internal/mocks"
)

func TestBeginService_Refused(
	t *testing.T,
) {
	missing := newRepoWithAssembler(t, newTestAsynxRuntime(t), errorAssembler(apperrors.ErrMissingVariable))
	require.ErrorIs(t, missing.BeginService(t.Context(), testNs()), apperrors.ErrMissingVariable)

	notInstalled := newRepoWithAssembler(t, newTestAsynxRuntime(t), opensGamePort())
	require.ErrorIs(t, notInstalled.BeginService(t.Context(), testNs()), apperrors.ErrStateViolation)
}

func TestReserveExecution_SaysWhetherItCanBeginAndBeginsNothing(
	t *testing.T,
) {
	testCases := []struct {
		name string
		asm  *runtimeMocks.MockAssembler
		want error
	}{
		{name: "it can", asm: successAssembler()},
		{name: "its port is taken", asm: errorAssembler(apperrors.NewPortTaken("GAME_PORT", 25565)), want: apperrors.ErrPortTaken},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			axRuntime := newTestAsynxRuntime(t)
			seedReadyRuntime(t, axRuntime, testNs())

			err := newRepoWithAssembler(t, axRuntime, tc.asm).ReserveExecution(t.Context(), testNs(), domain.MethodExecute, nil)

			require.ErrorIs(t, err, tc.want)
			row, err := axRuntime.Get(t.Context(), testNs().String())
			require.NoError(t, err)
			assert.Equal(t, domain.ArrowStateReady, row.State)
		})
	}
}

func TestAwaitStopped_EndsWithTheStopHoweverItEnds(
	t *testing.T,
) {
	testCases := []struct {
		name string
		end  func(t *testing.T, h *serverHost)
	}{
		{name: "by itself", end: func(t *testing.T, h *serverHost) { (<-h.runs).End(domainRuntime.ExecutionOutcomeSuccess) }},
		{name: "by a reset", end: func(t *testing.T, h *serverHost) { require.NoError(t, h.repo.Forget(t.Context(), gameServer)) }},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			h := hostServer(t, &mocks.Netbridge{})
			over := h.awaitStop(t)

			tc.end(t, h)

			require.NoError(t, <-over)
		})
	}
}

func (h *serverHost) awaitStop(
	t *testing.T,
) <-chan error {
	t.Helper()
	h.be(t, domain.ArrowStateRunning, &domainRuntime.Execution{Method: domain.MethodExecute})
	require.NoError(t, h.begin(t, domain.MethodStop))
	over := make(chan error, 1)
	go func() { over <- h.repo.AwaitStopped(t.Context(), gameServer) }()
	return over
}

func TestServiceRuns_AreTheArrowsCoreStartedForAnother(
	t *testing.T,
) {
	h := hostServer(t, &mocks.Netbridge{})
	h.be(t, domain.ArrowStateReady, nil)

	require.NoError(t, h.repo.BeginService(t.Context(), gameServer))
	runs, err := h.repo.ServiceRuns(t.Context())

	require.NoError(t, err)
	assert.Equal(t, []domain.Namespace{gameServer}, runs)
}

func TestPrepare_AsksWhetherItCouldRunAndBeginsNothing(
	t *testing.T,
) {
	axRuntime := newTestAsynxRuntime(t)
	seedReadyRuntime(t, axRuntime, testNs())
	var asked domainRuntime.RunOrder
	repo := newRepoWithAssembler(t, axRuntime, &runtimeMocks.MockAssembler{
		PreviewFn: func(_ context.Context, order domainRuntime.RunOrder) error {
			asked = order
			return apperrors.NewPortTaken("GAME_PORT", 25565)
		},
	})
	order := domainRuntime.RunOrder{Namespace: testNs(), Method: domain.MethodUpdate, Manifest: &domain.Arrow{}}

	err := repo.Prepare(t.Context(), order)

	require.ErrorIs(t, err, apperrors.ErrPortTaken)
	assert.EqualError(t, err, "prepare update: port 25565 is already in use")
	assert.Equal(t, order, asked)
	state, err := repo.GetState(t.Context(), testNs())
	require.NoError(t, err)
	assert.Equal(t, domain.ArrowStateReady, state)
}

func errorAssembler(
	err error,
) *runtimeMocks.MockAssembler {
	return &runtimeMocks.MockAssembler{
		AssembleFn: func(context.Context, domain.Namespace, string, map[string]string) (runtime.ResolvedExecution, error) {
			return runtime.ResolvedExecution{}, err
		},
	}
}

func TestSettlePorts_NamesThePortsOfTheRow(
	t *testing.T,
) {
	h := hostServer(t, &mocks.Netbridge{SettleErr: assert.AnError})
	h.be(t, domain.ArrowStateRunning, &domainRuntime.Execution{Method: domain.MethodExecute, Ports: []string{"GAME_PORT"}})
	require.ErrorIs(t, h.repo.SettlePorts(t.Context(), gameServer), assert.AnError)
	require.ErrorIs(t, h.repo.SettlePorts(t.Context(), "github.com/acme/gone@stable"), assert.AnError)

	assert.Equal(t, []string{"settle github.com/acme/game@stable [GAME_PORT]", "settle github.com/acme/gone@stable []"}, h.nb.Calls())
}

func TestSettlePorts_ARowThatCannotBeRead_HasNone(
	t *testing.T,
) {
	unreadable := &appMocks.AsynxRuntime{GetFn: func(context.Context, string) (domainRuntime.ArrowRuntime, error) {
		return domainRuntime.ArrowRuntime{}, assert.AnError
	}}
	nb := &mocks.Netbridge{}
	repo := runtime.WithNetbridge(newRepoWithAssembler(t, unreadable, successAssembler()), nb)

	require.NoError(t, repo.SettlePorts(t.Context(), testNs()))

	assert.Equal(t, []string{"settle " + testNs().String() + " []"}, nb.Calls())
}

func TestAwaitStopped_NothingToWaitFor(
	t *testing.T,
) {
	for _, state := range []domain.ArrowState{
		domain.ArrowStateAbsent, domain.ArrowStateReady, domain.ArrowStateRunning, domain.ArrowStateDetached,
	} {
		t.Run(string(state), func(t *testing.T) {
			h := hostServer(t, &mocks.Netbridge{})
			h.be(t, state, nil)

			require.NoError(t, h.repo.AwaitStopped(t.Context(), gameServer))
		})
	}
}

func TestAwaitStopped_StillDrainingAfterAnEnd_WaitsForTheNext(
	t *testing.T,
) {
	states := []domain.ArrowState{domain.ArrowStateStopping, domain.ArrowStateDraining, domain.ArrowStateReady}
	looks := 0
	rows := &appMocks.AsynxRuntime{
		GetFn: func(context.Context, string) (domainRuntime.ArrowRuntime, error) {
			looks++
			return domainRuntime.ArrowRuntime{State: states[looks-1]}, nil
		},
		ListenFn: func(string, int) (<-chan asynxModels.Event[domainRuntime.ArrowRuntime], func(), error) {
			ended := make(chan asynxModels.Event[domainRuntime.ArrowRuntime], 1)
			ended <- asynxModels.Event[domainRuntime.ArrowRuntime]{}
			return ended, func() {}, nil
		},
	}

	require.NoError(t, newRepoWithAssembler(t, rows, successAssembler()).AwaitStopped(t.Context(), testNs()))

	assert.Equal(t, 3, looks)
}

func TestAwaitStopped_GivesUp(
	t *testing.T,
) {
	listenErr := errors.New("listen")
	stopping := domainRuntime.ArrowRuntime{State: domain.ArrowStateStopping}
	over, cancel := context.WithCancel(t.Context())
	cancel()
	testCases := []struct {
		name string
		rows *appMocks.AsynxRuntime
		want error
	}{
		{name: "with its caller", want: context.Canceled, rows: &appMocks.AsynxRuntime{
			GetFn: func(context.Context, string) (domainRuntime.ArrowRuntime, error) { return stopping, nil },
		}},
		{name: "when the row can't be read", want: assert.AnError, rows: &appMocks.AsynxRuntime{
			GetFn: func(context.Context, string) (domainRuntime.ArrowRuntime, error) { return stopping, assert.AnError },
		}},
		{name: "when it can't listen", want: listenErr, rows: &appMocks.AsynxRuntime{
			ListenFn: func(string, int) (<-chan asynxModels.Event[domainRuntime.ArrowRuntime], func(), error) {
				return nil, nil, listenErr
			},
		}},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			err := newRepoWithAssembler(t, tc.rows, successAssembler()).AwaitStopped(over, testNs())

			require.ErrorIs(t, err, tc.want)
		})
	}
}

func TestListenEnded_ARowThatIsForgotten_IsTheEmptyRow(
	t *testing.T,
) {
	h := hostServer(t, &mocks.Netbridge{})
	h.be(t, domain.ArrowStateStopping, nil)
	ended, unsub, err := h.repo.ListenEnded(t.Context(), gameServer)
	require.NoError(t, err)
	defer unsub()

	require.NoError(t, h.repo.Forget(t.Context(), gameServer))

	assert.Equal(t, domainRuntime.ArrowRuntime{}, <-ended)
	state, err := h.repo.GetState(t.Context(), gameServer)
	require.NoError(t, err)
	assert.Equal(t, domain.ArrowStateAbsent, state, "the row is gone when it is told")
}
