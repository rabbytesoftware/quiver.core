package deps

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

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
) {
	ended := make(chan domainRuntime.ArrowRuntime, len(runs))
	for _, run := range runs {
		ended <- run
	}
	l.runtime.ListenEndedFn = func(context.Context, domain.Namespace) (<-chan domainRuntime.ArrowRuntime, func(), error) {
		return ended, func() {}, nil
	}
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

func TestInstallAwaited_AnotherJobInstallsIt(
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
			"what the last Core left of it has ended, and it is installed meanwhile",
			[]*domainRuntime.ArrowRuntime{installingFor("job-0"), &ready},
			[]domainRuntime.ArrowRuntime{{Ref: knownDep, State: domain.ArrowStateAbsent}},
			nil,
		},
		{
			"its run had failed before it was read",
			[]*domainRuntime.ArrowRuntime{{Ref: knownDep, State: domain.ArrowStateAbsent, LastReturn: failed.LastReturn}},
			nil, apperrors.ErrStepFailed,
		},
		{"it was installed meanwhile", []*domainRuntime.ArrowRuntime{&ready}, nil, nil},
		{
			"what was left of it ended before it was read, and it is installed meanwhile",
			[]*domainRuntime.ArrowRuntime{{Ref: knownDep, State: domain.ArrowStateAbsent}, &ready},
			nil, nil,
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
			[]*domainRuntime.ArrowRuntime{installingFor("job-2"), nil, nil},
			[]domainRuntime.ArrowRuntime{installEnded("job-0", domainRuntime.ExecutionOutcomeSuccess)},
			apperrors.ErrStateViolation,
		},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			l := newLibrary()
			l.runtime.BeginInstallFn = refusingInstall
			l.reading(tc.reading...)
			l.ending(tc.ending...)

			require.ErrorIs(t, l.awaitDependency(t.Context()), tc.want)
		})
	}
}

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

func TestAwaitNextEnd_Unreadable(
	t *testing.T,
) {
	l := newLibrary()
	l.ending()
	l.runtime.GetRuntimeFn = func(context.Context, domain.Namespace) (*domainRuntime.ArrowRuntime, error) {
		return nil, assert.AnError
	}
	require.ErrorIs(t, l.deps().awaitNextEnd(t.Context(), knownDep, "job-1"), assert.AnError)
	require.ErrorIs(t, l.deps().awaitOther(t.Context(), knownDep, nil, nil), assert.AnError)

	l.runtime.ListenEndedFn = func(context.Context, domain.Namespace) (<-chan domainRuntime.ArrowRuntime, func(), error) {
		return nil, nil, assert.AnError
	}
	require.ErrorIs(t, l.deps().awaitNextEnd(t.Context(), knownDep, "job-1"), assert.AnError)
}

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
		_ context.Context,
		order domainRuntime.RunOrder,
	) error {
		refused := refusals[0]
		refusals, begun = refusals[1:], append(begun, order.Namespace)
		return refused
	}

	require.NoError(t, l.awaitDependency(t.Context()))

	assert.Equal(t, []domain.Namespace{knownDep, knownDep}, begun)
}

func TestInstallFailure_OnlyThatInstallsRunSaysThatItFailed(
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
			err := installFailure(domainRuntime.ArrowRuntime{Ref: knownDep, State: tc.state, LastReturn: tc.last}, "job-1")

			require.ErrorIs(t, err, tc.want)
		})
	}
}
