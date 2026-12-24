package deps

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	"github.com/rabbytesoftware/quiver.core/internal/app/models"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

func TestPlanInstall_AsksAndChangesNothing(
	t *testing.T,
) {
	l := newLibrary()
	var asked domainRuntime.RunOrder
	l.runtime.PrepareFn = func(_ context.Context, order domainRuntime.RunOrder) error {
		asked = order
		return nil
	}
	began := false
	l.runtime.BeginInstallFn = func(context.Context, domainRuntime.RunOrder) error {
		began = true
		return nil
	}

	target, needed, err := l.deps().PlanInstall(t.Context(), rollingRow, map[string]string{"PORT": "1"})

	require.NoError(t, err)
	assert.True(t, needed)
	assert.Equal(t, recordedTarget, target)
	assert.Equal(t, domainRuntime.RunOrder{
		Namespace: rollingRow, Method: domain.MethodInstall, Variables: map[string]string{"PORT": "1"},
	}, asked)
	assert.False(t, began)
}

func TestPlanInstall_AnInstalledArrow_IsOnlyNeededForWhatItMisses(
	t *testing.T,
) {
	l := newLibrary()
	l.states[rollingRow] = domain.ArrowStateReady

	target, needed, err := l.deps().PlanInstall(t.Context(), rollingRow, nil)
	require.NoError(t, err)
	assert.True(t, needed)
	assert.Equal(t, recordedTarget, target)

	l.graph.ResolveFn = func(context.Context, domain.Namespace) (models.Plan, error) {
		return models.Plan{{Namespace: readyDep}}, nil
	}
	target, needed, err = l.deps().PlanInstall(t.Context(), rollingRow, nil)
	require.NoError(t, err)
	assert.False(t, needed)
	assert.Equal(t, domain.Available{}, target)
}

func TestPlanInstall_Refused(
	t *testing.T,
) {
	noPlan := func(l *library) {
		l.graph.ResolveFn = func(context.Context, domain.Namespace) (models.Plan, error) { return nil, assert.AnError }
	}
	testCases := []struct {
		name    string
		state   domain.ArrowState
		arrange func(l *library)
		want    error
	}{
		{"its dependencies cannot be read", domain.ArrowStateAbsent, noPlan, assert.AnError},
		{"those of an installed one neither", domain.ArrowStateReady, noPlan, assert.AnError},
		{"a missing one cannot be read", domain.ArrowStateReady, func(l *library) {
			l.arrow.ExistsFn = func(context.Context, domain.Namespace) (bool, error) { return false, assert.AnError }
		}, assert.AnError},
		{"the run could not start", domain.ArrowStateAbsent, func(l *library) {
			l.runtime.PrepareFn = func(context.Context, domainRuntime.RunOrder) error { return apperrors.ErrMissingVariable }
		}, apperrors.ErrMissingVariable},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			l := newLibrary()
			l.states[rollingRow] = tc.state
			tc.arrange(l)

			target, needed, err := l.deps().PlanInstall(t.Context(), rollingRow, nil)

			require.ErrorIs(t, err, tc.want)
			assert.False(t, needed)
			assert.Equal(t, domain.Available{}, target)
		})
	}
}

func TestMarkWanted_AnUnreadableLibrary(
	t *testing.T,
) {
	l := newLibrary()
	l.arrow.ExistsFn = func(context.Context, domain.Namespace) (bool, error) { return false, assert.AnError }

	require.ErrorIs(t, l.deps().MarkWanted(t.Context(), rollingRow), assert.AnError)
}
