package installation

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
		{"it was installed meanwhile", []*domainRuntime.ArrowRuntime{&ready}, nil, nil},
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
			l.runtime.BeginInstallFn = refusingInstall
			l.reading(tc.reading...)
			l.ending(tc.ending...)

			require.ErrorIs(t, l.installation().installAwaited(t.Context(), orderFor(installJob(), knownDep, nil)), tc.want)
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

	require.ErrorIs(t, l.installation().installAwaited(ctx, orderFor(installJob(), knownDep, nil)), context.Canceled)
}

func TestAwaitNextEnd_Unreadable(
	t *testing.T,
) {
	l := newLibrary()
	l.ending()
	l.runtime.GetRuntimeFn = func(context.Context, domain.Namespace) (*domainRuntime.ArrowRuntime, error) {
		return nil, assert.AnError
	}
	require.ErrorIs(t, l.installation().awaitNextEnd(t.Context(), knownDep, "job-1"), assert.AnError)
	require.ErrorIs(t, l.installation().awaitOther(t.Context(), knownDep, nil, nil), assert.AnError)

	l.runtime.ListenEndedFn = func(context.Context, domain.Namespace) (<-chan domainRuntime.ArrowRuntime, func(), error) {
		return nil, nil, assert.AnError
	}
	require.ErrorIs(t, l.installation().awaitNextEnd(t.Context(), knownDep, "job-1"), assert.AnError)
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
	order := orderFor(installJob(), knownDep, nil)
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

			err := l.installation().RunAwaited(t.Context(), order, noting(&begun, tt.beginErr))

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

	assert.ErrorIs(t, l.installation().RunAwaited(t.Context(), domainRuntime.RunOrder{}, nil), assert.AnError)
}

func endedWith(
	outcome domainRuntime.ExecutionOutcome,
) func(
	context.Context,
	domain.Namespace,
) (<-chan domainRuntime.ArrowRuntime, func(), error) {
	return func(context.Context, domain.Namespace) (<-chan domainRuntime.ArrowRuntime, func(), error) {
		ch := make(chan domainRuntime.ArrowRuntime, 1)
		ch <- domainRuntime.ArrowRuntime{LastReturn: &domainRuntime.Return{Outcome: outcome}}
		return ch, func() {}, nil
	}
}

func TestRunAwaited_CancelledBeforeItBegins_BeginsNothing(
	t *testing.T,
) {
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	begun := []domainRuntime.RunOrder{}

	err := newLibrary().installation().RunAwaited(ctx, domainRuntime.RunOrder{}, noting(&begun, nil))

	require.ErrorIs(t, err, context.Canceled)
	assert.Empty(t, begun)
}
