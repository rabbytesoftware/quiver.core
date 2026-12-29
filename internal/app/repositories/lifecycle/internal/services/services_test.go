package services

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	"github.com/rabbytesoftware/quiver.core/internal/app/models"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

const (
	app      = domain.Namespace("test/app@v1")
	other    = domain.Namespace("test/other@v1")
	tool     = domain.Namespace("test/tool@v1")
	database = domain.Namespace("test/database@v1")
	cache    = domain.Namespace("test/cache@v1")
)

const (
	absent   = domain.ArrowStateAbsent
	ready    = domain.ArrowStateReady
	running  = domain.ArrowStateRunning
	stopping = domain.ArrowStateStopping
	detached = domain.ArrowStateDetached
)

var errBroken = errors.New("broken")

type states map[domain.Namespace]domain.ArrowState

type fakeQuiver struct {
	extensions map[domain.Namespace][]domain.Namespace
	extendErr  error
	states     states
	plan       models.Plan
	planErr    error
	dependents map[domain.Namespace][]domain.Namespace
	needErr    error
	refusals   map[domain.Namespace]error
	stopEndsAs domain.ArrowState
	begun      []domain.Namespace
	stopped    []domain.Namespace
	onBegin    func(ns domain.Namespace)
	unknown    map[domain.Namespace]error
	unreadable map[domain.Namespace]error
	listenErr  error
	stopErr    error
}

func newFakeQuiver(
	of states,
) *fakeQuiver {
	return &fakeQuiver{
		states: of,
		plan: models.Plan{
			{Namespace: tool, Type: domain.ToolDep},
			{Namespace: database, Type: domain.ServiceDep},
			{Namespace: cache, Type: domain.ServiceDep},
		},
		dependents: map[domain.Namespace][]domain.Namespace{database: {app, other}, cache: {app}},
	}
}

func (q *fakeQuiver) ResolveCatalogued(
	_ context.Context,
	ns domain.Namespace,
) (domain.Namespace, error) {
	return ns, q.unknown[ns]
}

func (q *fakeQuiver) Resolve(
	_ context.Context,
	_ domain.Namespace,
) (models.Plan, error) {
	return q.plan, q.planErr
}

func (q *fakeQuiver) GetDependents(
	_ context.Context,
	ns domain.Namespace,
) ([]domain.Namespace, error) {
	return q.dependents[ns], q.needErr
}

func (q *fakeQuiver) ExtensionsOf(
	_ context.Context,
	parent domain.Namespace,
) ([]domain.Namespace, error) {
	return q.extensions[parent], q.extendErr
}

func (q *fakeQuiver) GetState(
	_ context.Context,
	ns domain.Namespace,
) (domain.ArrowState, error) {
	state := q.states[ns]
	if state == stopping && q.stopEndsAs != "" {
		q.states[ns] = q.stopEndsAs
	}
	return state, q.unreadable[ns]
}

func (q *fakeQuiver) BeginExecution(
	_ context.Context,
	ns domain.Namespace,
	_ string,
	_ map[string]string,
) error {
	if q.onBegin != nil {
		q.onBegin(ns)
	}
	if err := q.refusals[ns]; err != nil {
		return err
	}
	if q.states[ns] != ready {
		return apperrors.NewStateViolation("run", string(q.states[ns]))
	}
	q.states[ns] = running
	q.begun = append(q.begun, ns)
	return nil
}

func (q *fakeQuiver) BeginStop(
	_ context.Context,
	ns domain.Namespace,
) error {
	q.states[ns] = stopping
	q.stopped = append(q.stopped, ns)
	return q.stopErr
}

func (q *fakeQuiver) ListenEnded(
	_ context.Context,
	ns domain.Namespace,
) (<-chan domainRuntime.ArrowRuntime, func(), error) {
	ended := make(chan domainRuntime.ArrowRuntime, 1)
	if q.states[ns] == stopping && q.stopEndsAs != "" {
		ended <- domainRuntime.ArrowRuntime{Ref: ns, State: q.stopEndsAs}
	}
	return ended, func() {}, q.listenErr
}

func (q *fakeQuiver) run(
	ctx context.Context,
) error {
	return New(q, q, q).Run(ctx, app, nil)
}

func TestRun_StartsTheServicesThatDontRunYet(
	t *testing.T,
) {
	testCases := []struct {
		name      string
		database  domain.ArrowState
		wantBegun []domain.Namespace
	}{
		{name: "none runs", database: ready, wantBegun: []domain.Namespace{database, cache, app}},
		{name: "one runs already", database: running, wantBegun: []domain.Namespace{cache, app}},
		{name: "one runs detached", database: detached, wantBegun: []domain.Namespace{cache, app}},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			q := newFakeQuiver(states{app: ready, database: tc.database, cache: ready})

			require.NoError(t, q.run(context.Background()))

			assert.Equal(t, tc.wantBegun, q.begun)
			assert.Empty(t, q.stopped)
		})
	}
}

func TestRun_AServiceThatIsStopping_IsWaitedFor(
	t *testing.T,
) {
	testCases := []struct {
		name       string
		stopEndsAs domain.ArrowState
		wantBegun  []domain.Namespace
	}{
		{name: "and started again", stopEndsAs: ready, wantBegun: []domain.Namespace{database, cache, app}},
		{name: "and left alone when its stop failed", stopEndsAs: running, wantBegun: []domain.Namespace{cache, app}},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			q := newFakeQuiver(states{app: ready, database: stopping, cache: ready})
			q.stopEndsAs = tc.stopEndsAs

			require.NoError(t, q.run(context.Background()))

			assert.Equal(t, tc.wantBegun, q.begun)
		})
	}
}

func TestRun_TheCallerGivesUpWaiting_StartsNothing(
	t *testing.T,
) {
	q := newFakeQuiver(states{app: ready, database: stopping, cache: ready})
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	require.ErrorIs(t, q.run(ctx), context.Canceled)
	assert.Empty(t, q.begun)
}

func TestRun_SomethingCannotStart_StopsWhatNobodyNeeds(
	t *testing.T,
) {
	testCases := []struct {
		name        string
		of          states
		refusals    map[domain.Namespace]error
		want        error
		wantNamed   domain.Namespace
		wantStopped []domain.Namespace
	}{
		{
			name:        "a service isn't installed",
			of:          states{app: ready, database: ready, cache: absent},
			want:        apperrors.ErrStateViolation,
			wantNamed:   cache,
			wantStopped: []domain.Namespace{database},
		},
		{
			name:        "a service can't be started",
			of:          states{app: ready, database: ready, cache: ready},
			refusals:    map[domain.Namespace]error{cache: errBroken},
			want:        errBroken,
			wantNamed:   cache,
			wantStopped: []domain.Namespace{database},
		},
		{
			name:        "the arrow itself can't",
			of:          states{app: ready, database: ready, cache: ready},
			refusals:    map[domain.Namespace]error{app: errBroken},
			want:        errBroken,
			wantStopped: []domain.Namespace{database, cache},
		},
		{
			name:        "what ran before and nobody needs is stopped too",
			of:          states{app: ready, database: running, cache: absent},
			want:        apperrors.ErrStateViolation,
			wantNamed:   cache,
			wantStopped: []domain.Namespace{database},
		},
		{
			name:      "what another running arrow needs goes on",
			of:        states{app: ready, database: ready, cache: absent, other: running},
			want:      apperrors.ErrStateViolation,
			wantNamed: cache,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			q := newFakeQuiver(tc.of)
			q.refusals = tc.refusals

			err := q.run(context.Background())

			require.ErrorIs(t, err, tc.want)
			assert.NotContains(t, q.begun, app)
			assert.Equal(t, tc.wantStopped, q.stopped)
			_, sentence, detail := apperrors.Describe(err)
			if tc.wantNamed == "" {
				assert.Nil(t, detail)
				return
			}
			assert.Equal(t, map[string]any{"namespaces": []string{tc.wantNamed.String()}}, detail)
			assert.NotEmpty(t, sentence)
		})
	}
}

func newSharedServiceFailures() (*fakeQuiver, Services) {
	q := newFakeQuiver(states{app: ready, other: ready, database: ready})
	q.plan = models.Plan{{Namespace: database, Type: domain.ServiceDep}}
	q.refusals = map[domain.Namespace]error{app: errBroken, other: errBroken}
	return q, New(q, q, q)
}

func TestRun_TwoStartsFail_TheOneThatStartedTheServiceLast(
	t *testing.T,
) {
	q, services := newSharedServiceFailures()
	q.onBegin = func(ns domain.Namespace) {
		if ns == app {
			require.ErrorIs(t, services.Run(context.Background(), other, nil), errBroken)
			assert.Empty(t, q.stopped)
		}
	}

	require.ErrorIs(t, services.Run(context.Background(), app, nil), errBroken)
	assert.Equal(t, []domain.Namespace{database}, q.stopped)
}

func TestRun_TwoStartsFail_TheOneThatStartedTheServiceFirst(
	t *testing.T,
) {
	q, services := newSharedServiceFailures()
	otherLooked, appEnded, otherEnded := make(chan struct{}), make(chan struct{}), make(chan error)
	q.onBegin = func(ns domain.Namespace) {
		switch ns {
		case app:
			go func() { otherEnded <- services.Run(context.Background(), other, nil) }()
			<-otherLooked
		case other:
			close(otherLooked)
			<-appEnded
		}
	}

	require.ErrorIs(t, services.Run(context.Background(), app, nil), errBroken)
	assert.Empty(t, q.stopped)
	close(appEnded)
	require.ErrorIs(t, <-otherEnded, errBroken)
	assert.Equal(t, []domain.Namespace{database}, q.stopped)
}

func TestRun_CancelledWhileAServiceIsSaved_StopsTheService(
	t *testing.T,
) {
	q := newFakeQuiver(states{app: ready, database: ready, cache: ready})
	q.refusals = map[domain.Namespace]error{database: context.Canceled}
	q.onBegin = func(ns domain.Namespace) { q.states[ns] = running }

	require.ErrorIs(t, q.run(context.Background()), context.Canceled)
	assert.Equal(t, []domain.Namespace{database}, q.stopped)
}

func TestRun_AnEndHandledWhileItStarts_StopsNoneOfItsServices(
	t *testing.T,
) {
	for _, moment := range []domain.Namespace{cache, app} {
		t.Run("while "+moment.String()+" begins", func(t *testing.T) {
			q := newFakeQuiver(states{app: ready, database: running, cache: ready})
			services := New(q, q, q)
			q.onBegin = func(ns domain.Namespace) {
				if ns != moment {
					return
				}
				services.StopUnneeded(context.Background(), endOf(domain.MethodStop, ready))
			}

			require.NoError(t, services.Run(context.Background(), app, nil))
			assert.Empty(t, q.stopped)

			q.states[app] = ready
			services.StopUnneeded(context.Background(), endOf(domain.MethodStop, ready))
			assert.Equal(t, []domain.Namespace{database, cache}, q.stopped)
		})
	}
}

func TestRun_AnArrowThatCannotRun_TouchesNoService(
	t *testing.T,
) {
	for _, state := range []domain.ArrowState{absent, running, stopping} {
		q := newFakeQuiver(states{app: state, database: ready, cache: ready})

		require.ErrorIs(t, q.run(context.Background()), apperrors.ErrStateViolation)

		assert.Empty(t, q.begun)
	}
}

func TestRun_SomethingCannotBeTold_StartsNothing(
	t *testing.T,
) {
	testCases := []struct {
		name    string
		breakIt func(q *fakeQuiver)
	}{
		{name: "the arrow's row", breakIt: func(q *fakeQuiver) { q.unknown = map[domain.Namespace]error{app: errBroken} }},
		{name: "the arrow's state", breakIt: func(q *fakeQuiver) { q.unreadable = map[domain.Namespace]error{app: errBroken} }},
		{name: "its plan", breakIt: func(q *fakeQuiver) { q.planErr = errBroken }},
		{name: "a service's row", breakIt: func(q *fakeQuiver) { q.unknown = map[domain.Namespace]error{cache: errBroken} }},
		{name: "a service's state", breakIt: func(q *fakeQuiver) { q.unreadable = map[domain.Namespace]error{database: errBroken} }},
		{name: "a service's end", breakIt: func(q *fakeQuiver) { q.listenErr = errBroken }},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			q := newFakeQuiver(states{app: ready, database: ready, cache: ready})
			tc.breakIt(q)

			require.ErrorIs(t, q.run(context.Background()), errBroken)
			assert.Empty(t, q.begun)
		})
	}
}

func TestRun_SomebodyElseStartsTheServiceFirst_IsFine(
	t *testing.T,
) {
	q := newFakeQuiver(states{app: ready, database: ready, cache: ready})
	q.onBegin = func(ns domain.Namespace) {
		if ns == database {
			q.states[database] = running
		}
	}

	require.NoError(t, q.run(context.Background()))
	assert.Equal(t, []domain.Namespace{cache, app}, q.begun)
}

func endOf(
	method string,
	state domain.ArrowState,
) domainRuntime.ArrowRuntime {
	return domainRuntime.ArrowRuntime{Ref: app, State: state, LastReturn: &domainRuntime.Return{Method: method}}
}

func TestStopUnneeded_WhichEndsCount(
	t *testing.T,
) {
	both := []domain.Namespace{database, cache}
	testCases := []struct {
		name  string
		ended domainRuntime.ArrowRuntime
		want  []domain.Namespace
	}{
		{name: "a stop", ended: endOf(domain.MethodStop, ready), want: both},
		{name: "the run ended by itself", ended: endOf(domain.MethodExecute, ready), want: both},
		{name: "a stop that failed", ended: endOf(domain.MethodStop, running)},
		{name: "a custom method", ended: endOf("backup", ready), want: both},
		{name: "an update", ended: endOf(domain.MethodUpdate, ready)},
		{name: "an install", ended: endOf(domain.MethodInstall, ready)},
		{name: "nothing returned", ended: domainRuntime.ArrowRuntime{Ref: app, State: ready}},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			q := newFakeQuiver(states{app: tc.ended.State, database: running, cache: detached, other: ready})

			New(q, q, q).StopUnneeded(context.Background(), tc.ended)

			assert.Equal(t, tc.want, q.stopped)
		})
	}
}

func TestStopUnneeded_WhoStillNeedsAService(
	t *testing.T,
) {
	throughATool := map[domain.Namespace][]domain.Namespace{database: {app, tool}, tool: {app, other, database}}
	testCases := []struct {
		name       string
		of         states
		dependents map[domain.Namespace][]domain.Namespace
		needErr    error
		wantStops  bool
	}{
		{name: "nobody", of: states{}, wantStops: true},
		{name: "an arrow that is only installed doesn't", of: states{other: ready}, wantStops: true},
		{name: "a running arrow does", of: states{other: running}},
		{name: "a detached arrow does", of: states{other: detached}},
		{name: "an arrow that is still stopping does", of: states{other: stopping}},
		{name: "the arrow itself, started again", of: states{app: running}},
		{name: "a running arrow behind a tool does", of: states{other: running}, dependents: throughATool},
		{name: "an installed arrow behind a tool doesn't", of: states{other: ready}, dependents: throughATool, wantStops: true},
		{name: "it can't be told", of: states{}, needErr: errBroken},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			q := newFakeQuiver(tc.of)
			q.states[database] = running
			q.needErr = tc.needErr
			if tc.dependents != nil {
				q.dependents = tc.dependents
			}

			New(q, q, q).StopUnneeded(context.Background(), endOf(domain.MethodStop, ready))

			assert.Equal(t, tc.wantStops, len(q.stopped) == 1)
		})
	}
}

func TestStopUnneeded_OneCannotBeStopped_TheOthersAre(
	t *testing.T,
) {
	q := newFakeQuiver(states{database: running, cache: running})
	q.stopErr = errBroken

	New(q, q, q).StopUnneeded(context.Background(), endOf(domain.MethodStop, ready))

	assert.Equal(t, []domain.Namespace{database, cache}, q.stopped)
}

func TestStopUnneeded_ThePlanCannotBeTold_StopsNothing(
	t *testing.T,
) {
	q := newFakeQuiver(states{database: running})
	q.planErr = errBroken

	New(q, q, q).StopUnneeded(context.Background(), endOf(domain.MethodStop, ready))
	assert.Empty(t, q.stopped)
}

func TestStopUnneeded_AnExtensionDoesNotNeedTheServicesOfItsParent(
	t *testing.T,
) {
	testCases := []struct {
		name      string
		own       []domain.Namespace
		extendErr error
		want      []domain.Namespace
	}{
		{name: "it only lives in its parent", want: []domain.Namespace{database, cache}},
		{name: "it needs one itself", own: []domain.Namespace{app, other}, want: []domain.Namespace{cache}},
		{name: "nobody can tell", extendErr: errBroken},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			q := newFakeQuiver(states{app: ready, other: running, database: running, cache: running})
			q.dependents = map[domain.Namespace][]domain.Namespace{database: {app}, cache: {app}, app: {other}}
			if tc.own != nil {
				q.dependents[database] = tc.own
			}
			q.extensions = map[domain.Namespace][]domain.Namespace{app: {other}}
			q.extendErr = tc.extendErr

			New(q, q, q).StopUnneeded(context.Background(), endOf(domain.MethodExecute, ready))

			assert.Equal(t, tc.want, q.stopped)
			assert.Equal(t, []domain.Namespace{other}, q.dependents[app])
		})
	}
}
