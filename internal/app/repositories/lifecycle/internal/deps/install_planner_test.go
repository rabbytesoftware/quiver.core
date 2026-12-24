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
	l.states[readyDep] = domain.ArrowStateInstalling
	_, needed, err = l.deps().PlanInstall(t.Context(), rollingRow, nil)
	require.NoError(t, err)
	assert.True(t, needed, "it waits for the other job")

	l.states[readyDep] = domain.ArrowStateReady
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
		{"the arrow it extends is not installed", domain.ArrowStateAbsent, func(l *library) {
			l.arrow.GetFn = func(_ context.Context, ns domain.Namespace) (*domain.Arrow, error) {
				return &domain.Arrow{Namespace: ns, Extends: &domain.Extends{Arrow: "github.com/acme/server", Type: "map"}}, nil
			}
		}, apperrors.ErrExtensionParentMissing},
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

type installJudgeCase struct {
	name       string
	state      domain.ArrowState
	target     domain.Available
	unmoved    bool
	unmovedErr error
	checkErr   error
	want       domain.Available
	wantMoved  bool
	wantErr    error
}

func TestJudge_AnInstallFollowsItsSelector(
	t *testing.T,
) {
	recorded, newer := recordedTarget, domain.Available{Ref: "nightly-latest", Commit: "c2"}
	testCases := []installJudgeCase{
		{name: "the same", target: recorded, unmoved: true, want: recorded},
		{name: "a newer one", target: recorded, want: newer, wantMoved: true},
		{name: "only a dependency was missing", state: domain.ArrowStateReady, target: recorded, want: recorded},
		{name: "a version without a commit", target: domain.Available{Ref: "v1"}, want: domain.Available{Ref: "v1"}},
		{name: "offline", target: recorded, unmovedErr: assert.AnError, want: recorded},
		{name: "what is there now cannot be read", target: recorded, checkErr: assert.AnError, wantErr: assert.AnError},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) { checkInstallJudge(t, tc, newer) })
	}
}

func checkInstallJudge(
	t *testing.T,
	tc installJudgeCase,
	newer domain.Available,
) {
	l := newLibrary()
	row := &domain.Arrow{Namespace: rollingRow, Resolved: recordedAt, Available: &newer}
	l.states[rollingRow] = tc.state
	l.arrow.GetFn = func(context.Context, domain.Namespace) (*domain.Arrow, error) { return row, nil }
	l.arrow.TargetUnmovedFn = func(context.Context, domain.Namespace, domain.Available) (bool, error) {
		return tc.unmoved, tc.unmovedErr
	}
	l.arrow.CheckAvailableFn = func(context.Context, domain.Namespace) (*domain.Available, error) { return &newer, tc.checkErr }
	l.arrow.AdvanceFn = func(_ context.Context, _ domain.Namespace, target domain.Available) error {
		row.Resolved = domain.Resolved{Ref: target.Ref, Commit: target.Commit}
		return nil
	}
	job := installJob()
	job.Target = tc.target

	target, moved, err := l.deps().Judge(t.Context(), job)

	require.ErrorIs(t, err, tc.wantErr)
	assert.Equal(t, tc.wantMoved, moved)
	assert.Equal(t, tc.want, target)
}

func TestJudge_AStateThatCannotBeRead(
	t *testing.T,
) {
	l := newLibrary()
	l.runtime.GetStateFn = failingFor(rollingRow)

	_, _, err := l.deps().Judge(t.Context(), installJob())

	require.ErrorIs(t, err, assert.AnError)
}

func TestRefresh_ReadsTheManifestOfEveryRowAgain(
	t *testing.T,
) {
	l := newLibrary()
	var refreshed []domain.Namespace
	l.arrow.RefreshToTargetFn = func(_ context.Context, ns domain.Namespace, target domain.Available) (*domain.Arrow, error) {
		assert.Equal(t, recordedTarget, target)
		refreshed = append(refreshed, ns)
		return nil, nil
	}

	require.NoError(t, l.deps().Refresh(t.Context(), installJob()))

	assert.Equal(t, []domain.Namespace{knownDep, rollingRow}, refreshed, "the one without a row was read from its server already")
}

func TestRefresh_ARowThatCannotBeRead(
	t *testing.T,
) {
	l := newLibrary()
	l.arrow.GetFn = func(context.Context, domain.Namespace) (*domain.Arrow, error) { return nil, assert.AnError }

	require.ErrorIs(t, l.deps().Refresh(t.Context(), installJob()), assert.AnError)
}

func (l *library) refuseAhead(
	refusal error,
) {
	ahead := &domain.Available{Ref: "v2", Commit: "c2"}
	l.arrow.GetFn = func(_ context.Context, ns domain.Namespace) (*domain.Arrow, error) {
		return &domain.Arrow{Namespace: ns, Resolved: recordedAt, Available: ahead}, nil
	}
	l.arrow.CheckAvailableFn = func(context.Context, domain.Namespace) (*domain.Available, error) { return ahead, nil }
	l.arrow.AdvanceFn = func(context.Context, domain.Namespace, domain.Available) error { return refusal }
}

func TestPlanInstall_ANewestReleaseItsParentRefuses(
	t *testing.T,
) {
	refusal := apperrors.NewExtensionNotAccepted(rollingRow, nil)
	testCases := []struct {
		name string
		want error
	}{
		{"an older one fits", nil},
		{"none fits", refusal},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			l, record := newLibrary(), &extensionRecord{refusal: tc.want}
			l.refuseAhead(refusal)

			_, needed, err := l.depsWith(record).PlanInstall(t.Context(), rollingRow, nil)

			assert.Equal(t, tc.want == nil, needed)
			assert.ErrorIs(t, err, tc.want)
			require.Len(t, record.older, 1)
			assert.ErrorIs(t, record.older[0], refusal)
		})
	}
}
