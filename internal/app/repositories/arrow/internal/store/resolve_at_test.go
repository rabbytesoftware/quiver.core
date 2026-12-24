package store_test

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	manifoldresolver "github.com/rabbytesoftware/quiver.core/internal/engine/manifold/resolver"
	"github.com/rabbytesoftware/quiver.core/internal/mocks"
)

func TestResolveAt_ReadsTheReleaseItIsGiven(
	t *testing.T,
) {
	tests := []struct {
		name     string
		identity domain.Namespace
		target   domain.Available
		wantKind domain.SelectorKind
	}{
		{
			name:     "a channel that moved on since",
			identity: selectorBare.WithRef("stable"),
			target:   domain.Available{Ref: "v1.3.0", Commit: "c130"},
			wantKind: domain.SelectorOrderedChannel,
		},
		{
			name:     "a rolling tag that moved on since",
			identity: selectorBare.WithRef("nightly"),
			target:   domain.Available{Ref: "nightly", Commit: "cbefore"},
			wantKind: domain.SelectorPointerChannel,
		},
		{
			name:     "one version",
			identity: selectorBare.WithRef("v1.2.0"),
			target:   domain.Available{Ref: "v1.2.0", Commit: "c120"},
			wantKind: domain.SelectorTagPin,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctx := context.Background()
			var fetched []commitFetch
			v := realVault(t)
			r := newTestReaderWithVaultManifold(t, v, selectorManifold(selectorSnapshot(), &fetched))

			got, err := r.ResolveAt(ctx, tt.identity, tt.target, absent)

			require.NoError(t, err)
			assert.Equal(t, &domain.Arrow{
				Namespace:    tt.identity,
				ArrowMeta:    domain.ArrowMeta{Name: "crowbar"},
				SelectorKind: tt.wantKind,
				Resolved:     domain.Resolved{Ref: tt.target.Ref, Commit: tt.target.Commit, Fingerprint: tt.target.Commit},
			}, got)
			assert.Equal(t, []commitFetch{{ns: tt.identity, ref: tt.target.Ref, commit: tt.target.Commit}}, fetched)
			cached, err := v.GetArrow(ctx, tt.identity)
			require.NoError(t, err)
			assert.Equal(t, tt.target, domain.Available{Ref: cached.Ref, Commit: cached.Commit})
		})
	}
}

func TestResolveAt_ReadsItsOwnCopyWithoutTheHost(
	t *testing.T,
) {
	ctx := context.Background()
	fetched := 0
	v := realVault(t)
	identity := selectorBare.WithRef("stable")
	cachedAt(t, v, identity, stableTarget)
	r := newTestReaderWithVaultManifold(t, v, countingFetches(selectorSnapshot(), nil, &fetched))

	got, err := r.ResolveAt(ctx, identity, stableTarget, absent)

	require.NoError(t, err)
	assert.Equal(t, "crowbar", got.Name)
	assert.Zero(t, fetched)
}

func TestResolveAt_Errors(
	t *testing.T,
) {
	offline := errors.New("offline")
	tests := []struct {
		name     string
		identity domain.Namespace
		manifold *mocks.Manifold
		want     error
	}{
		{
			name:     "a version the host doesn't have",
			identity: selectorBare.WithRef("gone"),
			manifold: &mocks.Manifold{SnapshotResult: selectorSnapshot()},
			want:     apperrors.ErrInvalidNamespace,
		},
		{
			name:     "no version",
			identity: selectorBare,
			manifold: &mocks.Manifold{SnapshotResult: selectorSnapshot()},
			want:     apperrors.ErrInvalidNamespace,
		},
		{
			name:     "a host that doesn't answer",
			identity: selectorBare.WithRef("stable"),
			manifold: &mocks.Manifold{SnapshotErr: offline},
			want:     offline,
		},
		{
			name:     "a release without a manifest",
			identity: selectorBare.WithRef("stable"),
			manifold: &mocks.Manifold{
				SnapshotResult:          selectorSnapshot(),
				ResolveArrowAtCommitErr: manifoldresolver.ErrNotFound,
			},
			want: apperrors.ErrNotFound,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := newTestReaderWithVaultManifold(t, realVault(t), tt.manifold)

			got, err := r.ResolveAt(context.Background(), tt.identity, stableTarget, absent)

			require.ErrorIs(t, err, tt.want)
			assert.Nil(t, got)
		})
	}
}
