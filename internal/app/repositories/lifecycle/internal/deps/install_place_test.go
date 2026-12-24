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

func TestInstall_AnExtensionBeginsInTheTurnOfItsParent(
	t *testing.T,
) {
	l, record := newLibrary(), &kinRecord{}
	l.extending(record)
	began := make(chan struct{}, 1)
	l.runtime.BeginInstallFn = func(context.Context, domainRuntime.RunOrder) error {
		began <- struct{}{}
		return nil
	}
	d := l.depsWith(record)
	done, err := d.family.Turns.Take(t.Context(), "github.com/acme/server@stable")
	require.NoError(t, err)
	gone, leave := context.WithCancel(t.Context())
	leave()

	_, waited := d.beginInstall(gone, orderFor(installJob(), rollingRow, nil), d.openInTurn)
	require.ErrorIs(t, waited, context.Canceled)
	assert.Empty(t, began)
	done()
	begun, err := d.beginInstall(t.Context(), orderFor(installJob(), rollingRow, nil), d.openInTurn)

	require.NoError(t, err)
	assert.True(t, begun)
	assert.Len(t, began, 1)
}

func TestOpenInTurn_ABracketThatIsRefusedGivesTheTurnBack(
	t *testing.T,
) {
	l, record := newLibrary(), &kinRecord{}
	l.extending(record)
	d := l.depsWith(record)
	d.installPlanner.family.Brackets = refusedBrackets{err: assert.AnError}

	_, err := d.openInTurn(t.Context(), rollingRow)

	require.ErrorIs(t, err, assert.AnError)
	done, err := d.family.Turns.Take(t.Context(), "github.com/acme/server")
	require.NoError(t, err)
	done()
}

func TestInstallOneDep_AnExtensionOfTheArrowThatHoldsTheTurn(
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
			done, err := d.family.Turns.Take(t.Context(), "github.com/acme/server@stable")
			require.NoError(t, err)
			defer done()

			assert.ErrorIs(t, d.installOneDep(t.Context(), installJob(), rollingRow), tc.want)
		})
	}
}

func TestRecheck_AnExtensionThatStillStandsTakesNoTurn(
	t *testing.T,
) {
	l, record := newLibrary(), &kinRecord{stands: true}
	l.extending(record)
	l.arrow.TargetUnmovedFn = answeringUnmoved(true)
	d := l.depsWith(record)
	done, err := d.family.Turns.Take(t.Context(), "github.com/acme/server@stable")
	require.NoError(t, err)
	defer done()

	_, moved, err := d.Judge(t.Context(), installJob())

	require.NoError(t, err)
	assert.False(t, moved)
	assert.Empty(t, record.calls)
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
