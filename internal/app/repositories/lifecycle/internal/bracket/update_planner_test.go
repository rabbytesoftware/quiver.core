package bracket

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	"github.com/rabbytesoftware/quiver.core/internal/app/models"
	"github.com/rabbytesoftware/quiver.core/internal/app/models/manifest"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

const gainedDep = domain.Namespace("github.com/user/tool@v1.*")

func availableFixture(
	state domain.ArrowState,
) *bracketFixture {
	target := rollingTarget()
	return newBracketFixture(state, &target)
}

func TestPlanUpdate_AsksWithTheManifestOfTheTarget_AndChangesNothing(
	t *testing.T,
) {
	f := availableFixture(domain.ArrowStateRunning)
	newer := &domain.Arrow{Namespace: rollingRow, ArrowMeta: domain.ArrowMeta{Name: "newer"}}
	var readAt domain.Available
	f.arrow.FetchTargetFn = func(_ context.Context, _ domain.Namespace, at domain.Available, _ *manifest.Fetched) (manifest.Fetched, error) {
		readAt = at
		return manifest.Fetched{Arrow: newer, Release: at}, nil
	}
	var asked domainRuntime.RunOrder
	f.runtime.PrepareFn = func(_ context.Context, order domainRuntime.RunOrder) error {
		asked = order
		return nil
	}

	target, ahead, err := f.usecase().updater.PlanUpdate(t.Context(), rollingRow, map[string]string{"TOKEN": "x"})

	require.NoError(t, err)
	assert.True(t, ahead)
	assert.Equal(t, rollingTarget(), target)
	assert.Equal(t, rollingTarget(), readAt)
	assert.Equal(t, domainRuntime.RunOrder{
		Namespace: rollingRow, Method: domain.MethodUpdate, Variables: map[string]string{"TOKEN": "x"},
		TargetRef: rollingTarget().Ref, Manifest: newer,
	}, asked)
	assert.Equal(t, []string{"check available"}, f.log.all(), "the app is neither stopped nor changed")
}

func TestPlanUpdate_Refused(
	t *testing.T,
) {
	testCases := []struct {
		name    string
		arrange func(f *bracketFixture)
		want    error
	}{
		{"the state cannot be read", unreadableState, assert.AnError},
		{"it is not installed", func(f *bracketFixture) { f.state = domain.ArrowStateAbsent }, apperrors.ErrStateViolation},
		{"what is available cannot be read", uncheckable, apperrors.ErrFetchFailed},
		{"the manifest of the target cannot be read", withoutManifest, apperrors.ErrFetchFailed},
		{"the run could not start", unpreparable, apperrors.ErrMissingVariable},
		{"an installed extension would no longer fit", stranding, apperrors.ErrExtensionNotAccepted},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			f := availableFixture(domain.ArrowStateReady)
			tc.arrange(f)

			target, ahead, err := f.usecase().updater.PlanUpdate(t.Context(), rollingRow, nil)

			require.ErrorIs(t, err, tc.want)
			assert.False(t, ahead)
			assert.Equal(t, domain.Available{}, target)
		})
	}
}

func unreadableState(
	f *bracketFixture,
) {
	f.runtime.GetStateFn = func(context.Context, domain.Namespace) (domain.ArrowState, error) { return "", assert.AnError }
}

func uncheckable(
	f *bracketFixture,
) {
	f.arrow.CheckAvailableFn = func(context.Context, domain.Namespace) (*domain.Available, error) {
		return nil, apperrors.ErrFetchFailed
	}
}

func withoutManifest(
	f *bracketFixture,
) {
	f.arrow.FetchTargetFn = func(context.Context, domain.Namespace, domain.Available, *manifest.Fetched) (manifest.Fetched, error) {
		return manifest.Fetched{}, apperrors.ErrFetchFailed
	}
}

func unpreparable(
	f *bracketFixture,
) {
	f.runtime.PrepareFn = func(context.Context, domainRuntime.RunOrder) error { return apperrors.ErrMissingVariable }
}

func stranding(
	f *bracketFixture,
) {
	f.graph.ExtensionsOfFn = func(context.Context, domain.Namespace) ([]domain.Namespace, error) {
		return []domain.Namespace{"github.com/acme/maps@stable"}, nil
	}
	f.arrow.GetFn = func(_ context.Context, ns domain.Namespace) (*domain.Arrow, error) {
		if ns == rollingRow {
			return &domain.Arrow{Namespace: ns, Extensions: []domain.ExtensionType{{Key: "map"}}}, nil
		}
		return &domain.Arrow{Namespace: ns, Extends: &domain.Extends{Arrow: rollingRow.BareNamespace(), Type: "map"}}, nil
	}
}

func TestCarryOut_AnUpdateThatWouldStrandAnExtensionTouchesNothing(
	t *testing.T,
) {
	f := availableFixture(domain.ArrowStateRunning)
	stranding(f)

	err := f.usecase().updater.CarryOut(t.Context(), updateJob(rollingRow, rollingTarget(), nil))

	require.ErrorIs(t, err, apperrors.ErrExtensionNotAccepted)
	assert.Empty(t, f.log.all())
	assert.Equal(t, domain.ArrowStateRunning, f.currentState())
}

func gaining(
	f *bracketFixture,
) {
	f.graph.DiffDepsFn = func(_, _ *domain.Arrow) models.DepDiff {
<<<<<<< HEAD
		return models.DepDiff{Added: []domain.Namespace{gainedDep}}
=======
		return models.DepDiff{Added: []domain.DependencyEdge{{Namespace: gainedDep.WithRef("default"), Constraint: gainedDep.Ref(), Type: domain.ToolDep}}}
>>>>>>> 0bde1c23
	}
}

func TestPrepareOrders_WhatTheTargetGainsComesFirst(
	t *testing.T,
) {
	f := availableFixture(domain.ArrowStateReady)
	gaining(f)
	f.arrow.ExistsFn = func(context.Context, domain.Namespace) (bool, error) { return true, nil }
	f.runtime.GetStateFn = func(_ context.Context, ns domain.Namespace) (domain.ArrowState, error) {
		return map[domain.Namespace]domain.ArrowState{rollingRow: domain.ArrowStateReady}[ns], nil
	}

	orders, err := f.usecase().updater.PrepareOrders(t.Context(), updateJob(rollingRow, rollingTarget(), nil))

	require.NoError(t, err)
	assert.Equal(t, []domainRuntime.RunOrder{
		{Namespace: gainedDep, Method: domain.MethodInstall, JobID: "job-1", Holding: "/held"},
		{
			Namespace: rollingRow, Method: domain.MethodUpdate, JobID: "job-1", Holding: "/held",
			TargetRef: rollingTarget().Ref, Manifest: &domain.Arrow{Namespace: rollingRow},
		},
	}, orders)
}

func TestPrepareOrders_Unreadable(
	t *testing.T,
) {
	testCases := []struct {
		name    string
		arrange func(f *bracketFixture)
		want    error
	}{
		{"the row", func(f *bracketFixture) {
			f.arrow.GetFn = func(context.Context, domain.Namespace) (*domain.Arrow, error) { return nil, assert.AnError }
		}, assert.AnError},
		{"the manifest of the target", withoutManifest, apperrors.ErrFetchFailed},
		{"a dependency", func(f *bracketFixture) {
			gaining(f)
			f.arrow.ExistsFn = func(context.Context, domain.Namespace) (bool, error) { return false, assert.AnError }
		}, assert.AnError},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			f := availableFixture(domain.ArrowStateReady)
			tc.arrange(f)

			orders, err := f.usecase().updater.PrepareOrders(t.Context(), updateJob(rollingRow, rollingTarget(), nil))

			require.ErrorIs(t, err, tc.want)
			assert.Empty(t, orders)
		})
	}
}

type judgeCase struct {
	name       string
	unmoved    bool
	unmovedErr error
	available  *domain.Available
	checkErr   error
	want       domain.Available
	wantMoved  bool
	wantErr    error
}

func TestJudge_IsTheTargetStillTheOne(
	t *testing.T,
) {
	target := rollingTarget()
	newer := domain.Available{Ref: target.Ref, Commit: "c3"}
	testCases := []judgeCase{
		{name: "the same", unmoved: true, want: target},
		{name: "a newer one", available: &newer, want: newer, wantMoved: true},
		{name: "moved and back", available: &target, want: target},
		{name: "nothing ahead any more", wantErr: apperrors.ErrReleaseMoved},
		{name: "cannot be read", unmovedErr: assert.AnError, want: target},
		{name: "what is there now cannot be read", checkErr: assert.AnError, wantErr: assert.AnError},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) { checkJudge(t, tc) })
	}
}

func checkJudge(
	t *testing.T,
	tc judgeCase,
) {
	f := availableFixture(domain.ArrowStateReady)
	f.arrow.TargetUnmovedFn = func(context.Context, domain.Namespace, domain.Available) (bool, error) {
		return tc.unmoved, tc.unmovedErr
	}
	f.arrow.CheckAvailableFn = func(context.Context, domain.Namespace) (*domain.Available, error) {
		return tc.available, tc.checkErr
	}

	target, moved, err := f.usecase().updater.Judge(t.Context(), updateJob(rollingRow, rollingTarget(), nil))

	require.ErrorIs(t, err, tc.wantErr)
	assert.Equal(t, tc.wantMoved, moved)
	assert.Equal(t, tc.want, target)
}

func TestPrepareOrders_TheManifestOfTheTargetIsKeptWithTheJob(
	t *testing.T,
) {
	f := availableFixture(domain.ArrowStateReady)
	var known []*manifest.Fetched
	f.arrow.FetchTargetFn = func(
		_ context.Context,
		_ domain.Namespace,
		at domain.Available,
		before *manifest.Fetched,
	) (manifest.Fetched, error) {
		known = append(known, before)
		return manifest.Fetched{Arrow: &domain.Arrow{Namespace: rollingRow}, Release: at}, nil
	}
	uc := f.usecase()
	var kept *manifest.Fetched
	uc.kept.KeepTargetFn = func(_ domain.Namespace, target manifest.Fetched) error {
		kept = &target
		return nil
	}
	uc.kept.TargetFn = func(domain.Namespace, domain.Available) *manifest.Fetched { return kept }
	job := updateJob(rollingRow, rollingTarget(), nil)

	_, first := uc.updater.PrepareOrders(t.Context(), job)
	_, second := uc.updater.PrepareOrders(t.Context(), job)

	require.NoError(t, first)
	require.NoError(t, second)
	assert.Nil(t, known[0])
	assert.Equal(t, rollingTarget(), known[1].Release, "what was read before counts when the host is silent")
}

func TestPrepareOrders_AManifestThatCannotBeKept_IsAFailure(
	t *testing.T,
) {
	uc := availableFixture(domain.ArrowStateReady).usecase()
	uc.kept.KeepTargetFn = func(domain.Namespace, manifest.Fetched) error { return assert.AnError }

	_, err := uc.updater.PrepareOrders(t.Context(), updateJob(rollingRow, rollingTarget(), nil))

	require.ErrorIs(t, err, assert.AnError)
}
