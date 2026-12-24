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
	"github.com/rabbytesoftware/quiver.core/internal/engine/deptree"
)

func (l *library) extending(
	record *kinRecord,
) *domain.Arrow {
	row := extending(rollingRow)
	l.arrow.GetFn = func(context.Context, domain.Namespace) (*domain.Arrow, error) { return row, nil }
	l.arrow.AdvanceFn = func(_ context.Context, _ domain.Namespace, target domain.Available) error {
		record.calls = append(record.calls, "advance to "+target.Ref)
		row.Resolved = domain.Resolved{Ref: target.Ref, Commit: target.Commit}
		return nil
	}
	return row
}

func TestPlanInstall_AnExtensionIsChosenBeforeAnythingChanges(
	t *testing.T,
) {
	newer := *extending(rollingRow)
	newer.Resolved = domain.Resolved{Ref: "v2", Commit: "c2"}
	refusal := apperrors.NewExtensionNotAccepted(rollingRow, nil)
	testCases := []struct {
		name      string
		record    *kinRecord
		state     domain.ArrowState
		prepared  error
		want      error
		wantCalls []string
	}{
		{"the release it has", &kinRecord{release: *extending(rollingRow)}, "", nil, nil, []string{"choose", "join"}},
		{"a newer one", &kinRecord{release: newer}, "", nil, nil, []string{"choose", "join", "advance to v2"}},
		{"none fits", &kinRecord{refusal: refusal}, "", nil, refusal, []string{"choose"}},
		{"a value in it isn't plain", &kinRecord{release: newer}, "", refusal, refusal, []string{"choose", "join", "undo"}},
		{"the link cannot be written", &kinRecord{release: newer, joinErr: assert.AnError}, "", nil, assert.AnError, []string{"choose", "join"}},
		{"another job installs it", &kinRecord{}, domain.ArrowStateInstalling, apperrors.ErrStateViolation, apperrors.ErrStateViolation, nil},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			l := newLibrary()
			l.states[rollingRow] = tc.state
			l.extending(tc.record)
			l.runtime.PrepareFn = refusingWith(tc.prepared)

			_, needed, err := l.depsWith(tc.record).PlanInstall(t.Context(), rollingRow, nil)

			require.ErrorIs(t, err, tc.want)
			assert.Equal(t, tc.want == nil, needed)
			assert.Equal(t, tc.wantCalls, tc.record.calls)
		})
	}
}

func TestPlanInstall_AReleaseThatCannotBeTakenLeavesTheOldLink(
	t *testing.T,
) {
	release := *extending(rollingRow)
	release.Resolved = domain.Resolved{Ref: "v2", Commit: "c2"}
	l, record := newLibrary(), &kinRecord{release: release}
	l.extending(record)
	l.arrow.AdvanceFn = func(context.Context, domain.Namespace, domain.Available) error { return assert.AnError }

	_, _, err := l.depsWith(record).PlanInstall(t.Context(), rollingRow, nil)

	require.ErrorIs(t, err, assert.AnError)
	assert.Equal(t, []string{"choose", "join", "undo"}, record.calls)
}

func answeringUnmoved(
	unmoved bool,
) func(context.Context, domain.Namespace, domain.Available) (bool, error) {
	return func(context.Context, domain.Namespace, domain.Available) (bool, error) { return unmoved, nil }
}

func TestJudge_AnExtensionIsChosenAgain(
	t *testing.T,
) {
	other := *extending(rollingRow)
	other.Resolved = domain.Resolved{Ref: "v0", Commit: "c0"}
	missing := apperrors.NewAffectedArrows(apperrors.ErrExtensionParentMissing, nil)
	testCases := []struct {
		name      string
		record    *kinRecord
		unmoved   bool
		wantMoved bool
		want      error
	}{
		{"nothing changed", &kinRecord{release: *extending(rollingRow)}, true, false, nil},
		{"its release moved, and an older one fits", &kinRecord{release: other}, false, true, nil},
		{"its parent was changed for another version", &kinRecord{release: other}, true, true, nil},
		{"its parent is gone", &kinRecord{refusal: missing}, true, false, missing},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			l := newLibrary()
			l.extending(tc.record)
			l.arrow.TargetUnmovedFn = answeringUnmoved(tc.unmoved)

			_, moved, err := l.depsWith(tc.record).Judge(t.Context(), installJob())

			require.ErrorIs(t, err, tc.want)
			assert.Equal(t, tc.wantMoved, moved)
			assert.Equal(t, "choose", tc.record.calls[0])
		})
	}
}

func TestInstallOneDep_AnExtensionIsNotInstalledForAnotherArrow(
	t *testing.T,
) {
	testCases := []struct {
		name  string
		state domain.ArrowState
		want  error
	}{
		{"it isn't installed", domain.ArrowStateAbsent, apperrors.ErrExtensionParentMissing},
		{"its own job installs it", domain.ArrowStateInstalling, apperrors.ErrStateViolation},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			l, record := newLibrary(), &kinRecord{}
			l.extending(record)
			l.states[rollingRow] = tc.state
			l.runtime.BeginInstallFn = refusingWith(apperrors.ErrStateViolation)
			d := l.depsWith(record)

			assert.ErrorIs(t, d.installOneDep(t.Context(), installJob(), rollingRow), tc.want)
		})
	}
}

func TestCarryOut_AParentThatChangedMeanwhileIsChosenAgain(
	t *testing.T,
) {
	notAccepted := apperrors.NewExtensionNotAccepted(rollingRow, nil)
	testCases := []struct {
		name    string
		refused []error
		refusal error
		want    error
	}{
		{"another release fits", []error{notAccepted, assert.AnError}, nil, assert.AnError},
		{"none fits", []error{notAccepted}, notAccepted, notAccepted},
		{"it failed for another reason", []error{assert.AnError}, notAccepted, assert.AnError},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			l, record := newLibrary(), &kinRecord{release: *extending(rollingRow), refusal: tc.refusal}
			l.extending(record)
			l.graph.ResolveFn = nil
			refusals := queued(tc.refused)
			l.runtime.BeginInstallFn = refusingInTurn(refusals)

			err := l.depsWith(record).CarryOut(t.Context(), installJob())

			require.ErrorIs(t, err, tc.want)
			assert.Empty(t, refusals)
		})
	}
}

func queued(
	refused []error,
) <-chan error {
	refusals := make(chan error, len(refused))
	for _, err := range refused {
		refusals <- err
	}
	return refusals
}

func refusingInTurn(
	refusals <-chan error,
) func(context.Context, domainRuntime.RunOrder) error {
	return func(context.Context, domainRuntime.RunOrder) error { return <-refusals }
}

func gainingATool(
	_ *domain.Arrow,
	_ *domain.Arrow,
) models.DepDiff {
	return models.DepDiff{Added: []domain.DependencyEdge{{Namespace: "github.com/acme/tool", Constraint: "v2.*"}}}
}

func TestPlanInstall_ADefaultVersionNobodyInstallsIsNotAskedAbout(
	t *testing.T,
) {
	l, record := newLibrary(), &kinRecord{release: *extending(rollingRow)}
	l.extending(record)
	l.graph.DiffDepsFn = gainingATool
	l.graph.ResolveFn = func(_ context.Context, ns domain.Namespace) (models.Plan, error) {
		if ns == "github.com/acme/tool" {
			return nil, assert.AnError
		}
		return nil, nil
	}

	_, needed, err := l.depsWith(record).PlanInstall(t.Context(), rollingRow, nil)

	require.NoError(t, err)
	assert.True(t, needed)
}

func planning(
	plan models.Plan,
	err error,
) func(context.Context, domain.Namespace) (models.Plan, error) {
	return func(_ context.Context, ns domain.Namespace) (models.Plan, error) {
		if ns != "github.com/acme/tool@v2.*" {
			return nil, nil
		}
		return plan, err
	}
}

func TestPlanInstall_ADependencyThatCannotBeResolvedChangesNothing(
	t *testing.T,
) {
	testCases := []struct {
		name string
		plan models.Plan
		err  error
		want error
	}{
		{"it cannot be read", nil, assert.AnError, assert.AnError},
		{"it needs the extension", models.Plan{{Namespace: rollingRow}}, nil, deptree.ErrCyclicDependency},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			l, record := newLibrary(), &kinRecord{release: *extending(rollingRow)}
			l.extending(record)
			l.graph.DiffDepsFn = gainingATool
			l.graph.ResolveFn = planning(tc.plan, tc.err)

			_, _, err := l.depsWith(record).PlanInstall(t.Context(), rollingRow, nil)

			require.ErrorIs(t, err, tc.want)
			assert.Equal(t, []string{"choose"}, record.calls)
		})
	}
}
