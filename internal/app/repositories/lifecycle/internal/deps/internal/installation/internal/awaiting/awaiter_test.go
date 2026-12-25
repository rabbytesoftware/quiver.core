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

<<<<<<< HEAD:internal/app/repositories/lifecycle/internal/deps/internal/installation/internal/awaiting/awaiter_test.go
			require.ErrorIs(t, l.awaiter().AwaitOther(t.Context(), knownDep, ended, apperrors.ErrStateViolation), tc.want)
=======
			require.ErrorIs(t, l.awaitDependency(t.Context()), tc.want)
>>>>>>> 0bde1c23:internal/app/repositories/lifecycle/internal/deps/install_awaiter_test.go
		})
	}
}

<<<<<<< HEAD:internal/app/repositories/lifecycle/internal/deps/internal/installation/internal/awaiting/awaiter_test.go
=======
func refusingInstall(
	context.Context,
	domainRuntime.RunOrder,
) error {
	return apperrors.ErrStateViolation
}

func TestInstallAwaited_StopsWithItsContext(
	t *testing.T,
) {
	l := newLibrary()
	l.ending()
	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	require.ErrorIs(t, l.awaitDependency(ctx), context.Canceled)
}

>>>>>>> 0bde1c23:internal/app/repositories/lifecycle/internal/deps/install_awaiter_test.go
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

<<<<<<< HEAD:internal/app/repositories/lifecycle/internal/deps/internal/installation/internal/awaiting/awaiter_test.go
func noting(
	begun *[]domainRuntime.RunOrder,
	err error,
) func(
	ctx context.Context,
	order domainRuntime.RunOrder,
) error {
	return func(
=======
func (l *library) awaitDependency(
	ctx context.Context,
) error {
	d := l.deps()
	return d.installAwaited(ctx, orderFor(installJob(), knownDep, nil), d.openDependency)
}

func TestInstallAwaited_WhatTheLastCoreLeftHasEnded_InstallsItAnew(
	t *testing.T,
) {
	l := newLibrary()
	l.reading(installingFor("job-0"))
	l.ending(
		domainRuntime.ArrowRuntime{Ref: knownDep, State: domain.ArrowStateAbsent},
		installEnded(installJob().ID, domainRuntime.ExecutionOutcomeSuccess),
	)
	refusals, begun := []error{apperrors.ErrStateViolation, nil}, []domain.Namespace{}
	l.runtime.BeginInstallFn = func(
>>>>>>> 0bde1c23:internal/app/repositories/lifecycle/internal/deps/install_awaiter_test.go
		_ context.Context,
		order domainRuntime.RunOrder,
	) error {
		*begun = append(*begun, order)
		return err
	}
<<<<<<< HEAD:internal/app/repositories/lifecycle/internal/deps/internal/installation/internal/awaiting/awaiter_test.go
=======

	require.NoError(t, l.awaitDependency(t.Context()))

	assert.Equal(t, []domain.Namespace{knownDep, knownDep}, begun)
>>>>>>> 0bde1c23:internal/app/repositories/lifecycle/internal/deps/install_awaiter_test.go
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
