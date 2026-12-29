package runtime_test

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/runtime"
	runtimeMocks "github.com/rabbytesoftware/quiver.core/internal/app/repositories/runtime/internal/mocks"
	"github.com/rabbytesoftware/quiver.core/internal/core/fns"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
	domainStep "github.com/rabbytesoftware/quiver.core/internal/domain/runtime/step"
	wizardPkg "github.com/rabbytesoftware/quiver.core/internal/engine/wizard"
	"github.com/rabbytesoftware/quiver.core/internal/mocks"
)

func TestProgress_IsShownAndNeverStored(
	t *testing.T,
) {
	ax := newTestAsynxRuntime(t)
	held := &scriptedExecution{events: make(chan wizardPkg.Event, 3), done: make(chan struct{})}
	line := fns.NewLine()
	line.Join("somebody else")
	line.Join(testNs().String()).Report(5, new(int64(10)))
	download := &domainRuntime.Download{State: "waiting", Place: 1, Received: 5, Total: new(int64(10))}
	w := &mocks.Wizard{Line: line, StartFn: func(context.Context, wizardPkg.RunRequest) wizardPkg.Execution {
		return held
	}}
	f := catToFuncs(&runtimeMocks.MockArrow{})
	assembler := &runtimeMocks.MockAssembler{AssembleFn: func(context.Context, domain.Namespace, string, map[string]string) (runtime.ResolvedExecution, error) {
		return runtime.ResolvedExecution{Steps: domainStep.StepList{
			domainStep.NewFetchStep("fetch", "https://x/a", "a", "", "", true),
			domainStep.NewRunStep("run", "true", false, "", true),
		}}, nil
	}}
	repo, err := runtime.NewTestable(ax, w, assembler, f.markInstalled, f.markUninstalled, f.markLastUsed, f.hasDependents, f.listArrows, func(context.Context) ([]domain.Namespace, error) { return nil, nil })
	require.NoError(t, err)
	shown := make(chan domainRuntime.ArrowRuntime, 1)
	repo.OnRuntimeProgressed(func(_ context.Context, rt domainRuntime.ArrowRuntime) { shown <- rt })
	require.NoError(t, repo.BeginInstall(context.Background(), testNs(), nil))
	held.events <- wizardPkg.Event{Kind: wizardPkg.EventKindStepStarted}
	held.events <- wizardPkg.Event{Kind: wizardPkg.EventKindStepProgress}

	pushed := <-shown

	read, err := repo.GetRuntime(context.Background(), testNs())
	require.NoError(t, err)
	stored, err := ax.Get(context.Background(), testNs().String())
	require.NoError(t, err)
	for _, rt := range []domainRuntime.ArrowRuntime{pushed, *read} {
		assert.Equal(t, download, rt.Execution.Steps[0].Download)
		assert.Nil(t, rt.Execution.Steps[1].Download)
	}
	assert.Nil(t, stored.Execution.Steps[0].Download)
	close(held.events)
	close(held.done)
}

func runningStep(
	step domainStep.Step,
) []domainRuntime.StepProgress {
	return []domainRuntime.StepProgress{{Status: domainRuntime.StepStatusRunning, Step: step}}
}

func TestProgress_OfAMethodBesideTheArrow_IsShownOnItsStep(
	t *testing.T,
) {
	fetch := runningStep(domainStep.NewFetchStep("fetch", "https://x/a", "a", "", "", true))
	program := runningStep(domainStep.NewRunStep("run", "serve", false, "", true))
	testCases := map[string]struct {
		own        []domainRuntime.StepProgress
		beside     *domainRuntime.Execution
		wantOwn    bool
		wantBeside bool
	}{
		"the method downloads":    {own: program, beside: &domainRuntime.Execution{ID: "beside", Steps: fetch}, wantBeside: true},
		"the arrow downloads":     {own: fetch, beside: &domainRuntime.Execution{ID: "beside", Steps: program}, wantOwn: true},
		"neither is at that step": {own: program},
	}
	for name, tc := range testCases {
		t.Run(name, func(
			t *testing.T,
		) {
			rows := newTestAsynxRuntime(t)
			run := &domainRuntime.Execution{ID: "own", Steps: tc.own, Beside: tc.beside}
			_, err := rows.Send(context.Background(), setRuntimeStateCmd{ns: testNs(), state: domain.ArrowStateRunning, exec: run})
			require.NoError(t, err)
			line := fns.NewLine()
			line.Join(testNs().String())
			f := catToFuncs(&runtimeMocks.MockArrow{})
			repo, err := runtime.NewTestable(rows, &mocks.Wizard{Line: line}, successAssembler(), f.markInstalled, f.markUninstalled, f.markLastUsed, f.hasDependents, f.listArrows, func(context.Context) ([]domain.Namespace, error) { return nil, nil })
			require.NoError(t, err)

			got, err := repo.GetRuntime(context.Background(), testNs())

			require.NoError(t, err)
			assert.Equal(t, tc.wantOwn, got.Execution.Steps[0].Download != nil)
			if tc.beside != nil {
				assert.Equal(t, tc.wantBeside, got.Execution.Beside.Steps[0].Download != nil)
			}
			stored, err := rows.Get(context.Background(), testNs().String())
			require.NoError(t, err)
			assert.Equal(t, *run, *stored.Execution)
		})
	}
}

func TestProgress_StepProgress_HasNoDownloadInItsStoredForm(
	t *testing.T,
) {
	step := domainRuntime.StepProgress{Step: domainStep.NewRunStep("run", "true", false, "", true)}
	without, err := json.Marshal(step)
	require.NoError(t, err)
	step.Download = &domainRuntime.Download{State: "loading"}

	with, err := json.Marshal(step)

	require.NoError(t, err)
	assert.Equal(t, string(without), string(with))
}

func TestDownload_ChangeAndCancel_ReachTheLine(
	t *testing.T,
) {
	line := fns.NewLine()
	line.Join(testNs().String())
	f := catToFuncs(&runtimeMocks.MockArrow{})
	repo, err := runtime.NewTestable(newTestAsynxRuntime(t), &mocks.Wizard{Line: line}, successAssembler(), f.markInstalled, f.markUninstalled, f.markLastUsed, f.hasDependents, f.listArrows, func(context.Context) ([]domain.Namespace, error) { return nil, nil })
	require.NoError(t, err)

	require.NoError(t, repo.ChangeDownload(testNs(), domainRuntime.DownloadChange{Paused: new(true)}))
	turn, _ := line.TurnOf(testNs().String())
	assert.Equal(t, fns.Turn{State: "paused"}, turn)
	require.NoError(t, repo.CancelDownload(testNs()))
	_, isInLine := line.TurnOf(testNs().String())
	assert.False(t, isInLine)

	require.ErrorIs(t, repo.ChangeDownload(testNs(), domainRuntime.DownloadChange{}), apperrors.ErrNotFound)
	require.ErrorIs(t, repo.CancelDownload(testNs()), apperrors.ErrNotFound)
}
