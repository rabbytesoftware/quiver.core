package store_test

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	"github.com/rabbytesoftware/quiver.core/internal/app/models"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/engine/vault"
	"github.com/rabbytesoftware/quiver.core/internal/mocks"
)

func nightlyRelease() models.Release {
	return models.Release{
		SelectorKind: domain.SelectorPointerChannel,
		Target:       domain.Available{Ref: "nightly", Commit: "c9"},
		Manifest:     []byte("the manifest"),
		Filename:     "arrow.yaml",
	}
}

func offlineManifold() *mocks.Manifold {
	offline := errors.New("offline")
	return &mocks.Manifold{
		SnapshotErr:             offline,
		ResolveArrowAtCommitErr: offline,
		ParseArrowResult:        &domain.Arrow{ArrowMeta: domain.ArrowMeta{Name: "crowbar"}},
	}
}

func TestResolveRelease_NeedsNoHost(
	t *testing.T,
) {
	ctx := context.Background()
	v := realVault(t)
	identity := selectorBare.WithRef("nightly")
	r := newTestReaderWithVaultManifold(t, v, offlineManifold())

	got, err := r.ResolveRelease(ctx, identity, nightlyRelease())

	require.NoError(t, err)
	assert.Equal(t, &domain.Arrow{
		Namespace:    identity,
		ArrowMeta:    domain.ArrowMeta{Name: "crowbar"},
		SelectorKind: domain.SelectorPointerChannel,
		Resolved:     domain.Resolved{Ref: "nightly", Commit: "c9", Fingerprint: "c9"},
	}, got)
	cached, err := v.GetArrow(ctx, identity)
	require.NoError(t, err)
	assert.Equal(t, nightlyRelease(), models.Release{
		SelectorKind: domain.SelectorPointerChannel,
		Target:       domain.Available{Ref: cached.Ref, Commit: cached.Commit},
		Manifest:     cached.Content,
		Filename:     cached.Filename,
	})
}

func TestResolveRelease_Failures(
	t *testing.T,
) {
	full := errors.New("disk full")
	unreadable := offlineManifold()
	unreadable.ParseArrowErr = errors.New("not yaml")
	tests := []struct {
		name     string
		vault    vault.Vault
		manifold *mocks.Manifold
		filename string
		want     error
	}{
		{name: "no file name", vault: &mocks.Vault{}, manifold: offlineManifold(), want: apperrors.ErrInvalidManifest},
		{
			name:     "a manifest that can't be read",
			vault:    &mocks.Vault{},
			manifold: unreadable,
			filename: "arrow.yaml",
			want:     apperrors.ErrInvalidManifest,
		},
		{
			name:     "the earlier copy can't be removed",
			vault:    &mocks.Vault{DeleteArrowErr: full},
			manifold: offlineManifold(),
			filename: "arrow.yaml",
			want:     full,
		},
		{
			name:     "the copy can't be kept",
			vault:    &mocks.Vault{PutArrowErr: full},
			manifold: offlineManifold(),
			filename: "arrow.yaml",
			want:     full,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			release := nightlyRelease()
			release.Filename = tt.filename
			r := newTestReaderWithVaultManifold(t, tt.vault, tt.manifold)

			got, err := r.ResolveRelease(context.Background(), selectorBare.WithRef("nightly"), release)

			require.ErrorIs(t, err, tt.want)
			assert.Nil(t, got)
		})
	}
}
