package advance_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/arrow/internal/advance"
	arrowStoreMocks "github.com/rabbytesoftware/quiver.core/internal/app/repositories/arrow/internal/mocks"
	arrowstore "github.com/rabbytesoftware/quiver.core/internal/app/repositories/arrow/internal/store"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/mocks"
)

func jiraAt(
	name string,
	commit string,
	available *domain.Available,
) *domain.Arrow {
	release := jiraManifest(name)
	release.Resolved = domain.Resolved{Ref: "nightly-latest", Commit: commit, Fingerprint: commit}
	release.Available = available
	return release
}

type releases struct {
	arrowStoreMocks.MockReleases

	cached []domain.Available
}

func releasing(
	listed ...*domain.Arrow,
) *releases {
	r := &releases{}
	r.NewestAcceptedFn = func(ctx context.Context, _ domain.Namespace, _ domain.SelectorKind, check arrowstore.AcceptFunc) (*domain.Arrow, error) {
		return firstAccepted(ctx, listed, check)
	}
	r.CacheReleaseFn = func(_ context.Context, _ domain.Namespace, release domain.Available) error {
		r.cached = append(r.cached, release)
		return nil
	}
	return r
}

func firstAccepted(
	ctx context.Context,
	listed []*domain.Arrow,
	check arrowstore.AcceptFunc,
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
	newest, older := jiraAt("New", "c2", nil), jiraAt("Old", "c1", nil)
	testCases := []struct {
		name       string
		check      advance.FitCheck
		listed     []*domain.Arrow
		want       *domain.Arrow
		wantErr    error
		wantCached []domain.Available
	}{
		{"the newest", accepts("New", refusal), []*domain.Arrow{newest, older}, newest, nil, nil},
		{"an older one", accepts("Old", refusal), []*domain.Arrow{newest, older}, older, nil, []domain.Available{{Ref: "nightly-latest", Commit: "c1"}}},
		{"none", accepts("Other", refusal), []*domain.Arrow{newest, older}, nil, refusal, nil},
		{"only one release", accepts("Old", refusal), nil, nil, refusal, nil},
		{"the parent cannot be read", accepts("Old", assert.AnError), []*domain.Arrow{newest, older}, nil, assert.AnError, nil},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			r := releasing(tc.listed...)

			got, err := advance.NewestFitting(t.Context(), r, tc.check, rollingNs(), newest)

			assert.Equal(t, tc.wantErr, err)
			assert.Equal(t, tc.want, got)
			assert.Equal(t, tc.wantCached, r.cached)
		})
	}
}

func TestNewestFitting_AReleaseThatCannotBeReadIsAnError(
	t *testing.T,
) {
	older := jiraAt("Old", "c1", nil)
	notCached, notRead := releasing(older), &releases{}
	notCached.CacheReleaseFn = func(context.Context, domain.Namespace, domain.Available) error { return assert.AnError }
	notRead.NewestAcceptedFn = func(context.Context, domain.Namespace, domain.SelectorKind, arrowstore.AcceptFunc) (*domain.Arrow, error) {
		return nil, assert.AnError
	}
	check := accepts("Old", refuseAll(t.Context(), rollingNs(), nil, nil))
	for name, r := range map[string]*releases{"its manifest": notCached, "the list": notRead} {
		t.Run(name, func(t *testing.T) {
			_, err := advance.NewestFitting(t.Context(), r, check, rollingNs(), jiraAt("New", "c2", nil))

			require.ErrorIs(t, err, assert.AnError)
			assert.ErrorIs(t, err, apperrors.ErrFetchFailed)
		})
	}
}

func TestAdvanceToAccepted(
	t *testing.T,
) {
	newest := domain.Available{Ref: "nightly-latest", Commit: "c3"}
	testCases := []struct {
		name          string
		listed        []*domain.Arrow
		wantFound     bool
		wantCommit    string
		wantAvailable *domain.Available
	}{
		{"another release", []*domain.Arrow{jiraAt("Old", "c0", &newest)}, true, "c0", &newest},
		{"the one it has", []*domain.Arrow{jiraAt("Old", "c1", &newest)}, true, "c1", &newest},
		{"none", nil, false, "c1", nil},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			axArrow := newTestAsynxArrow(t)
			seedExtension(t, axArrow)
			r := &arrowStoreMocks.MockCQRS{MockReleases: releasing(tc.listed...).MockReleases}
			cat := newTestable(r, axArrow, &mocks.Vault{}, manifoldThatServes("Old"))

			found, err := cat.AdvanceToAccepted(t.Context(), rollingNs(), func(extension domain.Arrow) bool { return extension.Name == "Old" })

			require.NoError(t, err)
			assert.Equal(t, tc.wantFound, found)
			row := rowOf(t, axArrow)
			assert.Equal(t, tc.wantCommit, row.Resolved.Commit)
			assert.Equal(t, tc.wantAvailable, row.Available)
		})
	}
}

func TestAdvanceToAccepted_Refused(
	t *testing.T,
) {
	anything := func(domain.Arrow) bool { return true }
	without := newTestable(&arrowStoreMocks.MockCQRS{}, newTestAsynxArrow(t), &mocks.Vault{}, nil)
	axArrow, down := newTestAsynxArrow(t), &arrowStoreMocks.MockCQRS{}
	seedExtension(t, axArrow)
	down.NewestAcceptedFn = func(context.Context, domain.Namespace, domain.SelectorKind, arrowstore.AcceptFunc) (*domain.Arrow, error) {
		return nil, assert.AnError
	}

	_, noRow := without.AdvanceToAccepted(t.Context(), rollingNs(), anything)
	_, notRead := newTestable(down, axArrow, &mocks.Vault{}, nil).AdvanceToAccepted(t.Context(), rollingNs(), anything)
	refused := &arrowStoreMocks.MockCQRS{MockReleases: releasing(jiraAt("Old", "c0", nil)).MockReleases}
	_, notAccepted := newTestable(refused, axArrow, &mocks.Vault{}, manifoldThatServes("Old"), withFitCheck(refuseAll)).
		AdvanceToAccepted(t.Context(), rollingNs(), anything)

	require.ErrorIs(t, noRow, apperrors.ErrNotFound)
	require.ErrorIs(t, notRead, assert.AnError)
	assert.ErrorIs(t, notAccepted, apperrors.ErrExtensionNotAccepted)
}
