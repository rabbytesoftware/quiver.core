package assemblerinternal_test

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	assemblerinternal "github.com/rabbytesoftware/quiver.core/internal/app/repositories/runtime/internal/assembler/internal"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/domain/netbridge"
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
				Install: domainStep.StepList{domainStep.NewRunStep("write", "echo ${GAME_PORT} > port", false, "", true)},
				Execute: domainStep.StepList{domainStep.NewRunStep("serve", "./serve", false, "", true)},
				Stop:    domainStep.StepList{domainStep.NewRunStep("stop", "./stop", false, "", true)},
			},
			Methods: map[string]domain.Method{
				"backup": {Steps: domainStep.StepList{domainStep.NewRunStep("send", "./send ${BACKUP_PORT}", false, "", true)}},
			},
		}},
	}
}

func resolvePorts(
	t *testing.T,
	nb assemblerinternal.Ports,
	method string,
	stored map[string]string,
	userVars map[string]string,
) (map[string]string, error) {
	t.Helper()
	arrow := serverArrow()
	runtimes := newTestAsynxRuntimeForVars(t)
	_, err := runtimes.Send(context.Background(), &setStoredVarsCommand{ns: arrow.Namespace, storedVars: stored})
	require.NoError(t, err)
	vars, err := assemblerinternal.NewVariables(testGetArrow(arrow), runtimes, nil, nb, nil, domain.OSDarwinARM64).Resolve(
		context.Background(), arrow.Namespace, arrow, method, nil, userVars,
	)
	if err != nil {
		return nil, err
	}
	numbers := make(map[string]string)
	for _, port := range arrow.Netbridge {
		numbers[port.Name] = vars[port.Name]
	}
	return numbers, nil
}

func TestVariables_Resolve_ReservesWhatTheMethodUses(
	t *testing.T,
) {
	testCases := []struct {
		name   string
		method string
		stored map[string]string
		user   map[string]string
		want   []netbridge.PortRequest
	}{
		{
			name: "the program's ports", method: domain.MethodExecute,
			want: []netbridge.PortRequest{{Name: "GAME_PORT", Protocol: netbridge.ProtocolTCP, Preferred: 25565}},
		},
		{
			name: "the ports an install writes down", method: domain.MethodInstall,
			want: []netbridge.PortRequest{{Name: "GAME_PORT", Protocol: netbridge.ProtocolTCP, Preferred: 25565}},
		},
		{
			name: "the ports of a custom method", method: "backup",
			want: []netbridge.PortRequest{{Name: "BACKUP_PORT", Protocol: netbridge.ProtocolUDP, Preferred: 7000}},
		},
		{name: "none for a method that names none", method: domain.MethodStop},
		{
			name: "again, with the number an earlier run had", method: domain.MethodExecute,
			stored: map[string]string{"GAME_PORT": "9000"},
			want:   []netbridge.PortRequest{{Name: "GAME_PORT", Protocol: netbridge.ProtocolTCP, Preferred: 9000}},
		},
		{
			name: "with the number the caller asks for", method: domain.MethodExecute,
			stored: map[string]string{"GAME_PORT": "9000"}, user: map[string]string{"GAME_PORT": "9001"},
			want: []netbridge.PortRequest{{Name: "GAME_PORT", Protocol: netbridge.ProtocolTCP, Preferred: 9001}},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			nb := &mocks.Netbridge{}

			_, err := resolvePorts(t, nb, tc.method, tc.stored, tc.user)

			require.NoError(t, err)
			assert.Equal(t, tc.want, nb.Requests())
		})
	}
}

func TestVariables_Resolve_TheReservedNumberIsTheOneStepsGet(
	t *testing.T,
) {
	nb := &mocks.Netbridge{HandOut: map[string]int{"GAME_PORT": 40000}}

	got, err := resolvePorts(t, nb, domain.MethodExecute, map[string]string{"GAME_PORT": "9000"}, nil)

	require.NoError(t, err)
	assert.Equal(t, map[string]string{"GAME_PORT": "40000", "BACKUP_PORT": ""}, got)
}

func TestVariables_Resolve_AMethodSeesThePortsReservedBefore(
	t *testing.T,
) {
	nb := &mocks.Netbridge{}
	require.NoError(t, nb.Reserve(context.Background(), testNsForVars().String(), []netbridge.PortRequest{
		{Name: "GAME_PORT", Preferred: 9000}, {Name: "NO_LONGER_DECLARED", Preferred: 9001},
	}))

	got, err := resolvePorts(t, nb, "backup", nil, nil)

	require.NoError(t, err)
	assert.Equal(t, map[string]string{"GAME_PORT": "9000", "BACKUP_PORT": "7000"}, got)
}

func TestVariables_Resolve_PortsRefused(
	t *testing.T,
) {
	refused := errors.New("no port is free")
	testCases := []struct {
		name    string
		nb      *mocks.Netbridge
		method  string
		wantErr error
	}{
		{name: "a required one ends the run", nb: &mocks.Netbridge{ReserveErr: refused}, method: domain.MethodExecute, wantErr: refused},
		{name: "an optional one is left out", nb: &mocks.Netbridge{ReserveErr: refused}, method: "backup"},
		{name: "unreadable reservations end the run", nb: &mocks.Netbridge{PortsErr: refused}, method: "backup", wantErr: refused},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := resolvePorts(t, tc.nb, tc.method, nil, nil)

			require.ErrorIs(t, err, tc.wantErr)
		})
	}
}
