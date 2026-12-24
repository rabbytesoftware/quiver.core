package cataloguing_test

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/char2cs/asynx"
	asynxModels "github.com/char2cs/asynx/models"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	sqlite "github.com/rabbytesoftware/quiver.core/internal/adapter/eventstore/sqlite"
	adapterSQLite "github.com/rabbytesoftware/quiver.core/internal/adapter/store/sqlite"
	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	arrowMocks "github.com/rabbytesoftware/quiver.core/internal/app/mocks"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/arrow/internal/cataloguing"
	arrowcmds "github.com/rabbytesoftware/quiver.core/internal/app/repositories/arrow/internal/commands"
	arrowStoreMocks "github.com/rabbytesoftware/quiver.core/internal/app/repositories/arrow/internal/mocks"
	arrowstore "github.com/rabbytesoftware/quiver.core/internal/app/repositories/arrow/internal/store"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/engine/manifold/ruleset"
	"github.com/rabbytesoftware/quiver.core/internal/engine/manifold/ruleset/aerrors"
	"github.com/rabbytesoftware/quiver.core/internal/mocks"
)

func newCataloguing(
	r arrowstore.Store,
	axArrow asynx.Asynx[domain.Arrow],
) cataloguing.Cataloguing {
	return cataloguing.New(
		r,
		axArrow,
		func(context.Context, domain.Namespace, *domain.Arrow) error { return nil },
		func(context.Context, domain.Namespace) (*int, time.Time) { return nil, time.Time{} },
		takesTheNewest,
	)
}

func takesTheNewest(
	_ context.Context,
	_ domain.Namespace,
	newest *domain.Arrow,
) (*domain.Arrow, error) {
	return newest, nil
}

func newTestAsynxArrow(
	t *testing.T,
) asynx.Asynx[domain.Arrow] {
	t.Helper()
	es, err := sqlite.NewEventStore(":memory:")
	require.NoError(t, err)
	ss, err := sqlite.NewSnapshotStore(":memory:")
	require.NoError(t, err)
	ax, err := asynx.New[domain.Arrow]().
		WithEventStore(es).
		WithSnapshotStore(ss).
		WithShardingOpts(asynx.ShardingOpts{Shards: 4, QueueDepth: 100}).
		Build()
	require.NoError(t, err)
	return ax
}

func testNs() domain.Namespace {
	return domain.Namespace("github.com/user/repo@v1.0.0")
}

func testArrow() *domain.Arrow {
	return &domain.Arrow{
		Namespace: testNs(),
		ArrowMeta: domain.ArrowMeta{Name: "Test Arrow"},
	}
}

type addArrowCommand struct {
	ns            domain.Namespace
	userInstalled bool
}

func (c addArrowCommand) AggregateID() string { return c.ns.String() }

func (c addArrowCommand) EventName() string { return "arrow.added." + c.ns.String() }

func (c addArrowCommand) ShouldSnapshot() bool { return true }

func (c addArrowCommand) Validate(
	current *domain.Arrow,
) error {
	if current != nil {
		return asynxModels.ErrValidation
	}
	return nil
}

func (c addArrowCommand) EmitEvent(
	_ *domain.Arrow,
) domain.Arrow {
	return domain.Arrow{Namespace: c.ns, UserInstalled: c.userInstalled}
}

func addArrowCmd(
	ns domain.Namespace,
) asynxModels.Command[domain.Arrow] {
	return addArrowCommand{ns: ns, userInstalled: false}
}

func addArrowCmdUserInstalled(
	ns domain.Namespace,
) asynxModels.Command[domain.Arrow] {
	return addArrowCommand{ns: ns, userInstalled: true}
}

func seedDependencyRow(
	t *testing.T,
	axArrow asynx.Asynx[domain.Arrow],
	ns domain.Namespace,
) {
	t.Helper()
	_, err := axArrow.SendWait(context.Background(), arrowcmds.AddArrow{
		Namespace: ns,
		ArrowMeta: domain.ArrowMeta{Name: "Dep"},
	})
	require.NoError(t, err)
}

func TestAdd_NewArrow(
	t *testing.T,
) {
	axArrow := newTestAsynxArrow(t)
	ns := testNs()
	expected := testArrow()
	expected.UserInstalled = true

	r := &arrowStoreMocks.MockCQRS{
		ResolveInstallFn: func(ctx context.Context, reqNs domain.Namespace) (domain.Namespace, *domain.Arrow, error) {
			return ns, expected, nil
		},
	}
	cat := newCataloguing(r, axArrow)
	err := cat.Add(context.Background(), ns)
	require.NoError(t, err)

	exists, err := axArrow.Exists(context.Background(), ns.String())
	require.NoError(t, err)
	assert.True(t, exists)
}

func TestAdd_ANewRowStartsWithTheStarsKnown(
	t *testing.T,
) {
	ns := testNs()
	checkedAt := time.Date(2026, 12, 23, 12, 0, 0, 0, time.UTC)
	axArrow := newTestAsynxArrow(t)
	r := &arrowStoreMocks.MockCQRS{
		ResolveInstallFn: func(context.Context, domain.Namespace) (domain.Namespace, *domain.Arrow, error) {
			return ns, testArrow(), nil
		},
	}
	asked := make(chan domain.Namespace, 1)
	cat := cataloguing.New(
		r,
		axArrow,
		func(context.Context, domain.Namespace, *domain.Arrow) error { return nil },
		func(_ context.Context, ns domain.Namespace) (*int, time.Time) {
			asked <- ns
			return new(120), checkedAt
		},
		takesTheNewest,
	)

	require.NoError(t, cat.Add(context.Background(), ns))

	got, err := axArrow.Get(context.Background(), ns.String())
	require.NoError(t, err)
	assert.Equal(t, domain.Arrow{
		Namespace:      ns,
		ArrowMeta:      domain.ArrowMeta{Name: "Test Arrow"},
		UserInstalled:  true,
		Stars:          new(120),
		StarsCheckedAt: checkedAt,
	}, got)
	assert.Equal(t, ns, <-asked)
}

func TestAdd_ExistingIdentity_TargetMoved_LeavesRowAndCacheAlone(
	t *testing.T,
) {
	ns := domain.Namespace("github.com/char2cs/crowbar@nightly")
	commit := "c1"
	m := &mocks.Manifold{
		SnapshotFn: func(context.Context, domain.Namespace) (domain.RefSnapshot, error) {
			return domain.RefSnapshot{Tags: map[string]string{"nightly": commit}}, nil
		},
		ResolveArrowAtCommitFn: func(
			_ context.Context,
			reqNs domain.Namespace,
			_ string,
			_ string,
		) (*domain.Arrow, []byte, string, error) {
			return &domain.Arrow{Namespace: reqNs}, []byte("raw"), "ARROW.md", nil
		},
	}
	v := &mocks.Vault{}
	db, err := adapterSQLite.OpenDB(":memory:")
	require.NoError(t, err)
	st, err := arrowstore.New(db, v, m)
	require.NoError(t, err)
	axArrow := newTestAsynxArrow(t)
	cat := newCataloguing(st, axArrow)

	require.NoError(t, cat.Add(context.Background(), ns))
	require.Len(t, v.ArrowOps, 2, "a first install caches its manifest")

	commit = "c2"
	v.ArrowOps = nil
	require.NoError(t, cat.Add(context.Background(), ns))

	assert.Empty(t, v.ArrowOps)
	got, err := axArrow.Get(context.Background(), ns.String())
	require.NoError(t, err)
	assert.Equal(t, domain.Resolved{Ref: "nightly", Commit: "c1", Fingerprint: "c1"}, got.Resolved)
}

func TestAdd_ExistingUserInstalled_Noop(
	t *testing.T,
) {
	axArrow := newTestAsynxArrow(t)
	ns := testNs()

	_, err := axArrow.Send(context.Background(), addArrowCmdUserInstalled(ns))
	require.NoError(t, err)

	r := &arrowStoreMocks.MockCQRS{
		ResolveInstallFn: func(ctx context.Context, reqNs domain.Namespace) (domain.Namespace, *domain.Arrow, error) {
			return ns, &domain.Arrow{Namespace: ns, UserInstalled: true}, nil
		},
	}
	cat := newCataloguing(r, axArrow)
	err = cat.Add(context.Background(), ns)
	require.NoError(t, err)
}

func TestAdd_ExistingNotUserInstalled_SetsUserInstalled(
	t *testing.T,
) {
	axArrow := newTestAsynxArrow(t)
	ns := testNs()

	_, err := axArrow.Send(context.Background(), addArrowCmd(ns))
	require.NoError(t, err)

	arrow := testArrow()
	arrow.UserInstalled = false

	r := &arrowStoreMocks.MockCQRS{
		ResolveInstallFn: func(ctx context.Context, reqNs domain.Namespace) (domain.Namespace, *domain.Arrow, error) {
			return ns, arrow, nil
		},
	}
	cat := newCataloguing(r, axArrow)
	err = cat.Add(context.Background(), ns)
	require.NoError(t, err)

	got, err := axArrow.Get(context.Background(), ns.String())
	require.NoError(t, err)
	assert.True(t, got.UserInstalled)
}

func TestRemove_NotFound(
	t *testing.T,
) {
	axArrow := newTestAsynxArrow(t)
	cat := newCataloguing(&arrowStoreMocks.MockCQRS{}, axArrow)
	err := cat.Remove(context.Background(), testNs())
	require.Error(t, err)
	assert.ErrorIs(t, err, apperrors.ErrNotFound)
}

func TestRemove_AbsentRuntime_Success(
	t *testing.T,
) {
	axArrow := newTestAsynxArrow(t)
	ns := testNs()

	_, err := axArrow.Send(context.Background(), addArrowCmd(ns))
	require.NoError(t, err)

	cat := newCataloguing(&arrowStoreMocks.MockCQRS{}, axArrow)
	err = cat.Remove(context.Background(), ns)
	require.NoError(t, err)

	exists, err := axArrow.Exists(context.Background(), ns.String())
	require.NoError(t, err)
	assert.False(t, exists)
}

func TestAdd_ResolveInstallError(
	t *testing.T,
) {
	r := &arrowStoreMocks.MockCQRS{
		ResolveInstallFn: func(_ context.Context, ns domain.Namespace) (domain.Namespace, *domain.Arrow, error) {
			return ns, nil, errors.New("resolve error")
		},
	}
	cat := newCataloguing(r, newTestAsynxArrow(t))
	err := cat.Add(context.Background(), testNs())
	require.Error(t, err)
}

func TestRemove_NotFound_NoSeededArrow(
	t *testing.T,
) {
	axArrow := newTestAsynxArrow(t)
	cat := newCataloguing(&arrowStoreMocks.MockCQRS{}, axArrow)
	err := cat.Remove(context.Background(), testNs())
	require.Error(t, err)
	assert.ErrorIs(t, err, apperrors.ErrNotFound)
}

func TestAddArrow_GetReturnsNonErrNotFoundError(
	t *testing.T,
) {
	ns := testNs()
	axArrow := &arrowMocks.AsynxArrow{
		GetFn: func(ctx context.Context, id string) (domain.Arrow, error) {
			return domain.Arrow{}, errors.New("connection error")
		},
	}
	r := &arrowStoreMocks.MockCQRS{
		ResolveInstallFn: func(ctx context.Context, reqNs domain.Namespace) (domain.Namespace, *domain.Arrow, error) {
			return ns, testArrow(), nil
		},
	}
	cat := newCataloguing(r, axArrow)
	err := cat.Add(context.Background(), ns)
	require.Error(t, err)
}

func TestAddArrow_SendValidationError_ReturnsAlreadyExists(
	t *testing.T,
) {
	ns := testNs()
	axArrow := &arrowMocks.AsynxArrow{
		GetFn: func(ctx context.Context, id string) (domain.Arrow, error) {
			return domain.Arrow{}, asynxModels.ErrNotFound
		},
		SendWaitFn: func(ctx context.Context, cmd asynxModels.Command[domain.Arrow]) (asynxModels.Event[domain.Arrow], error) {
			return asynxModels.Event[domain.Arrow]{}, asynxModels.ErrValidation
		},
	}
	r := &arrowStoreMocks.MockCQRS{
		ResolveInstallFn: func(ctx context.Context, reqNs domain.Namespace) (domain.Namespace, *domain.Arrow, error) {
			return ns, testArrow(), nil
		},
	}
	cat := newCataloguing(r, axArrow)
	err := cat.Add(context.Background(), ns)
	require.Error(t, err)
	assert.True(t, errors.Is(err, apperrors.ErrAlreadyExists))
}

func TestAddArrow_SendPipelineFailedError_ReturnsAlreadyExists(
	t *testing.T,
) {
	ns := testNs()
	axArrow := &arrowMocks.AsynxArrow{
		GetFn: func(ctx context.Context, id string) (domain.Arrow, error) {
			return domain.Arrow{}, asynxModels.ErrNotFound
		},
		SendWaitFn: func(ctx context.Context, cmd asynxModels.Command[domain.Arrow]) (asynxModels.Event[domain.Arrow], error) {
			return asynxModels.Event[domain.Arrow]{}, asynxModels.ErrPipelineFailed
		},
	}
	r := &arrowStoreMocks.MockCQRS{
		ResolveInstallFn: func(ctx context.Context, reqNs domain.Namespace) (domain.Namespace, *domain.Arrow, error) {
			return ns, testArrow(), nil
		},
	}
	cat := newCataloguing(r, axArrow)
	err := cat.Add(context.Background(), ns)
	require.Error(t, err)
	assert.True(t, errors.Is(err, apperrors.ErrAlreadyExists))
}

func TestAddArrow_SendGenericError(
	t *testing.T,
) {
	ns := testNs()
	axArrow := &arrowMocks.AsynxArrow{
		GetFn: func(ctx context.Context, id string) (domain.Arrow, error) {
			return domain.Arrow{}, asynxModels.ErrNotFound
		},
		SendWaitFn: func(ctx context.Context, cmd asynxModels.Command[domain.Arrow]) (asynxModels.Event[domain.Arrow], error) {
			return asynxModels.Event[domain.Arrow]{}, errors.New("generic send error")
		},
	}
	r := &arrowStoreMocks.MockCQRS{
		ResolveInstallFn: func(ctx context.Context, reqNs domain.Namespace) (domain.Namespace, *domain.Arrow, error) {
			return ns, testArrow(), nil
		},
	}
	cat := newCataloguing(r, axArrow)
	err := cat.Add(context.Background(), ns)
	require.Error(t, err)
}

func TestRemove_ExistsError(
	t *testing.T,
) {
	axArrow := &arrowMocks.AsynxArrow{
		ExistsFn: func(ctx context.Context, id string) (bool, error) {
			return false, errors.New("db error")
		},
	}
	cat := newCataloguing(&arrowStoreMocks.MockCQRS{}, axArrow)
	err := cat.Remove(context.Background(), testNs())
	require.Error(t, err)
}

func TestAdd_RulesetRejectionMapsToInvalidManifest(
	t *testing.T,
) {
	r := &arrowStoreMocks.MockCQRS{
		ResolveInstallFn: func(
			_ context.Context, ns domain.Namespace,
		) (domain.Namespace, *domain.Arrow, error) {
			return ns, nil, fmt.Errorf("reader resolve install: %w", aerrors.RuleErrors{{
				Field:   "targets[linux/*].lifecycle.install[0].url",
				Rule:    "insufficient_coverage",
				Message: "missing coverage",
			}})
		},
	}
	cat := newCataloguing(r, newTestAsynxArrow(t))

	err := cat.Add(context.Background(), testNs())

	require.Error(t, err)
	assert.ErrorIs(t, err, apperrors.ErrInvalidManifest)
	var rules aerrors.RuleErrors
	require.ErrorAs(t, err, &rules, "the rule that rejected the manifest must survive the mapping")
	require.Len(t, rules, 1)
	assert.Equal(t, "insufficient_coverage", rules[0].Rule)
}

func TestAdd_NoSupportedPlatformMapsToPlatformNotSupported(
	t *testing.T,
) {
	r := &arrowStoreMocks.MockCQRS{
		ResolveInstallFn: func(
			_ context.Context, ns domain.Namespace,
		) (domain.Namespace, *domain.Arrow, error) {
			return ns, nil, fmt.Errorf("reader resolve install: %w", ruleset.ErrNoSupportedPlatform)
		},
	}
	cat := newCataloguing(r, newTestAsynxArrow(t))

	err := cat.Add(context.Background(), testNs())

	require.Error(t, err)
	assert.ErrorIs(t, err, apperrors.ErrPlatformNotSupported)
}

func TestAdd_RemoteFailureMapsToFetchFailed(
	t *testing.T,
) {
	r := &arrowStoreMocks.MockCQRS{
		ResolveInstallFn: func(
			_ context.Context, ns domain.Namespace,
		) (domain.Namespace, *domain.Arrow, error) {
			return ns, nil, errors.New("resolver: fetch from manifold: 503 service unavailable")
		},
	}
	cat := newCataloguing(r, newTestAsynxArrow(t))

	err := cat.Add(context.Background(), testNs())

	require.Error(t, err)
	assert.ErrorIs(t, err, apperrors.ErrFetchFailed)
}

func TestAdd_ExistingSentinelIsPreserved(
	t *testing.T,
) {
	r := &arrowStoreMocks.MockCQRS{
		ResolveInstallFn: func(
			_ context.Context, ns domain.Namespace,
		) (domain.Namespace, *domain.Arrow, error) {
			return ns, nil, fmt.Errorf("reader resolve install: %w", apperrors.ErrNotFound)
		},
	}
	cat := newCataloguing(r, newTestAsynxArrow(t))

	err := cat.Add(context.Background(), testNs())

	require.Error(t, err)
	assert.ErrorIs(t, err, apperrors.ErrNotFound)
	assert.NotErrorIs(t, err, apperrors.ErrFetchFailed)
}

func TestMarkUserInstalled(
	t *testing.T,
) {
	testCases := []struct {
		name string
		seed func(t *testing.T, axArrow asynx.Asynx[domain.Arrow], ns domain.Namespace)
	}{
		{name: "a dependency row becomes the user's", seed: seedDependencyRow},
		{name: "an already owned row is left alone", seed: seedOwnedRow},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			axArrow := newTestAsynxArrow(t)
			cat := newCataloguing(&arrowStoreMocks.MockCQRS{}, axArrow)
			ns := testNs()
			tc.seed(t, axArrow, ns)

			require.NoError(t, cat.MarkUserInstalled(context.Background(), ns))

			got, err := axArrow.Get(context.Background(), ns.String())
			require.NoError(t, err)
			assert.True(t, got.UserInstalled)
		})
	}
}

func seedOwnedRow(
	t *testing.T,
	axArrow asynx.Asynx[domain.Arrow],
	ns domain.Namespace,
) {
	t.Helper()
	seedDependencyRow(t, axArrow, ns)
	_, err := axArrow.SendWait(context.Background(), arrowcmds.SetUserInstalled{Namespace: ns})
	require.NoError(t, err)
}

func TestMarkUserInstalled_UnknownArrow_ReturnsError(
	t *testing.T,
) {
	cat := newCataloguing(&arrowStoreMocks.MockCQRS{}, newTestAsynxArrow(t))

	require.Error(t, cat.MarkUserInstalled(context.Background(), testNs()))
}

func TestAdd_DetectionFails_AddsNothing(
	t *testing.T,
) {
	ns := testNs()
	axArrow := newTestAsynxArrow(t)
	broken := errors.New("runtime store down")
	r := &arrowStoreMocks.MockCQRS{
		ResolveInstallFn: func(context.Context, domain.Namespace) (domain.Namespace, *domain.Arrow, error) {
			return ns, testArrow(), nil
		},
	}
	cat := cataloguing.New(
		r,
		axArrow,
		func(context.Context, domain.Namespace, *domain.Arrow) error { return broken },
		func(context.Context, domain.Namespace) (*int, time.Time) { return nil, time.Time{} },
		takesTheNewest,
	)

	require.ErrorIs(t, cat.Add(context.Background(), ns), broken)

	exists, err := axArrow.Exists(context.Background(), ns.String())
	require.NoError(t, err)
	assert.False(t, exists)
}

func TestMarkUserInstalled_WriteFails(
	t *testing.T,
) {
	broken := errors.New("event store down")
	testCases := []struct {
		name    string
		sendErr error
		wantErr error
	}{
		{name: "the row changed under it", sendErr: asynxModels.ErrPipelineFailed, wantErr: apperrors.ErrStateViolation},
		{name: "the row refused it", sendErr: asynxModels.ErrValidation, wantErr: apperrors.ErrStateViolation},
		{name: "the store is down", sendErr: broken, wantErr: broken},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			err := newCataloguing(&arrowStoreMocks.MockCQRS{}, writesFailing(tc.sendErr)).MarkUserInstalled(context.Background(), testNs())

			require.ErrorIs(t, err, tc.wantErr)
		})
	}
}

func writesFailing(
	err error,
) *arrowMocks.AsynxArrow {
	return &arrowMocks.AsynxArrow{
		GetFn: func(context.Context, string) (domain.Arrow, error) { return domain.Arrow{}, nil },
		SendWaitFn: func(context.Context, asynxModels.Command[domain.Arrow]) (asynxModels.Event[domain.Arrow], error) {
			return asynxModels.Event[domain.Arrow]{}, err
		},
	}
}

func TestAdd_Extension(
	t *testing.T,
) {
	refused := errors.New("not accepted")
	brought := &domain.Arrow{
		Extends:    &domain.Extends{Arrow: "github.com/char2cs/crowbar", Type: "theme"},
		Extensions: []domain.ExtensionType{{Key: "skin"}},
	}
	inLibrary := domain.Arrow{Namespace: testNs(), UserInstalled: true, Extends: brought.Extends, Extensions: brought.Extensions}
	r := &arrowStoreMocks.MockCQRS{ResolveInstallFn: func(context.Context, domain.Namespace) (domain.Namespace, *domain.Arrow, error) {
		return testNs(), brought, nil
	}}
	testCases := []struct {
		name       string
		fit        error
		before     []arrowcmds.AddArrow
		wantErr    error
		wantProbed bool
		want       domain.Arrow
	}{
		{name: "the parent accepts it", wantProbed: true, want: inLibrary},
		{name: "the parent does not accept it", fit: refused, wantErr: refused},
		{
			name:       "a row that is there brings no manifest",
			fit:        refused,
			before:     []arrowcmds.AddArrow{{Namespace: testNs(), Extends: brought.Extends, Extensions: brought.Extensions}},
			wantProbed: true,
			want:       inLibrary,
		},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			axArrow, probed := newTestAsynxArrow(t), false
			sendAll(t, axArrow, tc.before)
			cat := cataloguing.New(r, axArrow, markingProbe(&probed), starsNeverLearned, answering(tc.fit))

			require.ErrorIs(t, cat.Add(t.Context(), testNs()), tc.wantErr)

			assert.Equal(t, tc.wantProbed, probed)
			row, err := axArrow.Get(t.Context(), testNs().String())
			assert.Equal(t, tc.wantErr != nil, err != nil)
			assert.Equal(t, tc.want, row)
		})
	}
}

func markingProbe(
	probed *bool,
) func(context.Context, domain.Namespace, *domain.Arrow) error {
	return func(context.Context, domain.Namespace, *domain.Arrow) error {
		*probed = true
		return nil
	}
}

func starsNeverLearned(
	context.Context,
	domain.Namespace,
) (*int, time.Time) {
	return nil, time.Time{}
}

func answering(
	err error,
) cataloguing.ChooseFunc {
	return func(_ context.Context, _ domain.Namespace, newest *domain.Arrow) (*domain.Arrow, error) {
		return newest, err
	}
}

func sendAll(
	t *testing.T,
	axArrow asynx.Asynx[domain.Arrow],
	added []arrowcmds.AddArrow,
) {
	t.Helper()
	for _, command := range added {
		_, err := axArrow.SendWait(t.Context(), command)
		require.NoError(t, err)
	}
}

func TestAdd_ExtensionWhoseNewestReleaseDoesNotFit_TakesAnOlderOne(
	t *testing.T,
) {
	older := &domain.Arrow{Resolved: domain.Resolved{Ref: "v1", Commit: "c1"}, SelectorKind: domain.SelectorOrderedChannel}
	choose := func(context.Context, domain.Namespace, *domain.Arrow) (*domain.Arrow, error) { return older, nil }
	for _, cacheErr := range []error{nil, assert.AnError} {
		var cached []domain.Available
		r := &arrowStoreMocks.MockCQRS{ResolveInstallFn: func(context.Context, domain.Namespace) (domain.Namespace, *domain.Arrow, error) {
			return testNs(), testArrow(), nil
		}}
		r.CacheReleaseFn = func(_ context.Context, _ domain.Namespace, release domain.Available) error {
			cached = append(cached, release)
			return cacheErr
		}
		axArrow, probed := newTestAsynxArrow(t), false

		err := cataloguing.New(r, axArrow, markingProbe(&probed), starsNeverLearned, choose).Add(t.Context(), testNs())

		require.ErrorIs(t, err, cacheErr)
		assert.Equal(t, []domain.Available{{Ref: "v1", Commit: "c1"}}, cached)
		row, getErr := axArrow.Get(t.Context(), testNs().String())
		assert.Equal(t, cacheErr != nil, getErr != nil)
		assert.Equal(t, older.Resolved.Ref == row.Resolved.Ref, cacheErr == nil)
	}
}
