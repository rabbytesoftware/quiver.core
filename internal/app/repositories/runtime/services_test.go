package runtime_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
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
		{name: "by recovery", end: func(t *testing.T, h *serverHost) { h.repo.Start(t.Context()) }},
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

func TestSettlePorts_ClosesWhatNoRunNeeds(
	t *testing.T,
) {
	h := hostServer(t, &mocks.Netbridge{})
	h.be(t, domain.ArrowStateReady, nil)

	require.NoError(t, h.repo.SettlePorts(t.Context(), gameServer))

	assert.Empty(t, <-h.exposed)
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
