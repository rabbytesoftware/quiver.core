package assemblerinternal_test

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	appMocks "github.com/rabbytesoftware/quiver.core/internal/app/mocks"
	assemblerinternal "github.com/rabbytesoftware/quiver.core/internal/app/repositories/runtime/internal/assembler/internal"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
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

func resolvePorts(
	t *testing.T,
	nb assemblerinternal.Ports,
	method string,
	row domainRuntime.ArrowRuntime,
	userVars map[string]string,
) (map[string]string, error) {
	t.Helper()
	arrow := serverArrow()
	runtimes := newTestAsynxRuntimeForVars(t)
	_, err := runtimes.Send(context.Background(), setRowCommand{ns: arrow.Namespace, row: row})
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
			want: []netbridge.PortRequest{{Name: "GAME_PORT", Protocol: netbridge.ProtocolTCP, Preferred: 9000, Chosen: 9001}},
		},
		{
			name: "also one the method doesn't use, when the caller gives it a number", method: domain.MethodExecute,
			user: map[string]string{"BACKUP_PORT": "7001"},
			want: []netbridge.PortRequest{
				{Name: "GAME_PORT", Protocol: netbridge.ProtocolTCP, Preferred: 25565},
				{Name: "BACKUP_PORT", Protocol: netbridge.ProtocolUDP, Preferred: 7000, Chosen: 7001},
			},
		},
		{
			name: "without a number, when the caller leaves it empty", method: domain.MethodExecute,
			user: map[string]string{"GAME_PORT": ""},
			want: []netbridge.PortRequest{{Name: "GAME_PORT", Protocol: netbridge.ProtocolTCP, Preferred: 25565}},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			nb := &mocks.Netbridge{}

			_, err := resolvePorts(t, nb, tc.method, readyWith(tc.stored), tc.user)

			require.NoError(t, err)
			assert.Equal(t, tc.want, nb.Requests())
		})
	}
}

func TestVariables_Resolve_TheReservedNumberIsTheOneStepsGet(
	t *testing.T,
) {
	nb := &mocks.Netbridge{HandOut: map[string]int{"GAME_PORT": 40000}}

	got, err := resolvePorts(t, nb, domain.MethodExecute, readyWith(map[string]string{"GAME_PORT": "9000"}), nil)

	require.NoError(t, err)
	assert.Equal(t, map[string]string{"GAME_PORT": "40000", "BACKUP_PORT": ""}, got)
}

func TestVariables_Resolve_TheNumberToldIsTheNumberHeld(
	t *testing.T,
) {
	running := func(method string) *domainRuntime.Execution { return &domainRuntime.Execution{Method: method} }
	testCases := []struct {
		name   string
		state  domain.ArrowState
		run    *domainRuntime.Execution
		method string
		want   map[string]string
	}{
		{name: "not running, so the reservation moves", state: domain.ArrowStateReady, method: domain.MethodExecute, want: map[string]string{"GAME_PORT": "9100", "BACKUP_PORT": "7100"}},
		{name: "a new version is there", state: domain.ArrowStateOutdated, method: domain.MethodExecute, want: map[string]string{"GAME_PORT": "9100", "BACKUP_PORT": "7100"}},
		{name: "beside the program", state: domain.ArrowStateRunning, run: running(domain.MethodExecute), method: "backup", want: map[string]string{"GAME_PORT": "9000", "BACKUP_PORT": "7100"}},
		{name: "beside a program that survived Core", state: domain.ArrowStateDetached, method: "backup", want: map[string]string{"GAME_PORT": "9000", "BACKUP_PORT": "7100"}},
		{name: "again in the run that has them", state: domain.ArrowStateRunning, run: running("backup"), method: "backup", want: map[string]string{"GAME_PORT": "9000", "BACKUP_PORT": "7000"}},
		{name: "while it stops", state: domain.ArrowStateStopping, run: running(domain.MethodStop), method: domain.MethodStop, want: map[string]string{"GAME_PORT": "9000", "BACKUP_PORT": "7000"}},
		{name: "when it is uninstalled", state: domain.ArrowStateReady, method: domain.MethodUninstall, want: map[string]string{"GAME_PORT": "9000", "BACKUP_PORT": "7000"}},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			nb := &mocks.Netbridge{}
			require.NoError(t, nb.Reserve(t.Context(), testNsForVars().String(), []netbridge.PortRequest{
				{Name: "GAME_PORT", Protocol: netbridge.ProtocolTCP, Preferred: 9000},
				{Name: "BACKUP_PORT", Protocol: netbridge.ProtocolUDP, Preferred: 7000},
			}))

			told, err := resolvePorts(t, nb, tc.method, domainRuntime.ArrowRuntime{State: tc.state, Execution: tc.run},
				map[string]string{"GAME_PORT": "9100", "BACKUP_PORT": "7100"})

			require.NoError(t, err)
			assert.Equal(t, tc.want, told)
			assert.Equal(t, tc.want, heldBy(t, nb, testNsForVars()))
		})
	}
}

func heldBy(
	t *testing.T,
	nb *mocks.Netbridge,
	ns domain.Namespace,
) map[string]string {
	t.Helper()
	held, err := nb.Ports(t.Context(), ns.String())
	require.NoError(t, err)
	numbers := make(map[string]string)
	for _, port := range held {
		numbers[port.Name] = strconv.Itoa(port.Number)
	}
	return numbers
}

func TestVariables_Resolve_ANumberThatCannotBeHad(
	t *testing.T,
) {
	for _, name := range []string{"GAME_PORT", "BACKUP_PORT"} {
		t.Run(name, func(t *testing.T) {
			_, err := resolvePorts(t, &mocks.Netbridge{Taken: []int{9001}}, "backup", readyWith(nil), map[string]string{name: "9001"})

			taken, isTaken := errors.AsType[*apperrors.PortTakenError](err)
			require.True(t, isTaken, "%v", err)
			assert.Equal(t, apperrors.NewPortTaken(name, 9001), taken)
		})
	}
}

func TestVariables_Resolve_ANumberTheRouterHasNotClosedYet(
	t *testing.T,
) {
	refusal := &netbridge.PortTakenError{Name: "BACKUP_PORT", Number: 7001, NotClosedYet: true}
	nb := &mocks.Netbridge{ReserveErr: refusal}
	chosen := map[string]string{"BACKUP_PORT": "7001"}

	_, err := resolvePorts(t, nb, "backup", readyWith(nil), chosen)

	taken, isTaken := errors.AsType[*apperrors.PortTakenError](err)
	require.True(t, isTaken, "%v", err)
	assert.Equal(t, apperrors.NewPortNotClosedYet("BACKUP_PORT", 7001), taken)
}

func TestVariables_Resolve_AHeldNumberThatAnotherProgramHasNow(
	t *testing.T,
) {
	testCases := []struct {
		method string
		want   map[string]string
		taken  *apperrors.PortTakenError
	}{
		{method: domain.MethodExecute, taken: apperrors.NewPortTaken("GAME_PORT", 9000)},
		{method: domain.MethodUninstall, want: map[string]string{"GAME_PORT": "9000", "BACKUP_PORT": ""}},
	}
	for _, tc := range testCases {
		t.Run(tc.method, func(t *testing.T) {
			nb := &mocks.Netbridge{}
			require.NoError(t, nb.Reserve(t.Context(), testNsForVars().String(), []netbridge.PortRequest{{Name: "GAME_PORT", Preferred: 9000}}))
			nb.Taken = []int{9000}

			told, err := resolvePorts(t, nb, tc.method, readyWith(nil), nil)

			taken, _ := errors.AsType[*apperrors.PortTakenError](err)
			assert.Equal(t, tc.taken, taken)
			assert.Equal(t, tc.want, told)
		})
	}
}

func TestVariables_Resolve_BesideARunningArrowItsOwnNumberIsNeverRefused(
	t *testing.T,
) {
	testCases := []struct {
		name   string
		state  domain.ArrowState
		chosen string
		want   string
		taken  *apperrors.PortTakenError
	}{
		{name: "nothing given", state: domain.ArrowStateRunning, want: "7000"},
		{name: "the same number given", state: domain.ArrowStateRunning, chosen: "7000", want: "7000"},
		{name: "another number given", state: domain.ArrowStateRunning, chosen: "7100", want: "7100"},
		{name: "beside a program that survived Core", state: domain.ArrowStateDetached, want: "7000"},
		{name: "not running", state: domain.ArrowStateReady, taken: apperrors.NewPortTaken("BACKUP_PORT", 7000)},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			nb := &mocks.Netbridge{}
			require.NoError(t, nb.Reserve(t.Context(), testNsForVars().String(), []netbridge.PortRequest{{Name: "BACKUP_PORT", Preferred: 7000}}))
			nb.Taken = []int{7000}

			told, err := resolvePorts(t, nb, "backup", domainRuntime.ArrowRuntime{State: tc.state}, map[string]string{"BACKUP_PORT": tc.chosen})

			taken, _ := errors.AsType[*apperrors.PortTakenError](err)
			assert.Equal(t, tc.taken, taken)
			assert.Equal(t, tc.want, told["BACKUP_PORT"])
		})
	}
}

func TestVariables_Resolve_TheManifestChangedUnderARunningArrow_ItsOpenPortStays(
	t *testing.T,
) {
	nb := &mocks.Netbridge{}
	require.NoError(t, nb.Reserve(t.Context(), testNsForVars().String(), []netbridge.PortRequest{{Name: "BACKUP_PORT", Preferred: 7000}}))
	running := domainRuntime.ArrowRuntime{
		State:     domain.ArrowStateRunning,
		Execution: &domainRuntime.Execution{Method: domain.MethodExecute, Ports: []string{"BACKUP_PORT"}},
	}

	told, err := resolvePorts(t, nb, "backup", running, map[string]string{"BACKUP_PORT": "7100"})

	require.NoError(t, err)
	assert.Equal(t, "7000", told["BACKUP_PORT"])
}

func TestVariables_Resolve_ANumberThatIsNone(
	t *testing.T,
) {
	for _, value := range []string{"minecraft", "0", "-1", "65536"} {
		t.Run(value, func(t *testing.T) {
			nb := &mocks.Netbridge{}

			_, err := resolvePorts(t, nb, domain.MethodExecute, readyWith(nil), map[string]string{"GAME_PORT": value})

			require.ErrorIs(t, err, apperrors.ErrInvalidConfig)
			assert.EqualError(t, err, fmt.Sprintf("invalid config: GAME_PORT must be a port number from 1 to 65535, not %q", value))
			assert.Empty(t, nb.Requests())
		})
	}
}

func TestVariables_Resolve_APortWithoutAReservationIsNotTold(
	t *testing.T,
) {
	told, err := resolvePorts(t, &mocks.Netbridge{}, domain.MethodStop, readyWith(map[string]string{"GAME_PORT": "9000"}), nil)

	require.NoError(t, err)
	assert.Equal(t, map[string]string{"GAME_PORT": "", "BACKUP_PORT": ""}, told)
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
	assert.Empty(t, nb.Requests())
}

func TestVariables_Resolve_AMethodSeesThePortsReservedBefore(
	t *testing.T,
) {
	nb := &mocks.Netbridge{}
	require.NoError(t, nb.Reserve(context.Background(), testNsForVars().String(), []netbridge.PortRequest{
		{Name: "GAME_PORT", Preferred: 9000}, {Name: "NO_LONGER_DECLARED", Preferred: 9001},
	}))

	got, err := resolvePorts(t, nb, "backup", readyWith(nil), nil)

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
			_, err := resolvePorts(t, tc.nb, tc.method, readyWith(nil), nil)

			require.ErrorIs(t, err, tc.wantErr)
		})
	}
}

func TestVariables_Resolve_APortOfAnyRunThatGoesOnIsNeverMoved(
	t *testing.T,
) {
	backup := &domainRuntime.Execution{Method: "backup"}
	testCases := map[string]domainRuntime.ArrowRuntime{
		"a method beside the arrow":              {State: domain.ArrowStateRunning, SideRun: backup},
		"a method beside an arrow that is ready": {State: domain.ArrowStateReady, SideRun: backup},
		"a method that is being stopped": {
			State:     domain.ArrowStateStopping,
			Execution: &domainRuntime.Execution{Method: domain.MethodStop, Stops: backup},
		},
	}
	for name, row := range testCases {
		t.Run(name, func(
			t *testing.T,
		) {
			nb := &mocks.Netbridge{}
			held := []netbridge.PortRequest{{Name: "BACKUP_PORT", Preferred: 7000}}
			require.NoError(t, nb.Reserve(t.Context(), testNsForVars().String(), held))
			nb.Taken = []int{7000}

			told, err := resolvePorts(t, nb, domain.MethodExecute, row, map[string]string{"BACKUP_PORT": "7100"})

			require.NoError(t, err)
			assert.Equal(t, "7000", told["BACKUP_PORT"])
		})
	}
}
