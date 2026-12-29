package siderun_test

import (
	"context"
	"os"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/runtime/internal/siderun"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
	domainStep "github.com/rabbytesoftware/quiver.core/internal/domain/runtime/step"
	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard"
	"github.com/rabbytesoftware/quiver.core/internal/mocks"
)

func TestProgress_StepsOfTheMethod_AreRecordedToItsEnd(
	t *testing.T,
) {
	ax, saved := runningArrow(t), make(chan error, 1)
	w := &mocks.Wizard{StartFn: func(
		context.Context,
		wizard.RunRequest,
	) wizard.Execution {
		return playing(domainRuntime.ExecutionOutcomeFailed,
			wizard.Event{Kind: wizard.EventKindStepStarted},
			wizard.Event{Kind: wizard.EventKindStepCompleted, Note: "nothing to do"},
			wizard.Event{Kind: wizard.EventKindStepStarted, StepIndex: 1},
			wizard.Event{Kind: wizard.EventKindPID, Process: domainRuntime.Process{Family: domainRuntime.Family{ProcessID: program(91), Group: 91}}, Saved: saved},
			wizard.Event{Kind: wizard.EventKindStepFailed, StepIndex: 1, Err: os.ErrPermission},
			wizard.Event{Kind: wizard.EventKindUnended, StepIndex: 1, Process: domainRuntime.Process{Family: domainRuntime.Family{ProcessID: program(92)}}},
			wizard.Event{Kind: wizard.EventKindEnded},
		)
	}}
	drains := newAnnounced()
	require.NoError(t, siderun.SideRun(ax, w, drains))
	first := domainStep.NewRunStep("Look", "look.sh", false, "", true)
	second := domainStep.NewRunStep("Copy", "copy.sh", false, "", true)

	beginBackup(t, ax, first, second)
	<-drains.ended

	require.NoError(t, <-saved)
	got, err := ax.Get(t.Context(), ns.String())
	require.NoError(t, err)
	assert.Equal(t, domainRuntime.Processes{{Family: domainRuntime.Family{ProcessID: program(92)}}}, got.Unended)
	assert.Nil(t, got.SideRun)
	assert.Equal(t, domain.ArrowStateRunning, got.State)
	assert.Equal(t, &domainRuntime.Return{
		ExecutionID: "side", Method: "backup", Outcome: domainRuntime.ExecutionOutcomeFailed,
		Variables: map[string]string{"TO": "/tmp"},
		Steps: []domainRuntime.StepProgress{
			{Step: first, Status: domainRuntime.StepStatusCompleted, Note: new("nothing to do")},
			{Index: 1, Step: second, Status: domainRuntime.StepStatusFailed, Error: new("permission denied")},
		},
	}, got.LastSideReturn)
}

func TestProgress_RowIsGone_KeepsNothing(
	t *testing.T,
) {
	ax := runningArrow(t)
	proceed := make(chan struct{})
	w := &mocks.Wizard{StartFn: func(
		context.Context,
		wizard.RunRequest,
	) wizard.Execution {
		<-proceed
		return playing(domainRuntime.ExecutionOutcomeSuccess, wizard.Event{Kind: wizard.EventKindStepStarted})
	}}
	drains := newAnnounced()
	require.NoError(t, siderun.SideRun(ax, w, drains))
	beginBackup(t, ax)
	require.NoError(t, ax.Forget(t.Context(), ns.String()))

	close(proceed)
	<-drains.ended

	_, err := ax.Get(t.Context(), ns.String())
	assert.Error(t, err)
}
