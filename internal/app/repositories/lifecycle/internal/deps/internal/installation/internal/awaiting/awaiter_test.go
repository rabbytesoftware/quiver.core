package awaiting

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/mocks"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

const knownDep = domain.Namespace("github.com/user/known@v1")

type library struct {
	runtime *mocks.MockRuntime
}

func newLibrary() *library {
	return &library{runtime: &mocks.MockRuntime{}}
}

func (l *library) awaiter() *awaiter {
	return NewAwaiter(l.runtime).(*awaiter)
}

func installEnded(
	jobID string,
	outcome domainRuntime.ExecutionOutcome,
) domainRuntime.ArrowRuntime {
	return domainRuntime.ArrowRuntime{
		Ref: knownDep, State: domain.ArrowStateReady,
		LastReturn: &domainRuntime.Return{Method: domain.MethodInstall, JobID: jobID, Outcome: outcome},
	}
}

func installingFor(
	jobID string,
) *domainRuntime.ArrowRuntime {
	return &domainRuntime.ArrowRuntime{
		Ref: knownDep, State: domain.ArrowStateInstalling, Execution: &domainRuntime.Execution{JobID: jobID},
	}
}

func (l *library) ending(
	runs ...domainRuntime.ArrowRuntime,
) <-chan domainRuntime.ArrowRuntime {
	ended := make(chan domainRuntime.ArrowRuntime, len(runs))
	for _, run := range runs {
		ended <- run
	}
	l.runtime.ListenEndedFn = func(context.Context, domain.Namespace) (<-chan domainRuntime.ArrowRuntime, func(), error) {
		return ended, func() {}, nil
	}
	return ended
}

func (l *library) reading(
	runtimes ...*domainRuntime.ArrowRuntime,
) {
	l.runtime.GetRuntimeFn = func(context.Context, domain.Namespace) (*domainRuntime.ArrowRuntime, error) {
		next := runtimes[0]
		runtimes = runtimes[1:]
		return next, nil
	}
}

func TestAwaitOther(
	t *testing.T,
) {
	ready := installEnded("job-2", domainRuntime.ExecutionOutcomeSuccess)
	failed := installEnded("job-2", domainRuntime.ExecutionOutcomeFailed)
	testCases := []struct {
		name    string
		reading []*domainRuntime.ArrowRuntime
		ending  []domainRuntime.ArrowRuntime
		want    error
	}{
		{"its run ends well", []*domainRuntime.ArrowRuntime{installingFor("job-2")}, []domainRuntime.ArrowRuntime{ready}, nil},
		{"its run fails", []*domainRuntime.ArrowRuntime{installingFor("job-2")}, []domainRuntime.ArrowRuntime{failed}, apperrors.ErrStepFailed},
		{
			"what the last Core left of it has ended",
			[]*domainRuntime.ArrowRuntime{installingFor("job-0")},
			[]domainRuntime.ArrowRuntime{{Ref: knownDep, State: domain.ArrowStateAbsent}},
			apperrors.ErrInterrupted,
		},
		{
			"its run had failed before it was read",
			[]*domainRuntime.ArrowRuntime{{Ref: knownDep, State: domain.ArrowStateAbsent, LastReturn: failed.LastReturn}},
			nil, apperrors.ErrStepFailed,
		},
		{"it was installed meanwhile", []*domainRuntime.ArrowRuntime{&ready}, nil, nil},
		{
			"what was left of it ended before it was read",
			[]*domainRuntime.ArrowRuntime{{Ref: knownDep, State: domain.ArrowStateAbsent}},
			nil, apperrors.ErrInterrupted,
		},
		{
			"whoever refused it is named too",
			[]*domainRuntime.ArrowRuntime{{Ref: knownDep, State: domain.ArrowStateAbsent}},
			nil, apperrors.ErrStateViolation,
		},
		{"nothing installs it", []*domainRuntime.ArrowRuntime{nil}, nil, apperrors.ErrStateViolation},
		{
			"the end of an older run comes first",
			[]*domainRuntime.ArrowRuntime{installingFor("job-2"), installingFor("job-2")},
			[]domainRuntime.ArrowRuntime{installEnded("job-0", domainRuntime.ExecutionOutcomeFailed), ready},
			nil,
		},
		{
			"its run ended while an older end was read",
			[]*domainRuntime.ArrowRuntime{installingFor("job-2"), &failed},
			[]domainRuntime.ArrowRuntime{installEnded("job-0", domainRuntime.ExecutionOutcomeSuccess)},
			apperrors.ErrStepFailed,
		},
		{
			"it was removed while an older end was read",
			[]*domainRuntime.ArrowRuntime{installingFor("job-2"), nil},
			[]domainRuntime.ArrowRuntime{installEnded("job-0", domainRuntime.ExecutionOutcomeSuccess)},
			apperrors.ErrInterrupted,
		},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			l := newLibrary()
			l.reading(tc.reading...)
			ended := l.ending(tc.ending...)

			require.ErrorIs(t, l.awaiter().AwaitOther(t.Context(), knownDep, ended, apperrors.ErrStateViolation), tc.want)
		})
	}
}

func TestAwaitNextEnd_Unreadable(
	t *testing.T,
) {
	l := newLibrary()
	l.ending()
	l.runtime.GetRuntimeFn = func(context.Context, domain.Namespace) (*domainRuntime.ArrowRuntime, error) {
		return nil, assert.AnError
	}
	require.ErrorIs(t, l.awaiter().awaitNextEnd(t.Context(), installOf(knownDep, "job-1")), assert.AnError)
	require.ErrorIs(t, l.awaiter().AwaitOther(t.Context(), knownDep, nil, nil), assert.AnError)

	l.runtime.ListenEndedFn = func(context.Context, domain.Namespace) (<-chan domainRuntime.ArrowRuntime, func(), error) {
		return nil, nil, assert.AnError
	}
	require.ErrorIs(t, l.awaiter().awaitNextEnd(t.Context(), installOf(knownDep, "job-1")), assert.AnError)
}

func noting(
	begun *[]domainRuntime.RunOrder,
	err error,
) func(
	ctx context.Context,
	order domainRuntime.RunOrder,
) error {
	return func(
		_ context.Context,
		order domainRuntime.RunOrder,
	) error {
		*begun = append(*begun, order)
		return err
	}
}

func TestRunAwaited(
	t *testing.T,
) {
	order := installOf(knownDep, "job-1")
	tests := []struct {
		name     string
		ended    domainRuntime.ArrowRuntime
		beginErr error
		want     error
	}{
		{name: "it ends well", ended: installEnded(order.JobID, domainRuntime.ExecutionOutcomeSuccess)},
		{name: "a step fails", ended: installEnded(order.JobID, domainRuntime.ExecutionOutcomeFailed), want: apperrors.ErrStepFailed},
		{name: "it can't begin", beginErr: assert.AnError, want: assert.AnError},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			l := newLibrary()
			l.ending(tt.ended)
			begun := []domainRuntime.RunOrder{}

			err := l.awaiter().RunAwaited(t.Context(), order, noting(&begun, tt.beginErr))

			require.ErrorIs(t, err, tt.want)
			assert.Equal(t, []domainRuntime.RunOrder{order}, begun)
		})
	}
}

func TestRunAwaited_ItsEndCannotBeHeard(
	t *testing.T,
) {
	l := newLibrary()
	l.runtime.ListenEndedFn = func(context.Context, domain.Namespace) (<-chan domainRuntime.ArrowRuntime, func(), error) {
		return nil, nil, assert.AnError
	}

	assert.ErrorIs(t, l.awaiter().RunAwaited(t.Context(), domainRuntime.RunOrder{}, nil), assert.AnError)
}

func TestRunAwaited_CancelledBeforeItBegins_BeginsNothing(
	t *testing.T,
) {
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	begun := []domainRuntime.RunOrder{}

	err := newLibrary().awaiter().RunAwaited(ctx, domainRuntime.RunOrder{}, noting(&begun, nil))

	require.ErrorIs(t, err, context.Canceled)
	assert.Empty(t, begun)
}

func TestAwaitEnd_StopsWithItsContext(
	t *testing.T,
) {
	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	require.ErrorIs(t, newLibrary().awaiter().AwaitEnd(ctx, installOf(knownDep, "job-1"), nil), context.Canceled)
}

func TestRunFailure_AnUpdateThatLeftNoEnd_WasInterrupted(
	t *testing.T,
) {
	order := domainRuntime.RunOrder{Namespace: knownDep, Method: domain.MethodUpdate, JobID: "job-1"}
	other := domainRuntime.ArrowRuntime{Ref: knownDep, State: domain.ArrowStateReady, LastReturn: installEnded("job-1", domainRuntime.ExecutionOutcomeSuccess).LastReturn}

	require.ErrorIs(t, runFailure(other, order), apperrors.ErrInterrupted)
}

func TestRunFailure_OnlyThatInstallsRunSaysThatItFailed(
	t *testing.T,
) {
	last := func(
		method string,
		jobID string,
		outcome domainRuntime.ExecutionOutcome,
	) *domainRuntime.Return {
		return &domainRuntime.Return{Method: method, JobID: jobID, Outcome: outcome}
	}
	failed, succeeded := domainRuntime.ExecutionOutcomeFailed, domainRuntime.ExecutionOutcomeSuccess
	tests := map[string]struct {
		state domain.ArrowState
		last  *domainRuntime.Return
		want  error
	}{
		"its own install failed":              {domain.ArrowStateAbsent, last(domain.MethodInstall, "job-1", failed), apperrors.ErrStepFailed},
		"its own install succeeded":           {domain.ArrowStateReady, last(domain.MethodInstall, "job-1", succeeded), nil},
		"a custom method failed later":        {domain.ArrowStateReady, last("backup", "", failed), nil},
		"an update of the same job failed":    {domain.ArrowStateReady, last(domain.MethodUpdate, "job-1", failed), nil},
		"an older job had failed, installed":  {domain.ArrowStateReady, last(domain.MethodInstall, "job-0", failed), nil},
		"an older job had failed, not there":  {domain.ArrowStateAbsent, last(domain.MethodInstall, "job-0", failed), apperrors.ErrInterrupted},
		"it was cut off before it had an end": {domain.ArrowStateAbsent, nil, apperrors.ErrInterrupted},
	}
	for name, tc := range tests {
		t.Run(name, func(
			t *testing.T,
		) {
			err := runFailure(domainRuntime.ArrowRuntime{Ref: knownDep, State: tc.state, LastReturn: tc.last}, installOf(knownDep, "job-1"))

			require.ErrorIs(t, err, tc.want)
		})
	}
}

func TestAwaitLeaving_OnlyOneThatIsLeavingIsWaitedFor(
	t *testing.T,
) {
	testCases := []struct {
		name    string
		rt      *domainRuntime.ArrowRuntime
		readErr error
		waitErr error
		waited  int
		want    error
	}{
		{"nothing is known of it", nil, nil, nil, 0, nil},
		{"it is there", &domainRuntime.ArrowRuntime{State: domain.ArrowStateReady}, nil, nil, 0, nil},
		{"it is leaving", &domainRuntime.ArrowRuntime{State: domain.ArrowStateUninstalling}, nil, nil, 1, nil},
		{"the wait is given up", &domainRuntime.ArrowRuntime{State: domain.ArrowStateUninstalling}, nil, context.Canceled, 1, context.Canceled},
		{"its state can't be read", nil, assert.AnError, nil, 0, assert.AnError},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			waited := 0
			runtime := &mocks.MockRuntime{GetRuntimeFn: func(context.Context, domain.Namespace) (*domainRuntime.ArrowRuntime, error) {
				return tc.rt, tc.readErr
			}}
			runtime.AwaitUninstalledFn = func(context.Context, domain.Namespace) error {
				waited++
				return tc.waitErr
			}

			err := NewAwaiter(runtime).AwaitLeaving(t.Context(), knownDep)

			require.ErrorIs(t, err, tc.want)
			assert.Equal(t, tc.waited, waited)
		})
	}
}
