package advance_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	"github.com/rabbytesoftware/quiver.core/internal/app/models/manifest"
	arrowStoreMocks "github.com/rabbytesoftware/quiver.core/internal/app/repositories/arrow/internal/mocks"
	arrowstore "github.com/rabbytesoftware/quiver.core/internal/app/repositories/arrow/internal/store"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/mocks"
)

const (
	bareApp    = domain.Namespace("github.com/u/app")
	nightlyApp = domain.Namespace("github.com/u/app@nightly")
)

func storeWithNightly(
	installErr error,
	adoptErr error,
) *arrowStoreMocks.MockCQRS {
	resolved := domain.Resolved{Ref: "nightly", Commit: "c9", Fingerprint: "c9"}
	return &arrowStoreMocks.MockCQRS{
		ResolveInstallFn: func(context.Context, domain.Namespace) (domain.Namespace, *domain.Arrow, error) {
			return nightlyApp, &domain.Arrow{Resolved: resolved}, installErr
		},
		ResolveAdoptionFn: func(_ context.Context, ns domain.Namespace, _ string) (arrowstore.Adoption, error) {
			return arrowstore.Adoption{
				Identity: ns, Kind: domain.SelectorPointerChannel, Resolved: resolved, Manifest: []byte("nightly"), Filename: "ARROW.md",
			}, adoptErr
		},
	}
}

func TestFetchVersion_ReadsWhatTheSelectorPointsAt(
	t *testing.T,
) {
	m := &mocks.Manifold{ParseArrowFn: func([]byte) (*domain.Arrow, error) {
		return &domain.Arrow{ArrowMeta: domain.ArrowMeta{Name: "Nightly"}}, nil
	}}

	got, err := newTestable(storeWithNightly(nil, nil), newTestAsynxArrow(t), &mocks.Vault{}, m).FetchVersion(t.Context(), bareApp.WithRef("nightly"))

	require.NoError(t, err)
	assert.Equal(t, manifest.Fetched{
		Arrow: &domain.Arrow{
			Namespace: nightlyApp, ArrowMeta: domain.ArrowMeta{Name: "Nightly"}, SelectorKind: domain.SelectorPointerChannel,
			Resolved: domain.Resolved{Ref: "nightly", Commit: "c9", Fingerprint: "c9"},
		},
		Raw: []byte("nightly"), Filename: "ARROW.md", Release: domain.Available{Ref: "nightly", Commit: "c9"},
	}, got)
}

func TestFetchVersion_Failures(
	t *testing.T,
) {
	tests := []struct {
		name  string
		store *arrowStoreMocks.MockCQRS
		parse error
		want  error
	}{
		{"no such version", storeWithNightly(apperrors.ErrChannelNotFound, nil), nil, apperrors.ErrChannelNotFound},
		{"the host is silent", storeWithNightly(nil, assert.AnError), nil, apperrors.ErrFetchFailed},
		{"a manifest that can't be read", storeWithNightly(nil, nil), assert.AnError, apperrors.ErrInvalidManifest},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m := &mocks.Manifold{ParseArrowErr: tt.parse}

			_, err := newTestable(tt.store, newTestAsynxArrow(t), &mocks.Vault{}, m).FetchVersion(t.Context(), nightlyApp)

			assert.ErrorIs(t, err, tt.want)
		})
	}
}

func hostThatAnswers(
	err error,
) *mocks.Manifold {
	return &mocks.Manifold{ResolveArrowAtCommitFn: func(
		context.Context,
		domain.Namespace,
		string,
		string,
	) (*domain.Arrow, []byte, string, error) {
		return &domain.Arrow{}, []byte("again"), "ARROW.md", err
	}}
}

func TestRefetchVersion_AsksTheHostAndNoCopy(
	t *testing.T,
) {
	release := domain.Available{Ref: "nightly", Commit: "c9"}
	tests := []struct {
		name string
		err  error
		got  manifest.Fetched
		want error
	}{
		{name: "it is read again", got: manifest.Fetched{Arrow: &domain.Arrow{Namespace: nightlyApp}, Raw: []byte("again"), Filename: "ARROW.md", Release: release}},
		{name: "the host is silent", err: assert.AnError, want: apperrors.ErrFetchFailed},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m := hostThatAnswers(tt.err)

			got, err := newTestable(storeWithNightly(nil, nil), newTestAsynxArrow(t), &mocks.Vault{}, m).RefetchVersion(t.Context(), nightlyApp, release)

			require.ErrorIs(t, err, tt.want)
			assert.Equal(t, tt.got, got)
		})
	}
}

func TestHeldName_TakesNoNewRow(
	t *testing.T,
) {
	ax := newTestAsynxArrow(t)
	cat := newTestable(storeWithNightly(nil, nil), ax, &mocks.Vault{}, &mocks.Manifold{}, withNamesHeld(apperrors.ErrStateViolation))

	_, addErr := cat.AddDependency(t.Context(), nightlyApp)
	adoptErr := cat.AdoptInstalled(t.Context(), nightlyApp, "nightly")

	require.ErrorIs(t, addErr, apperrors.ErrStateViolation)
	require.ErrorIs(t, adoptErr, apperrors.ErrStateViolation)
	exists, err := ax.Exists(t.Context(), nightlyApp.String())
	require.NoError(t, err)
	assert.False(t, exists)
}

func TestHeldName_ARowThatIsThere_GetsNoNewNeed(
	t *testing.T,
) {
	release := domain.Available{Ref: "nightly", Commit: "c9"}
	ax, st, m := newTestAsynxArrow(t), storeWithNightly(nil, nil), hostThatAnswers(nil)
	free := newTestable(st, ax, &mocks.Vault{}, m)
	_, err := free.AddDependency(t.Context(), nightlyApp)
	require.NoError(t, err)
	before, err := ax.Get(t.Context(), nightlyApp.String())
	require.NoError(t, err)
	held := newTestable(st, ax, &mocks.Vault{}, m, withNamesHeld(apperrors.ErrStateViolation))

	_, addErr := held.AddDependency(t.Context(), nightlyApp)
	_, stageErr := held.StageTarget(t.Context(), nightlyApp, manifest.Fetched{Arrow: &domain.Arrow{}, Release: release})
	advanceErr := held.Advance(t.Context(), nightlyApp, release, nil)

	for name, err := range map[string]error{"add": addErr, "stage": stageErr, "advance": advanceErr} {
		assert.ErrorIs(t, err, apperrors.ErrStateViolation, name)
	}
	after, err := ax.Get(t.Context(), nightlyApp.String())
	require.NoError(t, err)
	assert.Equal(t, before, after)
}
