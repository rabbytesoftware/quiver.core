package runtime_test

import (
	"context"
	"testing"

	"github.com/char2cs/asynx"
	asynxModels "github.com/char2cs/asynx/models"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	appMocks "github.com/rabbytesoftware/quiver.core/internal/app/mocks"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

const heir = domain.Namespace("github.com/user/repo@nightly")

func afterItsRun() domainRuntime.ArrowRuntime {
	return domainRuntime.ArrowRuntime{
		Ref:            testNs(),
		State:          domain.ArrowStateReady,
		LastReturn:     &domainRuntime.Return{ExecutionID: "run", JobID: "job-1", Outcome: domainRuntime.ExecutionOutcomeSuccess},
		LastSideReturn: &domainRuntime.Return{ExecutionID: "beside"},
	}
}

func writeRow(
	t *testing.T,
	ax asynx.Asynx[domainRuntime.ArrowRuntime],
	row domainRuntime.ArrowRuntime,
) {
	t.Helper()
	_, err := ax.SendWait(t.Context(), writtenRow{row: row})
	require.NoError(t, err)
}

func TestInherit_MovesTheStateOnce(
	t *testing.T,
) {
	ax := newTestAsynxRuntime(t)
	repo := newRepoWithAssembler(t, ax, successAssembler())
	writeRow(t, ax, afterItsRun())
	announced := make(chan domain.Namespace, 2)
	require.NoError(t, repo.OnRuntimeInherited(func(_ context.Context, rt domainRuntime.ArrowRuntime) { announced <- rt.Ref }))

	require.NoError(t, repo.Inherit(t.Context(), testNs(), heir))
	require.NoError(t, repo.Inherit(t.Context(), testNs(), heir))

	want := afterItsRun()
	want.Ref = heir
	got, err := repo.GetRuntime(t.Context(), heir)
	require.NoError(t, err)
	assert.Equal(t, &want, got)
	old, err := repo.GetRuntime(t.Context(), testNs())
	require.NoError(t, err)
	assert.Nil(t, old)
	assert.Equal(t, heir, <-announced)
	assert.Empty(t, announced)
}

func TestInherit_CutOffBeforeTheOldOneWasForgotten_OnlyForgetsIt(
	t *testing.T,
) {
	ax := newTestAsynxRuntime(t)
	repo := newRepoWithAssembler(t, ax, successAssembler())
	writeRow(t, ax, afterItsRun())
	require.NoError(t, repo.Inherit(t.Context(), testNs(), heir))
	writeRow(t, ax, afterItsRun())

	require.NoError(t, repo.Inherit(t.Context(), testNs(), heir))

	old, err := repo.GetRuntime(t.Context(), testNs())
	require.NoError(t, err)
	assert.Nil(t, old)
}

type writtenRow struct {
	row domainRuntime.ArrowRuntime
}

func (c writtenRow) AggregateID() string {
	return c.row.Ref.String()
}

func (c writtenRow) EventName() string {
	return "runtime.written." + c.row.Ref.String()
}

func (c writtenRow) ShouldSnapshot() bool {
	return true
}

func (c writtenRow) Validate(
	*domainRuntime.ArrowRuntime,
) error {
	return nil
}

func (c writtenRow) EmitEvent(
	*domainRuntime.ArrowRuntime,
) domainRuntime.ArrowRuntime {
	return c.row
}

func runtimeThatFails(
	left domainRuntime.ArrowRuntime,
	readErr error,
	sendErr error,
) *appMocks.AsynxRuntime {
	return &appMocks.AsynxRuntime{
		GetFn: func(
			context.Context,
			string,
		) (domainRuntime.ArrowRuntime, error) {
			return left, readErr
		},
		SendWaitFn: func(
			context.Context,
			asynxModels.Command[domainRuntime.ArrowRuntime],
		) (asynxModels.Event[domainRuntime.ArrowRuntime], error) {
			return asynxModels.Event[domainRuntime.ArrowRuntime]{}, sendErr
		},
	}
}

func TestInherit_Failures(
	t *testing.T,
) {
	ready := domainRuntime.ArrowRuntime{Ref: testNs(), State: domain.ArrowStateReady}
	running := domainRuntime.ArrowRuntime{Ref: testNs(), State: domain.ArrowStateRunning}
	tests := []struct {
		name    string
		left    domainRuntime.ArrowRuntime
		readErr error
		sendErr error
		want    error
	}{
		{"it runs", running, nil, asynxModels.ErrValidation, apperrors.ErrStateViolation},
		{"it can't be read", ready, assert.AnError, nil, assert.AnError},
		{"it can't be written", ready, nil, assert.AnError, assert.AnError},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ax := runtimeThatFails(tt.left, tt.readErr, tt.sendErr)

			assert.ErrorIs(t, newRepoWithAssembler(t, ax, successAssembler()).Inherit(t.Context(), testNs(), heir), tt.want)
		})
	}
}
