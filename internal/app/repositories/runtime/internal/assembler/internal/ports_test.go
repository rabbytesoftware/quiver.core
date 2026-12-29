package assemblerinternal_test

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	appMocks "github.com/rabbytesoftware/quiver.core/internal/app/mocks"
	assemblerinternal "github.com/rabbytesoftware/quiver.core/internal/app/repositories/runtime/internal/assembler/internal"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/domain/methodports"
	"github.com/rabbytesoftware/quiver.core/internal/domain/netbridge"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
	domainStep "github.com/rabbytesoftware/quiver.core/internal/domain/runtime/step"
	"github.com/rabbytesoftware/quiver.core/internal/mocks"
)

func serverArrow() *domain.Arrow {
	return &domain.Arrow{
		Namespace: testNsForVars(),
		Netbridge: []netbridge.PortDef{
			{Name: "GAME_PORT", Protocol: netbridge.ProtocolTCP, Default: 25565, Required: true},
			{Name: "BACKUP_PORT", Protocol: netbridge.ProtocolUDP, Default: 7000},
		},
		Targets: map[domain.OS]domain.Target{domain.OSDarwinARM64: {
			Lifecycle: domain.TargetLifecycle{
				Install:   domainStep.StepList{domainStep.NewRunStep("write", "echo ${GAME_PORT} > port", false, "", true)},
				Execute:   domainStep.StepList{domainStep.NewRunStep("serve", "./serve", false, "", true)},
				Stop:      domainStep.StepList{domainStep.NewRunStep("stop", "./stop", false, "", true)},
				Uninstall: domainStep.StepList{domainStep.NewRunStep("forget", "./forget ${GAME_PORT}", false, "", true)},
			},
			Methods: map[string]domain.Method{
				"backup": {Steps: domainStep.StepList{domainStep.NewRunStep("send", "./send ${BACKUP_PORT}", false, "", true)}},
			},
		}},
	}
}

type setRowCommand struct {
	ns  domain.Namespace
	row domainRuntime.ArrowRuntime
}

func (c setRowCommand) AggregateID() string {
	return c.ns.String()
}

func (c setRowCommand) EventName() string {
	return "runtime.row_set." + c.ns.String()
}

func (c setRowCommand) ShouldSnapshot() bool {
	return true
}

func (c setRowCommand) Validate(
	_ *domainRuntime.ArrowRuntime,
) error {
	return nil
}

func (c setRowCommand) EmitEvent(
	_ *domainRuntime.ArrowRuntime,
) domainRuntime.ArrowRuntime {
	return c.row
}

func readyWith(
	stored map[string]string,
) domainRuntime.ArrowRuntime {
	return domainRuntime.ArrowRuntime{State: domain.ArrowStateReady, LastReturn: &domainRuntime.Return{Variables: stored}}
}

func TestVariables_Resolve_UnreadableRuns(
	t *testing.T,
) {
	unreadable := errors.New("disk gone")
	runtimes := &appMocks.AsynxRuntime{}
	runtimes.GetFn = func(context.Context, string) (domainRuntime.ArrowRuntime, error) {
		return domainRuntime.ArrowRuntime{}, unreadable
	}
	arrow, nb := serverArrow(), &mocks.Netbridge{}

	_, err := assemblerinternal.NewVariables(testGetArrow(arrow), runtimes, nil, nb, nil, domain.OSDarwinARM64).Resolve(
		t.Context(), arrow.Namespace, arrow, domain.MethodExecute, nil, nil,
	)

	require.ErrorIs(t, err, unreadable)
	assert.Empty(t, nb.Orders())
}

func variablesOf(
	t *testing.T,
	nb *mocks.Netbridge,
	row domainRuntime.ArrowRuntime,
) assemblerinternal.Variables {
	t.Helper()
	runtimes := newTestAsynxRuntimeForVars(t)
	_, err := runtimes.Send(t.Context(), setRowCommand{ns: testNsForVars(), row: row})
	require.NoError(t, err)
	return assemblerinternal.NewVariables(testGetArrow(serverArrow()), runtimes, nil, nb, nil, domain.OSDarwinARM64)
}

func TestVariables_Resolve_OrdersThePortsAndTellsTheirNumbers(
	t *testing.T,
) {
	nb := &mocks.Netbridge{HandOut: map[string]string{"GAME_PORT": "40000"}}
	arrow, row := serverArrow(), readyWith(map[string]string{"GAME_PORT": "9000", "BACKUP_PORT": "7100", "MODE": "hard"})
	chosen := map[string]string{"LEVEL": "3"}

	vars, err := variablesOf(t, nb, row).Resolve(t.Context(), arrow.Namespace, arrow, domain.MethodExecute, nil, chosen)

	require.NoError(t, err)
	assert.Equal(t, "40000", vars["GAME_PORT"])
	assert.NotContains(t, vars, "BACKUP_PORT", "a number nothing holds is not told")
	assert.Equal(t, []string{"hard", "3"}, []string{vars["MODE"], vars["LEVEL"]})
	want := methodports.PortOrder(*arrow, arrow.Targets[domain.OSDarwinARM64], domain.MethodExecute, row)
	want.Owner, want.Chosen, want.Stored = arrow.Namespace.String(), chosen, row.LastReturn.Variables
	assert.Equal(t, []netbridge.PortOrder{want}, nb.Orders())
}

func TestVariables_Resolve_PortsRefused(
	t *testing.T,
) {
	refused := errors.New("no port is free")
	testCases := []struct {
		name string
		err  error
		want error
		text string
	}{
		{name: "a number that is taken", err: &netbridge.PortTakenError{Name: "GAME_PORT", Number: 9001}, want: apperrors.ErrPortTaken, text: "port 9001 is already in use"},
		{name: "a value that is no number", err: &netbridge.InvalidNumberError{Name: "GAME_PORT", Value: "x"}, want: apperrors.ErrInvalidConfig, text: `invalid config: GAME_PORT must be a port number from 1 to 65535, not "x"`},
		{name: "anything else", err: refused, want: refused, text: "no port is free"},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			arrow, variables := serverArrow(), variablesOf(t, &mocks.Netbridge{ReserveErr: tc.err}, readyWith(nil))

			_, resolved := variables.Resolve(t.Context(), arrow.Namespace, arrow, domain.MethodExecute, nil, nil)
			_, previewed := variables.Preview(t.Context(), arrow.Namespace, arrow, domain.MethodExecute, nil, nil)

			require.ErrorIs(t, resolved, tc.want)
			require.EqualError(t, resolved, tc.text)
			require.EqualError(t, previewed, tc.text)
		})
	}
}
