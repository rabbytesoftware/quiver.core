package advance_test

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

	adapterSQLite "github.com/rabbytesoftware/quiver.core/internal/adapter/store/sqlite"
	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	arrowMocks "github.com/rabbytesoftware/quiver.core/internal/app/mocks"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/arrow/internal/advance"
	arrowcmds "github.com/rabbytesoftware/quiver.core/internal/app/repositories/arrow/internal/commands"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/arrow/internal/door"
	arrowStoreMocks "github.com/rabbytesoftware/quiver.core/internal/app/repositories/arrow/internal/mocks"
	arrowstore "github.com/rabbytesoftware/quiver.core/internal/app/repositories/arrow/internal/store"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/engine/manifold/ruleset"
	"github.com/rabbytesoftware/quiver.core/internal/engine/manifold/ruleset/aerrors"
	"github.com/rabbytesoftware/quiver.core/internal/mocks"
)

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

func TestAdd_NewArrow(
	t *testing.T,
) {
	axArrow := newTestAsynxArrow(t)
	ns := testNs()
	expected := testArrow()
	expected.UserInstalled = true

	r := &arrowStoreMocks.MockCQRS{
		ResolveInstallFn: func(
			ctx context.Context,
			reqNs domain.Namespace,
		) (domain.Namespace, *domain.Arrow, error) {
			return ns, expected, nil
		},
	}
	cat := newTestable(r, axArrow, nil, nil)
	err := cat.Add(context.Background(), ns)
	require.NoError(t, err)

	exists, err := axArrow.Exists(context.Background(), ns.String())
	require.NoError(t, err)
	assert.True(t, exists)
}

func TestAdd_ANewRowStartsWithTheStarsKnown(
	t *testing.T,
) {
	const ns = domain.Namespace("github.com/user/repo@v1.0.0")
	checkedAt := time.Date(2026, 12, 23, 12, 0, 0, 0, time.UTC)
	kept := domain.Arrow{Namespace: ns, ArrowMeta: domain.ArrowMeta{Name: "Test Arrow"}, Stars: new(120), StarsCheckedAt: checkedAt}
	owned := kept
	owned.UserInstalled = true
	adopted := owned
	adopted.SelectorKind, adopted.Resolved = domain.SelectorChannel, domain.Resolved{Ref: "v1.0.0", Commit: "c1"}
	testCases := []struct {
		name string
		add  func(
			cat advance.Advancer,
		) error
		want        domain.Arrow
		isInstalled bool
	}{
		{name: "added by a person", add: added, want: owned},
		{name: "a dependency", add: addedAsDependency, want: kept},
		{name: "adopted", add: adoptedInstalled, want: adopted, isInstalled: true},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(
			t *testing.T,
		) {
			axArrow := newTestAsynxArrow(t)
			cat := newTestable(knowingStars(120, checkedAt), axArrow, &mocks.Vault{}, failOnNetworkManifold(t, testArrow()))

			require.NoError(t, tc.add(cat))

			got, err := axArrow.Get(context.Background(), ns.String())
			require.NoError(t, err)
			assert.Equal(t, tc.isInstalled, !got.InstalledAt.IsZero())
			tc.want.InstalledAt = got.InstalledAt
			assert.Equal(t, tc.want, got)
		})
	}
}

func knowingStars(
	stars int,
	checkedAt time.Time,
) *arrowStoreMocks.MockCQRS {
	return &arrowStoreMocks.MockCQRS{
		ResolveInstallFn: func(
			_ context.Context,
			ns domain.Namespace,
		) (domain.Namespace, *domain.Arrow, error) {
			return ns, testArrow(), nil
		},
		KnownStarsFn: func(
			context.Context,
			domain.Namespace,
		) (*int, time.Time) {
			return &stars, checkedAt
		},
	}
}

func added(
	cat advance.Advancer,
) error {
	return cat.Add(context.Background(), testNs())
}

func addedAsDependency(
	cat advance.Advancer,
) error {
	_, err := cat.AddDependency(context.Background(), testNs())
	return err
}

func adoptedInstalled(
	cat advance.Advancer,
) error {
	resolved := domain.Resolved{Ref: "v1.0.0", Commit: "c1"}
	return cat.Adopt(context.Background(), testNs(), domain.SelectorChannel, resolved, []byte("raw"), "ARROW.md")
}

func TestAdd_ExistingIdentity_TargetMoved_LeavesRowAndCacheAlone(
	t *testing.T,
) {
	ns := domain.Namespace("github.com/char2cs/crowbar@nightly")
	commit := "c1"
	m := &mocks.Manifold{
		SnapshotFn: func(
			context.Context,
			domain.Namespace,
		) (domain.RefSnapshot, error) {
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
	cat := newTestable(st, axArrow, nil, nil)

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
		ResolveInstallFn: func(
			ctx context.Context,
			reqNs domain.Namespace,
		) (domain.Namespace, *domain.Arrow, error) {
			return ns, &domain.Arrow{Namespace: ns, UserInstalled: true}, nil
		},
	}
	cat := newTestable(r, axArrow, nil, nil)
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
		ResolveInstallFn: func(
			ctx context.Context,
			reqNs domain.Namespace,
		) (domain.Namespace, *domain.Arrow, error) {
			return ns, arrow, nil
		},
	}
	cat := newTestable(r, axArrow, nil, nil)
	err = cat.Add(context.Background(), ns)
	require.NoError(t, err)

	got, err := axArrow.Get(context.Background(), ns.String())
	require.NoError(t, err)
	assert.True(t, got.UserInstalled)
}

func TestAdd_ResolveInstallError(
	t *testing.T,
) {
	r := &arrowStoreMocks.MockCQRS{
		ResolveInstallFn: func(
			_ context.Context,
			ns domain.Namespace,
		) (domain.Namespace, *domain.Arrow, error) {
			return ns, nil, errors.New("resolve error")
		},
	}
	cat := newTestable(r, newTestAsynxArrow(t), nil, nil)
	err := cat.Add(context.Background(), testNs())
	require.Error(t, err)
}

func TestAddArrow_GetReturnsNonErrNotFoundError(
	t *testing.T,
) {
	ns := testNs()
	axArrow := &arrowMocks.AsynxArrow{
		GetFn: func(
			ctx context.Context,
			id string,
		) (domain.Arrow, error) {
			return domain.Arrow{}, errors.New("connection error")
		},
	}
	r := &arrowStoreMocks.MockCQRS{
		ResolveInstallFn: func(
			ctx context.Context,
			reqNs domain.Namespace,
		) (domain.Namespace, *domain.Arrow, error) {
			return ns, testArrow(), nil
		},
	}
	cat := newTestable(r, axArrow, nil, nil)
	err := cat.Add(context.Background(), ns)
	require.Error(t, err)
}

func TestAddArrow_SendValidationError_ReturnsAlreadyExists(
	t *testing.T,
) {
	ns := testNs()
	axArrow := &arrowMocks.AsynxArrow{
		GetFn: func(
			ctx context.Context,
			id string,
		) (domain.Arrow, error) {
			return domain.Arrow{}, asynxModels.ErrNotFound
		},
		SendWaitFn: func(
			ctx context.Context,
			cmd asynxModels.Command[domain.Arrow],
		) (asynxModels.Event[domain.Arrow], error) {
			return asynxModels.Event[domain.Arrow]{}, asynxModels.ErrValidation
		},
	}
	r := &arrowStoreMocks.MockCQRS{
		ResolveInstallFn: func(
			ctx context.Context,
			reqNs domain.Namespace,
		) (domain.Namespace, *domain.Arrow, error) {
			return ns, testArrow(), nil
		},
	}
	cat := newTestable(r, axArrow, nil, nil)
	err := cat.Add(context.Background(), ns)
	require.Error(t, err)
	assert.True(t, errors.Is(err, apperrors.ErrAlreadyExists))
}

func TestAddArrow_SendPipelineFailedError_ReturnsAlreadyExists(
	t *testing.T,
) {
	ns := testNs()
	axArrow := &arrowMocks.AsynxArrow{
		GetFn: func(
			ctx context.Context,
			id string,
		) (domain.Arrow, error) {
			return domain.Arrow{}, asynxModels.ErrNotFound
		},
		SendWaitFn: func(
			ctx context.Context,
			cmd asynxModels.Command[domain.Arrow],
		) (asynxModels.Event[domain.Arrow], error) {
			return asynxModels.Event[domain.Arrow]{}, asynxModels.ErrPipelineFailed
		},
	}
	r := &arrowStoreMocks.MockCQRS{
		ResolveInstallFn: func(
			ctx context.Context,
			reqNs domain.Namespace,
		) (domain.Namespace, *domain.Arrow, error) {
			return ns, testArrow(), nil
		},
	}
	cat := newTestable(r, axArrow, nil, nil)
	err := cat.Add(context.Background(), ns)
	require.Error(t, err)
	assert.True(t, errors.Is(err, apperrors.ErrAlreadyExists))
}

func TestAddArrow_SendGenericError(
	t *testing.T,
) {
	ns := testNs()
	axArrow := &arrowMocks.AsynxArrow{
		GetFn: func(
			ctx context.Context,
			id string,
		) (domain.Arrow, error) {
			return domain.Arrow{}, asynxModels.ErrNotFound
		},
		SendWaitFn: func(
			ctx context.Context,
			cmd asynxModels.Command[domain.Arrow],
		) (asynxModels.Event[domain.Arrow], error) {
			return asynxModels.Event[domain.Arrow]{}, errors.New("generic send error")
		},
	}
	r := &arrowStoreMocks.MockCQRS{
		ResolveInstallFn: func(
			ctx context.Context,
			reqNs domain.Namespace,
		) (domain.Namespace, *domain.Arrow, error) {
			return ns, testArrow(), nil
		},
	}
	cat := newTestable(r, axArrow, nil, nil)
	err := cat.Add(context.Background(), ns)
	require.Error(t, err)
}

func TestAdd_RulesetRejectionMapsToInvalidManifest(
	t *testing.T,
) {
	r := &arrowStoreMocks.MockCQRS{
		ResolveInstallFn: func(
			_ context.Context,
			ns domain.Namespace,
		) (domain.Namespace, *domain.Arrow, error) {
			return ns, nil, fmt.Errorf("reader resolve install: %w", aerrors.RuleErrors{{
				Field:   "targets[linux/*].lifecycle.install[0].url",
				Rule:    "insufficient_coverage",
				Message: "missing coverage",
			}})
		},
	}
	cat := newTestable(r, newTestAsynxArrow(t), nil, nil)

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
			_ context.Context,
			ns domain.Namespace,
		) (domain.Namespace, *domain.Arrow, error) {
			return ns, nil, fmt.Errorf("reader resolve install: %w", ruleset.ErrNoSupportedPlatform)
		},
	}
	cat := newTestable(r, newTestAsynxArrow(t), nil, nil)

	err := cat.Add(context.Background(), testNs())

	require.Error(t, err)
	assert.ErrorIs(t, err, apperrors.ErrPlatformNotSupported)
}

func TestAdd_RemoteFailureMapsToFetchFailed(
	t *testing.T,
) {
	r := &arrowStoreMocks.MockCQRS{
		ResolveInstallFn: func(
			_ context.Context,
			ns domain.Namespace,
		) (domain.Namespace, *domain.Arrow, error) {
			return ns, nil, errors.New("resolver: fetch from manifold: 503 service unavailable")
		},
	}
	cat := newTestable(r, newTestAsynxArrow(t), nil, nil)

	err := cat.Add(context.Background(), testNs())

	require.Error(t, err)
	assert.ErrorIs(t, err, apperrors.ErrFetchFailed)
}

func TestAdd_ExistingSentinelIsPreserved(
	t *testing.T,
) {
	r := &arrowStoreMocks.MockCQRS{
		ResolveInstallFn: func(
			_ context.Context,
			ns domain.Namespace,
		) (domain.Namespace, *domain.Arrow, error) {
			return ns, nil, fmt.Errorf("reader resolve install: %w", apperrors.ErrNotFound)
		},
	}
	cat := newTestable(r, newTestAsynxArrow(t), nil, nil)

	err := cat.Add(context.Background(), testNs())

	require.Error(t, err)
	assert.ErrorIs(t, err, apperrors.ErrNotFound)
	assert.NotErrorIs(t, err, apperrors.ErrFetchFailed)
}

func TestAdd_DetectionFails_AddsNothing(
	t *testing.T,
) {
	ns := testNs()
	axArrow := newTestAsynxArrow(t)
	broken := errors.New("runtime store down")
	r := &arrowStoreMocks.MockCQRS{
		ResolveInstallFn: func(
			context.Context,
			domain.Namespace,
		) (domain.Namespace, *domain.Arrow, error) {
			return ns, testArrow(), nil
		},
	}
	cat := advance.New(r, axArrow, nil, nil, func(
		context.Context,
		domain.Namespace,
		*domain.Arrow,
	) error {
		return broken
	}, nil, door.New(), acceptsAll)

	require.ErrorIs(t, cat.Add(context.Background(), ns), broken)

	exists, err := axArrow.Exists(context.Background(), ns.String())
	require.NoError(t, err)
	assert.False(t, exists)
}

func TestAdd_ANameThatIsHeld_IsNotAdded(
	t *testing.T,
) {
	ns := testNs()
	axArrow := newTestAsynxArrow(t)
	r := &arrowStoreMocks.MockCQRS{ResolveInstallFn: func(context.Context, domain.Namespace) (domain.Namespace, *domain.Arrow, error) {
		return ns, testArrow(), nil
	}}
	held := &heldName{}
	cat := advance.New(r, axArrow, nil, nil, nil, nil, held, acceptsAll)

	require.ErrorIs(t, cat.Add(t.Context(), ns.BareNamespace()), apperrors.ErrStateViolation)
	assert.Equal(t, []string{"add " + ns.String()}, held.asked)

	exists, err := axArrow.Exists(t.Context(), ns.String())
	require.NoError(t, err)
	assert.False(t, exists)
}

type heldName struct {
	shutDoor

	asked []string
}

func (h *heldName) EnterRow(
	op string,
	ns domain.Namespace,
	_ *domain.Arrow,
) (leave func(), err error) {
	h.asked = append(h.asked, op+" "+ns.String())
	return nil, apperrors.ErrStateViolation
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
			cat := advance.New(r, axArrow, nil, nil, markingProbe(&probed), nil, door.New(), answering(tc.fit))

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

func answering(
	err error,
) advance.FitCheck {
	return func(
		context.Context,
		domain.Namespace,
		*domain.Arrow,
		*domain.Arrow,
	) error {
		return err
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
	older := domain.Arrow{Resolved: domain.Resolved{Ref: "v1", Commit: "c1"}, SelectorKind: domain.SelectorOrderedChannel}
	testCases := []struct {
		name string
		add  func(
			cat advance.Advancer,
		) error
		cacheErr error
	}{
		{name: "added by a person", add: added},
		{name: "a dependency", add: addedAsDependency},
		{name: "its manifest can't be kept", add: added, cacheErr: assert.AnError},
		{name: "the manifest of a dependency can't be kept", add: addedAsDependency, cacheErr: assert.AnError},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(
			t *testing.T,
		) {
			cached := []domain.Available{}
			axArrow := newTestAsynxArrow(t)
			cat := newTestable(offeringOlder(older, &cached, tc.cacheErr), axArrow, &mocks.Vault{}, nil, withFitCheck(answering(apperrors.ErrExtensionNotAccepted)))

			require.ErrorIs(t, tc.add(cat), tc.cacheErr)

			assert.Equal(t, []domain.Available{{Ref: "v1", Commit: "c1"}}, cached)
			row, err := axArrow.Get(t.Context(), testNs().String())
			assert.Equal(t, tc.cacheErr != nil, err != nil)
			assert.Equal(t, older.Resolved == row.Resolved, tc.cacheErr == nil)
		})
	}
}

func offeringOlder(
	older domain.Arrow,
	cached *[]domain.Available,
	cacheErr error,
) *arrowStoreMocks.MockCQRS {
	r := &arrowStoreMocks.MockCQRS{ResolveInstallFn: func(
		context.Context,
		domain.Namespace,
	) (domain.Namespace, *domain.Arrow, error) {
		return testNs(), testArrow(), nil
	}}
	r.NewestAcceptedFn = func(
		context.Context,
		domain.Namespace,
		domain.SelectorKind,
		func(
			ctx context.Context,
			arrow *domain.Arrow,
		) (bool, error),
	) (*domain.Arrow, error) {
		return &older, nil
	}
	r.CacheReleaseFn = func(
		_ context.Context,
		_ domain.Namespace,
		release domain.Available,
	) error {
		*cached = append(*cached, release)
		return cacheErr
	}
	return r
}
