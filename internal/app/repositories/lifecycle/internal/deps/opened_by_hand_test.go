package deps

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rabbytesoftware/quiver.core/internal/app/models"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/mocks"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

func openedByHand(
	_ context.Context,
	ns domain.Namespace,
) (*domainRuntime.ArrowRuntime, error) {
	run := &domainRuntime.Execution{Method: domain.MethodExecute, PID: 7}
	return &domainRuntime.ArrowRuntime{Ref: ns, State: domain.ArrowStateRunning, Execution: run}, nil
}

func TestOpenedByHand_IsNeverStoppedForAnotherVerb(
	t *testing.T,
) {
	const owner, needed = domain.Namespace("test/owner@v1"), domain.Namespace("test/needed@v1")
	arrow := &mocks.MockArrow{GetFn: func(_ context.Context, ns domain.Namespace) (*domain.Arrow, error) {
		return &domain.Arrow{Namespace: ns}, nil
	}}
	graph := &mocks.MockGraph{ResolveFn: func(context.Context, domain.Namespace) (models.Plan, error) {
		return models.Plan{{Namespace: needed, Type: domain.ToolDep}}, nil
	}}
	ended := domainRuntime.ArrowRuntime{Ref: owner, State: domain.ArrowStateAbsent, LastReturn: &domainRuntime.Return{Method: domain.MethodUninstall}}
	testCases := []struct {
		name            string
		ask             func(t *testing.T, uc *harness)
		wantUninstalled bool
	}{
		{name: "an update", ask: func(t *testing.T, uc *harness) { require.NoError(t, uc.deps.StopIfRunning(t.Context(), needed)) }},
		{name: "a dependency nobody needs now", ask: func(t *testing.T, uc *harness) { uc.onRuntimeEnded(t.Context(), ended) }, wantUninstalled: true},
		{name: "a dependency an update drops", ask: func(t *testing.T, uc *harness) { require.NoError(t, uc.deps.retireRemovedDep(t.Context(), needed)) }, wantUninstalled: true},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			stopped, uninstalled := false, false
			runtime := &mocks.MockRuntime{
				GetRuntimeFn: openedByHand,
				BeginStopFn: func(context.Context, domain.Namespace) error {
					stopped = true
					return nil
				},
				BeginUninstallFn: func(context.Context, domain.Namespace, map[string]string) error {
					uninstalled = true
					return nil
				},
			}

			tc.ask(t, newUC(arrow, runtime, graph))

			assert.False(t, stopped)
			assert.Equal(t, tc.wantUninstalled, uninstalled)
		})
	}
}

func TestOpenedByHand_AParentAndItsExtensions_AreUninstalledWithoutAStop(
	t *testing.T,
) {
	f := &family{placed: []domain.Namespace{themeNs}, states: map[domain.Namespace]domain.ArrowState{
		parentNs: domain.ArrowStateRunning, themeNs: domain.ArrowStateRunning,
	}}
	h := f.harness()
	h.deps.runtime.(*mocks.MockRuntime).GetRuntimeFn = openedByHand

	require.NoError(t, h.Uninstall(t.Context(), parentNs, nil))

	assert.Equal(t, []domain.Namespace{themeNs, parentNs}, f.uninstalled)
	assert.Empty(t, f.stopped)
}
