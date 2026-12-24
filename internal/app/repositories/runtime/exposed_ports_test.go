package runtime_test

import (
	"context"
	"testing"
	"time"

	"github.com/char2cs/asynx"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rabbytesoftware/quiver.core/internal/app/models"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/runtime"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/domain/consent"
	"github.com/rabbytesoftware/quiver.core/internal/domain/netbridge"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
	domainStep "github.com/rabbytesoftware/quiver.core/internal/domain/runtime/step"
	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard"
	"github.com/rabbytesoftware/quiver.core/internal/mocks"
)

const gameServer = domain.Namespace("github.com/acme/game@stable")

type serverHost struct {
	repo     runtime.Runtime
	arrow    domain.Arrow
	runtimes asynx.Asynx[domainRuntime.ArrowRuntime]
	ports    *mocks.Netbridge
	exposed  chan []string
	runs     chan *mocks.LiveExecution
}

func using(
	names string,
) domainStep.StepList {
	return domainStep.StepList{domainStep.NewRunStep("use", "./use "+names, false, "", true)}
}

func serverArrow() domain.Arrow {
	return domain.Arrow{
		Namespace: gameServer,
		Netbridge: []netbridge.PortDef{
			{Name: "GAME_PORT", Protocol: netbridge.ProtocolTCP, Default: 25565, Required: true},
			{Name: "BACKUP_PORT", Protocol: netbridge.ProtocolTCP, Default: 7000},
		},
		Targets: map[domain.OS]domain.Target{domain.OSDarwinARM64: {
			Lifecycle: domain.TargetLifecycle{
				Install: using("${GAME_PORT}"), Execute: using(""), Stop: using("${GAME_PORT}"), Uninstall: using("${GAME_PORT}"),
			},
			Methods: map[string]domain.Method{"backup": {Steps: using("${BACKUP_PORT}")}},
		}},
	}
}

func hostServer(
	t *testing.T,
	ports *mocks.Netbridge,
) *serverHost {
	t.Helper()
	h := &serverHost{
		arrow:    serverArrow(),
		runtimes: newTestAsynxRuntime(t),
		ports:    ports,
		exposed:  make(chan []string, 64),
		runs:     make(chan *mocks.LiveExecution, 64),
	}
	ports.OnExpose = func(_ string, names []string) { h.exposed <- names }
	getArrow := func(context.Context, domain.Namespace) (*domain.Arrow, error) { return &h.arrow, nil }
	repo, err := runtime.New(
		getArrow, getArrow, h.runtimes, &mocks.Wizard{StartFn: h.start}, nil, ports, nil,
		func(context.Context, domain.Namespace, time.Time) error { return nil },
		func(context.Context, domain.Namespace) error { return nil },
		func(context.Context, domain.Namespace, time.Time) error { return nil },
		func(context.Context, domain.Namespace) (bool, error) { return false, nil },
		func(context.Context) ([]models.ArrowView, error) { return nil, nil },
		domain.OSDarwinARM64,
		func(context.Context) ([]domain.Namespace, error) { return []domain.Namespace{gameServer}, nil },
		nil,
	)
	require.NoError(t, err)
	h.repo = repo
	return h
}

func (h *serverHost) start(
	context.Context,
	wizard.RunRequest,
) wizard.Execution {
	run := mocks.NewLiveExecution()
	h.runs <- run
	return run
}

func (h *serverHost) be(
	t *testing.T,
	state domain.ArrowState,
	run *domainRuntime.Execution,
) {
	t.Helper()
	_, err := h.runtimes.Send(t.Context(), setRuntimeStateCmd{ns: gameServer, state: state, exec: run})
	require.NoError(t, err)
}

func (h *serverHost) begin(
	t *testing.T,
	method string,
) error {
	t.Helper()
	switch method {
	case domain.MethodInstall:
		return h.repo.BeginInstall(t.Context(), gameServer, nil)
	case domain.MethodUpdate:
		return h.repo.BeginUpdate(t.Context(), gameServer, nil, "")
	case domain.MethodStop:
		return h.repo.BeginStop(t.Context(), gameServer)
	case domain.MethodUninstall:
		return h.repo.BeginUninstall(t.Context(), gameServer, nil)
	default:
		return h.repo.BeginExecution(t.Context(), gameServer, method, nil)
	}
}

func (h *serverHost) openPorts(
	t *testing.T,
) (open []string) {
	t.Helper()
	reserved, err := h.ports.Ports(t.Context(), gameServer.String())
	require.NoError(t, err)
	for _, port := range reserved {
		open = append(open, map[bool][]string{true: {port.Name}}[port.Open]...)
	}
	return open
}

func consentedPorts(
	asked consent.Consent,
) (ports []string) {
	for _, permission := range asked.Permissions {
		ports = append(ports, permission.Ports...)
	}
	return ports
}

func TestPorts_ARunOpensWhatItsConsentNames(
	t *testing.T,
) {
	testCases := []struct {
		name  string
		ports *mocks.Netbridge
		want  map[string][]string
	}{
		{
			name: "forwarding on", ports: &mocks.Netbridge{},
			want: map[string][]string{
				"_install": nil, "_update": nil, "_execute": {"GAME_PORT"}, "_stop": nil, "_uninstall": nil,
				"backup": {"BACKUP_PORT"},
			},
		},
		{
			name: "forwarding off", ports: &mocks.Netbridge{Closed: true},
			want: map[string][]string{
				"_install": nil, "_update": nil, "_execute": nil, "_stop": nil, "_uninstall": nil, "backup": nil,
			},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			consented, opened := consentedAndOpened(t, tc.ports)

			assert.Equal(t, tc.want, consented)
			assert.Equal(t, consented, opened)
		})
	}
}

func consentedAndOpened(
	t *testing.T,
	ports *mocks.Netbridge,
) (consented, opened map[string][]string) {
	t.Helper()
	consented, opened = map[string][]string{}, map[string][]string{}
	for _, entry := range hostServer(t, ports).repo.Methods(serverArrow()) {
		consented[entry.Name] = consentedPorts(entry.Consent)
		opened[entry.Name] = openedByRunning(t, entry.Name, ports.Closed)
	}
	return consented, opened
}

func openedByRunning(
	t *testing.T,
	method string,
	closed bool,
) []string {
	t.Helper()
	h := hostServer(t, &mocks.Netbridge{Closed: closed})
	h.be(t, stateBefore(method), nil)
	require.NoError(t, h.begin(t, method))
	<-h.exposed
	return h.openPorts(t)
}

func stateBefore(
	method string,
) domain.ArrowState {
	switch method {
	case domain.MethodInstall:
		return domain.ArrowStateAbsent
	case domain.MethodStop:
		return domain.ArrowStateRunning
	default:
		return domain.ArrowStateReady
	}
}

func TestPorts_CloseHoweverTheRunEnds(
	t *testing.T,
) {
	for _, outcome := range []domainRuntime.ExecutionOutcome{
		domainRuntime.ExecutionOutcomeSuccess,
		domainRuntime.ExecutionOutcomeFailed,
		domainRuntime.ExecutionOutcomeCancelled,
	} {
		t.Run(string(outcome), func(t *testing.T) {
			h := hostServer(t, &mocks.Netbridge{})
			h.be(t, domain.ArrowStateReady, nil)
			require.NoError(t, h.begin(t, domain.MethodExecute))
			require.Equal(t, []string{"GAME_PORT"}, <-h.exposed)

			(<-h.runs).End(outcome)

			assert.Empty(t, <-h.exposed)
			assert.Empty(t, h.openPorts(t))
		})
	}
}

func TestPorts_StayOpenWhileTheArrowStops(
	t *testing.T,
) {
	h := hostServer(t, &mocks.Netbridge{})
	h.be(t, domain.ArrowStateReady, nil)
	require.NoError(t, h.begin(t, domain.MethodExecute))
	require.Equal(t, []string{"GAME_PORT"}, <-h.exposed)
	program := <-h.runs

	require.NoError(t, h.begin(t, domain.MethodStop))
	assert.Equal(t, []string{"GAME_PORT"}, <-h.exposed)
	program.End(domainRuntime.ExecutionOutcomeCancelled)
	assert.Equal(t, []string{"GAME_PORT"}, <-h.exposed)
	(<-h.runs).End(domainRuntime.ExecutionOutcomeSuccess)

	assert.Empty(t, <-h.exposed)
}

func TestPorts_OpenAgainAtTheNextStartWithTheSameNumber(
	t *testing.T,
) {
	h := hostServer(t, &mocks.Netbridge{HandOut: map[string]int{"GAME_PORT": 40000}})
	h.be(t, domain.ArrowStateReady, nil)
	require.NoError(t, h.begin(t, domain.MethodExecute))
	require.Equal(t, []string{"GAME_PORT"}, <-h.exposed)
	(<-h.runs).End(domainRuntime.ExecutionOutcomeSuccess)
	require.Empty(t, <-h.exposed)

	require.NoError(t, h.begin(t, domain.MethodExecute))

	assert.Equal(t, []string{"GAME_PORT"}, <-h.exposed)
	assert.Equal(t, []netbridge.PortRequest{
		{Name: "GAME_PORT", Protocol: netbridge.ProtocolTCP, Preferred: 25565},
		{Name: "GAME_PORT", Protocol: netbridge.ProtocolTCP, Preferred: 40000},
	}, h.ports.Requests())
}

func TestPorts_ARunThatEndsAtOnceLeavesNoneOpen(
	t *testing.T,
) {
	h := hostServer(t, &mocks.Netbridge{})
	h.be(t, domain.ArrowStateReady, nil)
	held := make(chan struct{})
	h.ports.OnExpose = func(_ string, names []string) {
		<-held
		h.exposed <- names
	}

	require.NoError(t, h.begin(t, domain.MethodExecute))
	(<-h.runs).End(domainRuntime.ExecutionOutcomeFailed)
	close(held)
	<-h.exposed
	<-h.exposed

	assert.Empty(t, h.openPorts(t))
}

func TestStart_ClosesThePortsOfArrowsThatEndedWithCoreAndThenRenews(
	t *testing.T,
) {
	h := hostServer(t, &mocks.Netbridge{})
	reserveOpen(t, h)
	h.be(t, domain.ArrowStateRunning, &domainRuntime.Execution{Method: domain.MethodExecute, Ports: []string{"GAME_PORT"}})

	h.repo.Start(t.Context())

	assert.Empty(t, <-h.exposed)
	require.NoError(t, h.repo.Shutdown(t.Context()))
	assert.Empty(t, h.openPorts(t))
	assert.Equal(t, []string{"start renewal"}, h.ports.Calls())
}

func TestStart_LeavesThePortsOfAProgramThatSurvivedCoreOpen(
	t *testing.T,
) {
	h := hostServer(t, &mocks.Netbridge{})
	reserveOpen(t, h)
	h.be(t, domain.ArrowStateDetached, nil)

	h.repo.Start(t.Context())
	require.NoError(t, h.repo.Shutdown(t.Context()))

	assert.Equal(t, []string{"GAME_PORT"}, h.openPorts(t))
	assert.Equal(t, []string{"start renewal"}, h.ports.Calls())
}

func reserveOpen(
	t *testing.T,
	h *serverHost,
) {
	t.Helper()
	require.NoError(t, h.ports.Reserve(t.Context(), gameServer.String(), []netbridge.PortRequest{{Name: "GAME_PORT", Preferred: 25565}}))
	require.NoError(t, h.ports.Expose(t.Context(), gameServer.String(), []string{"GAME_PORT"}))
	require.Equal(t, []string{"GAME_PORT"}, <-h.exposed)
}

func TestStopRenewal_IsNotUndoneByAStartStillClosingPorts(
	t *testing.T,
) {
	h := hostServer(t, &mocks.Netbridge{})

	h.repo.StopRenewal()
	h.repo.Start(t.Context())
	require.NoError(t, h.repo.Shutdown(t.Context()))

	assert.Equal(t, []string{"stop renewal"}, h.ports.Calls())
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
