package advance_test

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/arrow/internal/acceptance"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/arrow/internal/advance"
	arrowStoreMocks "github.com/rabbytesoftware/quiver.core/internal/app/repositories/arrow/internal/mocks"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/mocks"
)

func jiraAt(
	name string,
	commit string,
) *domain.Arrow {
	release := jiraManifest(name)
	release.Resolved = domain.Resolved{Ref: "nightly-latest", Commit: commit, Fingerprint: commit}
	return release
}

type releases struct {
	arrowStoreMocks.MockReleases
}

func choosing(
	t *testing.T,
	listed *releases,
	check advance.FitCheck,
) advance.Advancer {
	t.Helper()
	store := &arrowStoreMocks.MockCQRS{MockReleases: listed.MockReleases}
	return newTestable(store, newTestAsynxArrow(t), &mocks.Vault{}, nil, withFitCheck(check))
}

func releasing(
	listed ...*domain.Arrow,
) *releases {
	r := &releases{}
	r.NewestAcceptedFn = func(ctx context.Context, _ domain.Namespace, _ domain.SelectorKind, check func(context.Context, *domain.Arrow) (bool, error)) (*domain.Arrow, error) {
		return firstAccepted(ctx, listed, check)
	}
	return r
}

func firstAccepted(
	ctx context.Context,
	listed []*domain.Arrow,
	check func(context.Context, *domain.Arrow) (bool, error),
) (*domain.Arrow, error) {
	for _, arrow := range listed {
		accepted, err := check(ctx, arrow)
		if err != nil {
			return nil, err
		}
		if accepted {
			return arrow, nil
		}
	}
	return nil, nil
}

func accepts(
	name string,
	otherwise error,
) advance.FitCheck {
	return func(
		_ context.Context,
		_ domain.Namespace,
		_ *domain.Arrow,
		brought *domain.Arrow,
	) error {
		if brought.Name == name {
			return nil
		}
		return otherwise
	}
}

func TestNewestFitting(
	t *testing.T,
) {
	refusal := refuseAll(t.Context(), rollingNs(), nil, nil)
	newest, older := jiraAt("New", "c2"), jiraAt("Old", "c1")
	testCases := []struct {
		name    string
		check   advance.FitCheck
		listed  []*domain.Arrow
		want    *domain.Arrow
		wantErr error
	}{
		{"the newest", accepts("New", refusal), []*domain.Arrow{newest, older}, newest, nil},
		{"an older one", accepts("Old", refusal), []*domain.Arrow{newest, older}, older, nil},
		{"none", accepts("Other", refusal), []*domain.Arrow{newest, older}, nil, refusal},
		{"only one release", accepts("Old", refusal), nil, nil, refusal},
		{"the parent cannot be read", accepts("Old", assert.AnError), []*domain.Arrow{newest, older}, nil, assert.AnError},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := choosing(t, releasing(tc.listed...), tc.check).NewestFitting(t.Context(), rollingNs(), newest)

			assert.Equal(t, tc.wantErr, err)
			assert.Equal(t, tc.want, got)
		})
	}
}

func TestNewestFitting_ReleasesThatCannotBeReadAreAnError(
	t *testing.T,
) {
	down := &releases{}
	down.NewestAcceptedFn = func(context.Context, domain.Namespace, domain.SelectorKind, func(context.Context, *domain.Arrow) (bool, error)) (*domain.Arrow, error) {
		return nil, assert.AnError
	}

	_, err := choosing(t, down, refuseAll).NewestFitting(t.Context(), rollingNs(), jiraAt("New", "c2"))

	require.ErrorIs(t, err, assert.AnError)
	assert.ErrorIs(t, err, apperrors.ErrFetchFailed)
}

func isOld(
	extension domain.Arrow,
) bool {
	return extension.Name == "Old"
}

type parentRows map[domain.Namespace][]domain.Arrow

func (r parentRows) Versions(
	_ context.Context,
	ns domain.Namespace,
) ([]domain.Arrow, error) {
	return r[ns], nil
}

func TestNewestFitting_AnOlderReleaseExtendsTheSameArrow(
	t *testing.T,
) {
	const crowbar = domain.Namespace("github.com/char2cs/crowbar")
	rows := parentRows{crowbar: {{Namespace: crowbar + "@stable", Extensions: []domain.ExtensionType{{Key: "theme"}}}}}
	check := acceptance.New(rows, nil, domain.CurrentOS()).Check
	newest := &domain.Arrow{ArrowMeta: domain.ArrowMeta{Name: "New"}, Extends: &domain.Extends{Arrow: crowbar, Type: "gone"}}
	testCases := []struct {
		name    string
		extends *domain.Extends
		fits    bool
	}{
		{"the same", &domain.Extends{Arrow: crowbar, Type: "theme"}, true},
		{"nothing", nil, false},
		{"another one that isn't in the library", &domain.Extends{Arrow: "github.com/acme/other", Type: "theme"}, false},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			older := &domain.Arrow{ArrowMeta: domain.ArrowMeta{Name: "Old"}, Extends: tc.extends}

			_, err := choosing(t, releasing(newest, older), check).NewestFitting(t.Context(), rollingNs(), newest)

			assert.Equal(t, tc.fits, err == nil)
			assert.Equal(t, tc.fits, !errors.Is(err, apperrors.ErrExtensionNotAccepted))
		})
	}
}

func TestNewestAccepted(
	t *testing.T,
) {
	old := jiraAt("Old", "c0")
	axArrow := newTestAsynxArrow(t)
	before := seedExtension(t, axArrow)
	r := &arrowStoreMocks.MockCQRS{MockReleases: releasing(jiraAt("New", "c3"), old).MockReleases}
	down := &arrowStoreMocks.MockCQRS{}
	down.NewestAcceptedFn = func(context.Context, domain.Namespace, domain.SelectorKind, func(context.Context, *domain.Arrow) (bool, error)) (*domain.Arrow, error) {
		return nil, assert.AnError
	}

	found, err := newTestable(r, axArrow, &mocks.Vault{}, nil).NewestAccepted(t.Context(), rollingNs(), isOld)
	_, notRead := newTestable(down, axArrow, &mocks.Vault{}, nil).NewestAccepted(t.Context(), rollingNs(), isOld)
	_, noRow := newTestable(r, newTestAsynxArrow(t), &mocks.Vault{}, nil).NewestAccepted(t.Context(), rollingNs(), isOld)

	require.NoError(t, err)
	assert.Equal(t, old, found)
	assert.Equal(t, before, rowOf(t, axArrow))
	require.ErrorIs(t, notRead, assert.AnError)
	assert.ErrorIs(t, noRow, apperrors.ErrNotFound)
}

func findingNewer(
	t *testing.T,
	ahead domain.Available,
	found *domain.Arrow,
	err error,
) func(context.Context, domain.Arrow, domain.Available, func(context.Context, *domain.Arrow) (bool, error)) (*domain.Arrow, error) {
	return func(_ context.Context, current domain.Arrow, asked domain.Available, _ func(context.Context, *domain.Arrow) (bool, error)) (*domain.Arrow, error) {
		assert.Equal(t, rollingNs(), current.Namespace)
		assert.Equal(t, ahead, asked)
		return found, err
	}
}

func TestRecordAvailable_OfAnExtensionIsTheNewestNewerReleaseThatFits(
	t *testing.T,
) {
	ahead, fits := &domain.Available{Ref: "nightly-latest", Commit: "c3"}, &domain.Available{Ref: "nightly-latest", Commit: "c2"}
	testCases := []struct {
		name    string
		found   *domain.Arrow
		readErr error
		want    *domain.Available
	}{
		{"one fits", jiraAt("Old", "c2"), nil, fits},
		{"none fits", nil, nil, nil},
		{"the releases cannot be read", nil, assert.AnError, nil},
	}
	judge := func(domain.Arrow) (*domain.Available, bool, error) { return ahead, true, nil }
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			axArrow, r := newTestAsynxArrow(t), &arrowStoreMocks.MockCQRS{}
			seedExtension(t, axArrow)
			r.NewerAcceptedFn = findingNewer(t, *ahead, tc.found, tc.readErr)

			got, _, err := newTestable(r, axArrow, &mocks.Vault{}, nil).RecordAvailable(t.Context(), rollingNs(), judge)

			require.ErrorIs(t, err, tc.readErr)
			assert.Equal(t, tc.want, got)
			assert.Equal(t, tc.want, rowOf(t, axArrow).Available)
		})
	}
}

func TestAdopt_AParentWhoseExtensionsWouldStopFitting_IsNotTouched(
	t *testing.T,
) {
	axArrow := newTestAsynxArrow(t)
	seedSelectorRow(t, axArrow, stableNs(), domain.SelectorChannel, domain.Resolved{Ref: "v1", Commit: "c1"})
	before, err := axArrow.Get(t.Context(), stableNs().String())
	require.NoError(t, err)
	stranded := func(_ context.Context, parent domain.Namespace, brought *domain.Arrow) error {
		assert.Equal(t, stableNs(), parent)
		assert.Equal(t, "New", brought.Name)
		return apperrors.ErrExtensionNotAccepted
	}
	cat := newTestable(&arrowStoreMocks.MockCQRS{}, axArrow, &mocks.Vault{}, failOnNetworkManifold(t, adoptedManifest("New")), withStrandedCheck(stranded))

	err = cat.Adopt(t.Context(), stableNs(), domain.SelectorChannel, domain.Resolved{Ref: "v2", Commit: "c2"}, []byte("raw"), "ARROW.md")

	require.ErrorIs(t, err, apperrors.ErrExtensionNotAccepted)
	after, err := axArrow.Get(t.Context(), stableNs().String())
	require.NoError(t, err)
	assert.Equal(t, before, after)
}
