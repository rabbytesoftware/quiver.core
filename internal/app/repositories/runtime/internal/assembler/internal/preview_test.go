package assemblerinternal_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	assemblerinternal "github.com/rabbytesoftware/quiver.core/internal/app/repositories/runtime/internal/assembler/internal"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
	domainStep "github.com/rabbytesoftware/quiver.core/internal/domain/runtime/step"
	"github.com/rabbytesoftware/quiver.core/internal/mocks"
)

func TestVariables_Preview_RefusesWhatTheRunWouldMiss(
	t *testing.T,
) {
	given, stored := map[string]string{"TOKEN": "x"}, readyWith(map[string]string{"TOKEN": "x"})
	testCases := []struct {
		name     string
		declared domain.Variable
		command  string
		runtime  domainRuntime.ArrowRuntime
		user     map[string]string
		want     error
	}{
		{name: "a value that isn't given", declared: domain.Variable{Name: "TOKEN"}, command: "./login ${TOKEN}", want: apperrors.ErrMissingVariable},
		{name: "one that is given empty", declared: domain.Variable{Name: "TOKEN"}, command: "./login ${TOKEN}", user: map[string]string{"TOKEN": ""}, want: apperrors.ErrMissingVariable},
		{name: "one that only the last run was given", declared: domain.Variable{Name: "TOKEN"}, command: "./login ${TOKEN}", runtime: stored, want: apperrors.ErrMissingVariable},
		{name: "one that is given", declared: domain.Variable{Name: "TOKEN"}, command: "./login ${TOKEN}", user: given},
		{name: "one with a default", declared: domain.Variable{Name: "TOKEN", Default: "none"}, command: "./login ${TOKEN}"},
		{name: "one the steps don't use", declared: domain.Variable{Name: "TOKEN"}, command: "./login"},
		{name: "one that Quiver computes", declared: domain.Variable{Name: domain.VarRef}, command: "./login ${REF}"},
		{name: "one in a default, the outer name is set", declared: domain.Variable{Name: "TOKEN"}, command: "./login ${CACHE:-${TOKEN}}", user: map[string]string{"CACHE": "x"}},
		{name: "one in a default, the outer name isn't set", declared: domain.Variable{Name: "TOKEN"}, command: "./login ${CACHE:-${TOKEN}}", user: given},
		{name: "one in a default, neither is set", declared: domain.Variable{Name: "TOKEN"}, command: "./login ${CACHE:-${TOKEN}}"},
		{name: "one in the default of a default", declared: domain.Variable{Name: "TOKEN"}, command: "./login ${CACHE:-${HOME_DIR:-${TOKEN}}}"},
		{name: "one that is a port too", declared: domain.Variable{Name: "GAME_PORT"}, command: "./login ${GAME_PORT}"},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			arrow, nb := serverArrow(), &mocks.Netbridge{}
			arrow.Variables = []domain.Variable{tc.declared}
			steps := domainStep.StepList{domainStep.NewRunStep("login", tc.command, false, "", true)}
			arrow.Targets[domain.OSDarwinARM64] = domain.Target{Lifecycle: domain.TargetLifecycle{Update: steps}}
			runtimes := newTestAsynxRuntimeForVars(t)
			_, err := runtimes.Send(t.Context(), setRowCommand{ns: arrow.Namespace, row: tc.runtime})
			require.NoError(t, err)
			variables := assemblerinternal.NewVariables(testGetArrow(arrow), runtimes, nil, nb, nil, domain.OSDarwinARM64)

			_, checked := variables.Preview(t.Context(), arrow.Namespace, arrow, domain.MethodUpdate, steps, tc.user)
			_, assembled := variables.Resolve(t.Context(), arrow.Namespace, arrow, domain.MethodUpdate, steps, tc.user)

			require.ErrorIs(t, checked, tc.want)
			require.ErrorIs(t, assembled, tc.want, "the run itself says the same")
		})
	}
}

func TestVariables_Preview_NamesThePortsWithoutReservingThem(
	t *testing.T,
) {
	arrow, nb := serverArrow(), &mocks.Netbridge{}
	variables := assemblerinternal.NewVariables(testGetArrow(arrow), newTestAsynxRuntimeForVars(t), nil, nb, nil, domain.OSDarwinARM64)
	steps := arrow.Targets[domain.OSDarwinARM64].Lifecycle.Install

	vars, err := variables.Preview(t.Context(), arrow.Namespace, arrow, domain.MethodInstall, steps, map[string]string{"BACKUP_PORT": "7001"})

	require.NoError(t, err)
	assert.Equal(t, "25565", vars["GAME_PORT"])
	assert.Equal(t, "7001", vars["BACKUP_PORT"])
	assert.Empty(t, nb.Orders())
	assert.Len(t, nb.Previewed(), 1)
}
