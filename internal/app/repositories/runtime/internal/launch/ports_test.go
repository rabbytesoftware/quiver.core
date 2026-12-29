package launch_test

import (
	"context"
	"testing"

	"github.com/char2cs/asynx"
	asynxModels "github.com/char2cs/asynx/models"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/runtime/internal/assembler"
	runtimecmds "github.com/rabbytesoftware/quiver.core/internal/app/repositories/runtime/internal/commands"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/runtime/internal/launch"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/domain/netbridge"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
	domainStep "github.com/rabbytesoftware/quiver.core/internal/domain/runtime/step"
	"github.com/rabbytesoftware/quiver.core/internal/mocks"
)

const (
	backupMethod = "backup"
	reloadMethod = "reload"
)

type portCore struct {
	launch.Launch
	t         *testing.T
	runtimes  asynx.Asynx[domainRuntime.ArrowRuntime]
	netbridge *mocks.Netbridge
}

func running(
	command string,
) domainStep.StepList {
	return domainStep.StepList{domainStep.NewRunStep("run", command, false, "", true)}
}

func gameServer() *domain.Arrow {
	return &domain.Arrow{
		Namespace: testNs(),
		Variables: []domain.Variable{{Name: "TOKEN"}},
		Netbridge: []netbridge.PortDef{
			{Name: "GAME_PORT", Protocol: netbridge.ProtocolTCP, Default: 25565, Required: true},
		},
		Targets: map[domain.OS]domain.Target{domain.OSLinuxAMD64: {
			Lifecycle: domain.TargetLifecycle{
				Install:   running("unpack"),
				Update:    running("unpack again"),
				Execute:   running("serve ${GAME_PORT}"),
				Stop:      running("quit"),
				Uninstall: running("clean"),
			},
			Methods: map[string]domain.Method{backupMethod: {
				AvailableIn: []domain.ArrowState{domain.ArrowStateReady},
				Steps:       running("send ${TOKEN} ${GAME_PORT}"),
			}},
		}},
	}
}

func startPortCore(
	t *testing.T,
	arrow *domain.Arrow,
) *portCore {
	t.Helper()
	getArrow := func(context.Context, domain.Namespace) (*domain.Arrow, error) { return arrow, nil }
	runtimes := newTestAsynxRuntime(t)
	bridge := &mocks.Netbridge{AllocatePort: 25565}
	planner := assembler.New(getArrow, getArrow, runtimes, nil, bridge, nil, domain.OSLinuxAMD64, nil)
	runtimeOf := func(ctx context.Context, ns domain.Namespace) (*domainRuntime.ArrowRuntime, error) {
		row, err := runtimes.Get(ctx, ns.String())
		return &row, err
	}
	return &portCore{
		Launch:    launch.New(runtimes, planner, runtimeOf),
		t:         t,
		runtimes:  runtimes,
		netbridge: bridge,
	}
}

func (c *portCore) send(
	command asynxModels.Command[domainRuntime.ArrowRuntime],
) {
	c.t.Helper()
	_, err := c.runtimes.Send(context.Background(), command)
	require.NoError(c.t, err)
}

func (c *portCore) execution() *domainRuntime.Execution {
	c.t.Helper()
	row, err := c.runtimes.Get(context.Background(), testNs().String())
	require.NoError(c.t, err)
	return row.Execution
}

func (c *portCore) end() {
	c.t.Helper()
	c.send(runtimecmds.EndExecution{
		Namespace:   testNs(),
		ExecutionID: c.execution().ID,
		Outcome:     domainRuntime.ExecutionOutcomeSuccess,
	})
}

func (c *portCore) install() {
	c.t.Helper()
	require.NoError(c.t, c.BeginInstall(context.Background(), testNs(), nil))
	c.end()
}

func (c *portCore) run() {
	c.t.Helper()
	require.NoError(c.t, c.BeginExecution(context.Background(), testNs(), domain.MethodExecute, nil))
}

func (c *portCore) stop() {
	c.t.Helper()
	require.NoError(c.t, c.BeginStop(context.Background(), testNs()))
	c.end()
}

func TestPorts_AnInstallThatDoesNotUseOne_AsksForNone(
	t *testing.T,
) {
	core := startPortCore(t, gameServer())

	require.NoError(t, core.BeginInstall(context.Background(), testNs(), nil))

	assert.Zero(t, core.netbridge.AllocateCalls)
	assert.NotContains(t, core.execution().Variables, "GAME_PORT")
}

func TestPorts_TheFirstRunAsks_AndEveryLaterOneHasTheSameNumber(
	t *testing.T,
) {
	testCases := []struct {
		name  string
		leave func(core *portCore)
	}{
		{name: "after a stop that doesn't use it", leave: (*portCore).stop},
		{name: "after it ended by itself", leave: (*portCore).end},
		{name: "after it was cut off", leave: func(core *portCore) {
			core.send(runtimecmds.RecoverInterrupted{Namespace: testNs()})
		}},
		{name: "after Core lost sight of the program", leave: func(core *portCore) {
			core.send(runtimecmds.RecordDetached{Namespace: testNs()})
			core.stop()
		}},
		{name: "after a reinstall", leave: func(core *portCore) {
			core.stop()
			require.NoError(core.t, core.BeginUninstall(context.Background(), testNs(), nil))
			core.end()
			core.install()
		}},
		{name: "after an update", leave: func(core *portCore) {
			core.stop()
			require.NoError(core.t, core.BeginUpdate(context.Background(), testNs(), nil, "v2.0.0"))
			core.end()
		}},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			core := startPortCore(t, gameServer())
			core.install()
			core.run()
			require.Equal(t, "25565", core.execution().Variables["GAME_PORT"])
			core.netbridge.AllocatePort = 49152

			tc.leave(core)
			core.run()

			assert.Equal(t, "25565", core.execution().Variables["GAME_PORT"])
			assert.Equal(t, 1, core.netbridge.AllocateCalls)
		})
	}
}

func TestPorts_AStopThatUsesOne_HasTheNumberOfTheRun(
	t *testing.T,
) {
	arrow := gameServer()
	target := arrow.Targets[domain.OSLinuxAMD64]
	target.Lifecycle.Stop = running("quit ${GAME_PORT}")
	arrow.Targets[domain.OSLinuxAMD64] = target
	core := startPortCore(t, arrow)
	core.install()
	core.run()
	core.netbridge.AllocatePort = 49152

	require.NoError(t, core.BeginStop(context.Background(), testNs()))

	assert.Equal(t, "25565", core.execution().Variables["GAME_PORT"])
	assert.Equal(t, 1, core.netbridge.AllocateCalls)
}

func withReload(
	command string,
) *domain.Arrow {
	arrow := gameServer()
	arrow.Netbridge = append(arrow.Netbridge, netbridge.PortDef{Name: "QUERY_PORT", Protocol: netbridge.ProtocolTCP, Default: 27015, Required: true})
	arrow.Targets[domain.OSLinuxAMD64].Methods[reloadMethod] = domain.Method{
		AvailableIn: []domain.ArrowState{domain.ArrowStateRunning},
		Steps:       running(command),
	}
	return arrow
}

func (c *portCore) reload() error {
	return c.BeginExecution(context.Background(), testNs(), reloadMethod, nil)
}

func TestPorts_AMethodBesideTheArrow_HasTheNumberOfTheRun(
	t *testing.T,
) {
	core := startPortCore(t, withReload("reload ${GAME_PORT}"))
	core.install()
	core.run()
	core.netbridge.AllocatePort = 49152

	require.NoError(t, core.reload())

	assert.Equal(t, "25565", core.execution().Beside.Variables["GAME_PORT"])
	assert.NotContains(t, core.execution().Beside.Variables, "QUERY_PORT")
	assert.Equal(t, 1, core.netbridge.AllocateCalls)
}

func TestPorts_APortOnlyAMethodBesideTheArrowUses_IsKept(
	t *testing.T,
) {
	testCases := []struct {
		name  string
		leave func(core *portCore)
	}{
		{name: "after the arrow was stopped", leave: (*portCore).stop},
		{name: "after the arrow ended by itself", leave: (*portCore).end},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			core := startPortCore(t, withReload("query ${QUERY_PORT}"))
			core.install()
			core.run()
			core.netbridge.AllocatePort = 27015
			require.NoError(t, core.reload())
			require.Equal(t, "27015", core.execution().Beside.Variables["QUERY_PORT"])
			core.netbridge.AllocatePort = 49152

			tc.leave(core)
			core.run()
			require.NoError(t, core.reload())

			assert.Equal(t, "27015", core.execution().Beside.Variables["QUERY_PORT"])
			assert.Equal(t, 2, core.netbridge.AllocateCalls)
		})
	}
}

func TestPorts_ARefusedMethodBesideTheArrow_HasNotAsked(
	t *testing.T,
) {
	testCases := []struct {
		name  string
		steps domainStep.StepList
		busy  bool
	}{
		{name: "another one runs", steps: running("query ${QUERY_PORT}"), busy: true},
		{name: "it has an interface", steps: domainStep.StepList{
			domainStep.NewRunStep("serve", "serve ${QUERY_PORT}", false, "", true).WithUI(domainStep.UIOptions{Static: "site"}),
		}},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			arrow := withReload("reload")
			core := startPortCore(t, arrow)
			core.install()
			core.run()
			if tc.busy {
				require.NoError(t, core.reload())
			}
			asked := core.netbridge.AllocateCalls
			method := arrow.Targets[domain.OSLinuxAMD64].Methods[reloadMethod]
			method.Steps = tc.steps
			arrow.Targets[domain.OSLinuxAMD64].Methods[reloadMethod] = method

			require.ErrorIs(t, core.reload(), apperrors.ErrStateViolation)
			assert.Equal(t, asked, core.netbridge.AllocateCalls)
		})
	}
}

func usingItsPortEverywhere() *domain.Arrow {
	arrow := gameServer()
	uses := running("use ${GAME_PORT}")
	arrow.Targets[domain.OSLinuxAMD64] = domain.Target{
		Lifecycle: domain.TargetLifecycle{Install: uses, Update: uses, Execute: uses, Stop: uses, Uninstall: uses},
		Methods:   arrow.Targets[domain.OSLinuxAMD64].Methods,
	}
	return arrow
}

func TestPorts_ARefusedRun_HasNotAsked(
	t *testing.T,
) {
	token := map[string]string{"TOKEN": "secret"}
	testCases := []struct {
		name  string
		state domain.ArrowState
		begin func(core *portCore) error
		want  error
	}{
		{
			name: "a value is missing", state: domain.ArrowStateReady, want: apperrors.ErrMissingVariable,
			begin: func(core *portCore) error {
				return core.BeginExecution(context.Background(), testNs(), backupMethod, nil)
			},
		},
		{
			name: "the method isn't available now", state: domain.ArrowStateDetached, want: apperrors.ErrStateViolation,
			begin: func(core *portCore) error {
				return core.BeginExecution(context.Background(), testNs(), backupMethod, token)
			},
		},
		{
			name: "a value is missing and the method isn't available", state: domain.ArrowStateDetached, want: apperrors.ErrMissingVariable,
			begin: func(core *portCore) error {
				return core.BeginExecution(context.Background(), testNs(), backupMethod, nil)
			},
		},
		{
			name: "it was never installed", want: apperrors.ErrStateViolation,
			begin: func(core *portCore) error {
				return core.BeginExecution(context.Background(), testNs(), domain.MethodExecute, nil)
			},
		},
		{
			name: "it is installed already", state: domain.ArrowStateReady, want: apperrors.ErrStateViolation,
			begin: func(core *portCore) error { return core.BeginInstall(context.Background(), testNs(), nil) },
		},
		{
			name: "there is nothing to stop", state: domain.ArrowStateReady, want: apperrors.ErrStateViolation,
			begin: func(core *portCore) error { return core.BeginStop(context.Background(), testNs()) },
		},
		{
			name: "it can't be uninstalled now", state: domain.ArrowStateDetached, want: apperrors.ErrStateViolation,
			begin: func(core *portCore) error { return core.BeginUninstall(context.Background(), testNs(), nil) },
		},
		{
			name: "it can't be updated now", state: domain.ArrowStateDetached, want: apperrors.ErrStateViolation,
			begin: func(core *portCore) error {
				return core.BeginUpdate(context.Background(), testNs(), nil, "v2.0.0")
			},
		},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			core := startPortCore(t, usingItsPortEverywhere())
			if tc.state != "" {
				core.send(setRuntimeStateCmd{ns: testNs(), state: tc.state})
			}

			require.ErrorIs(t, tc.begin(core), tc.want)
			assert.Zero(t, core.netbridge.AllocateCalls)
		})
	}
}
