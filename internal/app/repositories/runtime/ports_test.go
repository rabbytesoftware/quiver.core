package runtime_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/char2cs/asynx"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	"github.com/rabbytesoftware/quiver.core/internal/app/models"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/runtime"
	runtimeMocks "github.com/rabbytesoftware/quiver.core/internal/app/repositories/runtime/internal/mocks"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/domain/consent"
	"github.com/rabbytesoftware/quiver.core/internal/domain/netbridge"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
	domainStep "github.com/rabbytesoftware/quiver.core/internal/domain/runtime/step"
	wizardPkg "github.com/rabbytesoftware/quiver.core/internal/engine/wizard"
	"github.com/rabbytesoftware/quiver.core/internal/mocks"
)

const gameServer = domain.Namespace("github.com/acme/game@stable")

type serverHost struct {
	repo     runtime.Runtime
	arrow    domain.Arrow
	runtimes asynx.Asynx[domainRuntime.ArrowRuntime]
	nb       *mocks.Netbridge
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
	nb *mocks.Netbridge,
) *serverHost {
	t.Helper()
	return hostServerOver(t, nb, newTestAsynxRuntime(t))
}

func hostServerOver(
	t *testing.T,
	nb *mocks.Netbridge,
	runtimes asynx.Asynx[domainRuntime.ArrowRuntime],
) *serverHost {
	t.Helper()
	h := &serverHost{
		arrow:    serverArrow(),
		runtimes: runtimes,
		nb:       nb,
		exposed:  make(chan []string, 64),
		runs:     make(chan *mocks.LiveExecution, 64),
	}
	if nb.OnExpose == nil {
		nb.OnExpose = func(_ string, names []string) { h.exposed <- names }
	}
	getArrow := func(context.Context, domain.Namespace) (*domain.Arrow, error) { return &h.arrow, nil }
	repo, err := runtime.New(
		getArrow, getArrow, h.runtimes, &mocks.Wizard{StartFn: h.start, ResumeFn: h.start}, nil, nb, nil,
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
	wizardPkg.RunRequest,
) wizardPkg.Execution {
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
	h.runtimes.WaitPublish()
	for len(h.exposed) > 0 {
		<-h.exposed
	}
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
		name string
		nb   *mocks.Netbridge
		want map[string][]string
	}{
		{
			name: "forwarding on", nb: &mocks.Netbridge{},
			want: map[string][]string{
				"_install": nil, "_update": nil, "_execute": {"GAME_PORT"}, "_stop": nil, "_uninstall": nil,
				"backup": {"BACKUP_PORT"},
			},
		},
		{
			name: "forwarding off", nb: &mocks.Netbridge{Closed: true},
			want: map[string][]string{
				"_install": nil, "_update": nil, "_execute": nil, "_stop": nil, "_uninstall": nil, "backup": nil,
			},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			consented, opened := consentedAndOpened(t, tc.nb)

			assert.Equal(t, tc.want, consented)
			assert.Equal(t, consented, opened)
		})
	}
}

func consentedAndOpened(
	t *testing.T,
	nb *mocks.Netbridge,
) (consented, opened map[string][]string) {
	t.Helper()
	consented, opened = map[string][]string{}, map[string][]string{}
	for _, entry := range hostServer(t, nb).repo.Methods(serverArrow()) {
		consented[entry.Name] = consentedPorts(entry.Consent)
		opened[entry.Name] = openedByRunning(t, entry.Name, nb.Closed)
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
	h.runtimes.WaitPublish()
	return h.nb.Open(gameServer.String())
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
			assert.Empty(t, h.nb.Open(gameServer.String()))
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
	stop := <-h.runs
	program.End(domainRuntime.ExecutionOutcomeCancelled)
	h.runtimes.WaitPublish()
	assert.Equal(t, []string{"GAME_PORT"}, h.nb.Open(gameServer.String()))
	stop.End(domainRuntime.ExecutionOutcomeSuccess)

	assert.Empty(t, <-h.exposed)
}

func TestPorts_OpenAgainAtTheNextStartWithTheSameNumber(
	t *testing.T,
) {
	h := hostServer(t, &mocks.Netbridge{HandOut: map[string]string{"GAME_PORT": "40000"}})
	h.be(t, domain.ArrowStateReady, nil)
	require.NoError(t, h.begin(t, domain.MethodExecute))
	require.Equal(t, []string{"GAME_PORT"}, <-h.exposed)
	(<-h.runs).End(domainRuntime.ExecutionOutcomeSuccess)
	require.Empty(t, <-h.exposed)

	require.NoError(t, h.begin(t, domain.MethodExecute))

	assert.Equal(t, []string{"GAME_PORT"}, <-h.exposed)
	orders := h.nb.Orders()
	require.Len(t, orders, 2)
	assert.Empty(t, orders[0].Stored["GAME_PORT"])
	assert.Equal(t, "40000", orders[1].Stored["GAME_PORT"])
}

func TestStart_ARunThatIsTakenBack_HasItsPortsOpenUntilItEnds(
	t *testing.T,
) {
	before := hostServer(t, &mocks.Netbridge{})
	before.be(t, domain.ArrowStateRunning, &domainRuntime.Execution{ID: "run", Method: domain.MethodExecute, Ports: []string{"GAME_PORT"}})
	h := hostServerOver(t, &mocks.Netbridge{}, before.runtimes)

	h.repo.Start(t.Context())

	assert.Equal(t, []string{"GAME_PORT"}, <-h.exposed)
	(<-h.runs).End(domainRuntime.ExecutionOutcomeUnknown)
	assert.Empty(t, <-h.exposed)
}

func TestShutdown_TellsThePortsOfTheRunsThatEndedWithIt(
	t *testing.T,
) {
	h := hostServer(t, &mocks.Netbridge{})
	h.be(t, domain.ArrowStateRunning, &domainRuntime.Execution{ID: "run", Method: domain.MethodExecute, Ports: []string{"GAME_PORT"}})
	_, err := h.runtimes.Send(t.Context(), setRuntimeStateCmd{ns: gameServer, state: domain.ArrowStateReady})
	require.NoError(t, err)

	require.NoError(t, h.repo.Shutdown(t.Context()))

	assert.Empty(t, <-h.exposed)
}

func TestPorts_AProgramThatSurvivedCoreAndIsStoppedHasNoneOpen(
	t *testing.T,
) {
	h := hostServer(t, &mocks.Netbridge{})
	h.be(t, domain.ArrowStateDetached, nil)

	require.NoError(t, h.begin(t, domain.MethodStop))

	h.runtimes.WaitPublish()
	assert.Empty(t, h.nb.Open(gameServer.String()))
}

func opensGamePort() *runtimeMocks.MockAssembler {
	return &runtimeMocks.MockAssembler{
		AssembleFn: func(
			context.Context,
			domain.Namespace,
			string,
			map[string]string,
		) (runtime.ResolvedExecution, error) {
			return runtime.ResolvedExecution{Opens: []string{"GAME_PORT"}, WorkDir: "/arrows/game"}, nil
		},
	}
}

func TestBegin_RecordsThePortsItOpensAndWhoStartedIt(
	t *testing.T,
) {
	testCases := []struct {
		name  string
		begin func(ctx context.Context, repo runtime.Runtime) error
		want  domainRuntime.Execution
	}{
		{
			name: "a person",
			begin: func(ctx context.Context, repo runtime.Runtime) error {
				return repo.BeginExecution(ctx, testNs(), "backup", nil)
			},
			want: domainRuntime.Execution{Method: "backup", Ports: []string{"GAME_PORT"}},
		},
		{
			name:  "Core, for another arrow",
			begin: func(ctx context.Context, repo runtime.Runtime) error { return repo.BeginService(ctx, testNs()) },
			want:  domainRuntime.Execution{Method: domain.MethodExecute, Ports: []string{"GAME_PORT"}, Service: true},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			runtimes := newTestAsynxRuntime(t)
			seedReadyRuntime(t, runtimes, testNs())

			require.NoError(t, tc.begin(t.Context(), newRepoWithAssembler(t, runtimes, opensGamePort())))

			got, err := runtimes.Get(t.Context(), testNs().String())
			require.NoError(t, err)
			tc.want.ID = got.Execution.ID
			tc.want.WorkDir = "/arrows/game"
			tc.want.Steps = []domainRuntime.StepProgress{}
			assert.Equal(t, &tc.want, got.Execution)
		})
	}
}

func TestBegin_OneRunIsAssembledAndBegunBeforeTheNext(
	t *testing.T,
) {
	axRuntime := newTestAsynxRuntime(t)
	seedReadyRuntime(t, axRuntime, testNs())
	assembling, goOn := make(chan struct{}, 2), make(chan struct{})
	states := make(chan domain.ArrowState, 2)
	repo := newRepoWithAssembler(t, axRuntime, &runtimeMocks.MockAssembler{
		AssembleFn: func(
			ctx context.Context,
			ns domain.Namespace,
			_ string,
			_ map[string]string,
		) (runtime.ResolvedExecution, error) {
			assembling <- struct{}{}
			<-goOn
			row, err := axRuntime.Get(ctx, ns.String())
			states <- row.State
			return runtime.ResolvedExecution{}, err
		},
	})
	first, second := make(chan error, 1), make(chan error, 1)
	begin := func(
		begun chan<- error,
	) {
		begun <- repo.BeginExecution(t.Context(), testNs(), domain.MethodExecute, nil)
	}

	go begin(first)
	<-assembling
	go begin(second)
	close(goOn)

	require.NoError(t, <-first)
	require.ErrorIs(t, <-second, apperrors.ErrStateViolation)
	assert.Equal(t, []domain.ArrowState{domain.ArrowStateReady, domain.ArrowStateRunning}, []domain.ArrowState{<-states, <-states})
}

func TestBegin_GivesUpWithItsCallerBeforeItsTurn(
	t *testing.T,
) {
	over, cancel := context.WithCancel(t.Context())
	cancel()
	repo := newRepoWithAssembler(t, newTestAsynxRuntime(t), errorAssembler(errors.New("assembled")))
	testCases := map[string]func() error{
		"install":   func() error { return repo.BeginInstall(over, testNs(), nil) },
		"execution": func() error { return repo.BeginExecution(over, testNs(), domain.MethodExecute, nil) },
		"reserve":   func() error { return repo.ReserveExecution(over, testNs(), domain.MethodExecute, nil) },
		"prepare":   func() error { return repo.Prepare(over, domainRuntime.RunOrder{Namespace: testNs()}) },
		"service":   func() error { return repo.BeginService(over, testNs()) },
		"settle":    func() error { return repo.SettlePorts(over, testNs()) },
		"stop":      func() error { return repo.BeginStop(over, testNs()) },
		"uninstall": func() error { return repo.BeginUninstall(over, testNs(), nil) },
		"update":    func() error { return repo.BeginUpdate(over, testNs(), nil, "") },
	}
	for name, begin := range testCases {
		t.Run(name, func(t *testing.T) { require.ErrorIs(t, begin(), context.Canceled) })
	}
}
