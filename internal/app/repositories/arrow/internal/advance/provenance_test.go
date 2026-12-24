package advance_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rabbytesoftware/quiver.core/internal/app/models/manifest"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/arrow/internal/advance"
	arrowStoreMocks "github.com/rabbytesoftware/quiver.core/internal/app/repositories/arrow/internal/mocks"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	manifoldresolver "github.com/rabbytesoftware/quiver.core/internal/engine/manifold/resolver"
	"github.com/rabbytesoftware/quiver.core/internal/engine/vault"
	"github.com/rabbytesoftware/quiver.core/internal/mocks"
)

func cachedCopy(
	target domain.Available,
) func(context.Context, domain.Namespace, domain.Available) (*domain.Arrow, vault.ManifestFile, bool) {
	return func(_ context.Context, _ domain.Namespace, asked domain.Available) (*domain.Arrow, vault.ManifestFile, bool) {
		if asked != target {
			return nil, vault.ManifestFile{}, false
		}
		return adoptedManifest("Cached"), vault.ManifestFile{Content: []byte("cached"), Filename: "ARROW.md", Commit: target.Commit}, true
	}
}

type readingCase struct {
	name   string
	cached bool
	kept   *manifest.Fetched
	act    func(
		ctx context.Context,
		a advance.Advancer,
		kept *manifest.Fetched,
	) error
	want string
}

func rollingRelease() domain.Available {
	return domain.Available{Ref: "nightly-latest", Commit: "c2"}
}

func advancing(
	ctx context.Context,
	a advance.Advancer,
	kept *manifest.Fetched,
) error {
	return a.Advance(ctx, rollingNs(), rollingRelease(), kept)
}

func refreshing(
	ctx context.Context,
	a advance.Advancer,
	_ *manifest.Fetched,
) error {
	_, err := a.RefreshToTarget(ctx, rollingNs(), rollingRelease())
	return err
}

func TestTheTargetsManifest_ComesFromTheHostOnlyWhenItMust(
	t *testing.T,
) {
	kept := &manifest.Fetched{Arrow: adoptedManifest("Kept"), Raw: []byte("kept"), Filename: "ARROW.md", Release: rollingRelease()}
	testCases := []readingCase{
		{name: "an advance takes the cached one", cached: true, act: advancing, want: "Cached"},
		{name: "the cached one is newer than the kept one", cached: true, kept: kept, act: advancing, want: "Cached"},
		{name: "an advance takes the kept one", kept: kept, act: advancing, want: "Kept"},
		{name: "nothing is here", act: advancing, want: "Fetched"},
		{name: "a refresh always asks", cached: true, act: refreshing, want: "Fetched"},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(
			t *testing.T,
		) {
			checkReading(t, tc)
		})
	}
}

func checkReading(
	t *testing.T,
	tc readingCase,
) {
	ax := newTestAsynxArrow(t)
	seedSelectorRow(t, ax, rollingNs(), domain.SelectorChannel, domain.Resolved{Ref: "nightly-latest", Commit: "c1"})
	fetches := 0
	m := &mocks.Manifold{ResolveArrowAtCommitFn: func(
		context.Context,
		domain.Namespace,
		string,
		string,
	) (*domain.Arrow, []byte, string, error) {
		fetches++
		return adoptedManifest("Fetched"), []byte("fetched"), "ARROW.md", nil
	}}
	store := &arrowStoreMocks.MockCQRS{}
	if tc.cached {
		store.CachedAtCommitFn = cachedCopy(rollingRelease())
	}
	v := &mocks.Vault{}

	require.NoError(t, tc.act(t.Context(), newTestable(store, ax, v, m), tc.kept))

	row, err := ax.Get(t.Context(), rollingNs().String())
	require.NoError(t, err)
	assert.Equal(t, tc.want, row.Name)
	assert.Equal(t, tc.want == "Fetched", fetches == 1)
	require.NotEmpty(t, v.PutArrowFiles)
	last := v.PutArrowFiles[len(v.PutArrowFiles)-1]
	assert.Equal(t, rollingRelease(), domain.Available{Ref: last.Ref, Commit: last.Commit}, "the cache records the release it holds")
}

func TestRefreshToTarget_AbsentTargetIsRecorded(t *testing.T) {
	target := domain.Available{Ref: "nightly-latest", Commit: "c2"}
	ax := newTestAsynxArrow(t)
	seedSelectorRow(t, ax, rollingNs(), domain.SelectorChannel, domain.Resolved{Ref: "nightly-latest", Commit: "c1"})
	m := &mocks.Manifold{ResolveArrowAtCommitErr: manifoldresolver.ErrNotFound}
	r := &arrowStoreMocks.MockCQRS{}
	cat := newTestable(r, ax, &mocks.Vault{}, m)

	_, err := cat.RefreshToTarget(context.Background(), rollingNs(), target)

	require.Error(t, err)
	assert.Equal(t, []domain.Available{target}, r.RecordAbsentCalls)
}

// A re-check judges a target the way the periodic check does: one a fetch
// already found no manifest at is not offered, so the update bracket judging
// a row again after it could not stage the target stops offering it. Neither
// fetches a manifest.
func TestCheckAvailable_HoldsBackAKnownAbsentTarget(t *testing.T) {
	installed := domain.Resolved{Ref: "v1.0.0", Commit: "c100"}
	ahead := &domain.Available{Ref: "v1.1.0", Commit: "c110"}
	testCases := []struct {
		name     string
		absentAt domain.Available
		want     *domain.Available
	}{
		{name: "known empty at the target commit", absentAt: *ahead},
		{name: "known empty at another commit", absentAt: domain.Available{Ref: "v1.1.0", Commit: "c109"}, want: ahead},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			ctx := context.Background()
			axArrow := newTestAsynxArrow(t)
			seedSelectorRow(t, axArrow, stableNs(), domain.SelectorChannel, installed)
			fetches := 0
			m := &mocks.Manifold{
				SnapshotResult: stableSnapshot("v1.1.0", "c110"),
				ResolveArrowAtCommitFn: func(context.Context, domain.Namespace, string, string) (*domain.Arrow, []byte, string, error) {
					fetches++
					return adoptedManifest("Fetched"), []byte("fetched"), "ARROW.md", nil
				},
			}
			r := &arrowStoreMocks.MockCQRS{KnownAbsentFn: func(_ context.Context, _ domain.Namespace, target domain.Available) bool {
				return target == tc.absentAt
			}}
			cat := newTestable(r, axArrow, &mocks.Vault{}, m)

			got, err := cat.CheckAvailable(ctx, stableNs())

			require.NoError(t, err)
			assert.Equal(t, tc.want, got)
			assert.Zero(t, fetches)
		})
	}
}
