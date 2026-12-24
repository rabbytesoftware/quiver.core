package advance_test

import (
	"context"
	"testing"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	arrowMocks "github.com/rabbytesoftware/quiver.core/internal/app/mocks"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/arrow/internal/advance"
	arrowStoreMocks "github.com/rabbytesoftware/quiver.core/internal/app/repositories/arrow/internal/mocks"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	manifoldresolver "github.com/rabbytesoftware/quiver.core/internal/engine/manifold/resolver"
	"github.com/rabbytesoftware/quiver.core/internal/engine/vault"
	"github.com/rabbytesoftware/quiver.core/internal/mocks"
)

var (
	installedRelease = domain.Available{Ref: "nightly-latest", Commit: "c1"}
	targetRelease    = domain.Available{Ref: "nightly-latest", Commit: "c2"}
)

type gitHost struct {
	advance.Advancer
	fails error
	asked []string
}

func newGitHost(
	t *testing.T,
) *gitHost {
	t.Helper()
	h := &gitHost{}
	axArrow := newTestAsynxArrow(t)
	seedSelectorRow(t, axArrow, rollingNs(), domain.SelectorPointerChannel, domain.Resolved{Ref: "nightly-latest", Commit: "c1"})
	files := &mocks.Vault{PutArrowFiles: []vault.ManifestFile{{Commit: "c1", Content: []byte("c1"), Filename: "arrow.yaml"}}}
	store := &arrowStoreMocks.MockCQRS{
		CachedAtCommitFn: func(_ context.Context, _ domain.Namespace, at domain.Available) (*domain.Arrow, vault.ManifestFile, bool) {
			inVault := files.PutArrowFiles[len(files.PutArrowFiles)-1]
			return namedAfter(at.Commit), inVault, inVault.Commit == at.Commit
		},
	}
	h.Advancer = newTestable(store, axArrow, files, &mocks.Manifold{ResolveArrowAtCommitFn: h.answer})
	return h
}

func (h *gitHost) answer(
	_ context.Context,
	_ domain.Namespace,
	_ string,
	commit string,
) (*domain.Arrow, []byte, string, error) {
	h.asked = append(h.asked, commit)
	if h.fails != nil {
		return nil, nil, "", h.fails
	}
	return namedAfter(commit), []byte(commit), "arrow.yaml", nil
}

func namedAfter(
	commit string,
) *domain.Arrow {
	return &domain.Arrow{Namespace: rollingNs(), ArrowMeta: domain.ArrowMeta{Name: "at " + commit}}
}

func TestFetchTarget_AHostThatStopsAnswering_TheManifestThatWasReadCounts(
	t *testing.T,
) {
	h := newGitHost(t)
	read, err := h.FetchTarget(t.Context(), rollingNs(), targetRelease)
	require.NoError(t, err)
	h.fails = assert.AnError

	again, err := h.FetchTarget(t.Context(), rollingNs(), targetRelease)

	require.NoError(t, err)
	assert.Equal(t, read, again)
	assert.Equal(t, []string{"c2", "c2"}, h.asked, "the host is asked first")
}

func TestFetchTarget_AFailureThatIsNoSilence_IsAFailure(
	t *testing.T,
) {
	other := domain.Available{Ref: "nightly-latest", Commit: "c3"}
	testCases := []struct {
		name   string
		target domain.Available
		fails  error
		want   error
	}{
		{"a version that was never read", other, assert.AnError, apperrors.ErrFetchFailed},
		{"a version that is gone", targetRelease, manifoldresolver.ErrNotFound, apperrors.ErrNotFound},
		{"a manifest that is wrong now", targetRelease, apperrors.ErrInvalidManifest, apperrors.ErrInvalidManifest},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			h := newGitHost(t)
			_, err := h.FetchTarget(t.Context(), rollingNs(), targetRelease)
			require.NoError(t, err)
			h.fails = tc.fails

			_, err = h.FetchTarget(t.Context(), rollingNs(), tc.target)

			require.ErrorIs(t, err, tc.want)
		})
	}
}

func TestFetchTarget_WhoeverAskedIsGone_IsAFailure(
	t *testing.T,
) {
	h := newGitHost(t)
	_, err := h.FetchTarget(t.Context(), rollingNs(), targetRelease)
	require.NoError(t, err)
	h.fails = context.Canceled
	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	_, err = h.FetchTarget(ctx, rollingNs(), targetRelease)

	require.ErrorIs(t, err, context.Canceled)
}

func TestRefreshToTarget_AHostThatStopsAnswering_TheInstalledManifestComesBack(
	t *testing.T,
) {
	h := newGitHost(t)
	target, err := h.FetchTarget(t.Context(), rollingNs(), targetRelease)
	require.NoError(t, err)
	_, err = h.StageTarget(t.Context(), rollingNs(), target)
	require.NoError(t, err)
	h.fails = assert.AnError

	restored, err := h.RefreshToTarget(t.Context(), rollingNs(), installedRelease)

	require.NoError(t, err)
	assert.Equal(t, "at c1", restored.Name)
}

func TestAdvance_WhatWasReadBefore_IsForgotten(
	t *testing.T,
) {
	h := newGitHost(t)
	target, err := h.FetchTarget(t.Context(), rollingNs(), targetRelease)
	require.NoError(t, err)
	_, err = h.StageTarget(t.Context(), rollingNs(), target)
	require.NoError(t, err)
	require.NoError(t, h.Advance(t.Context(), rollingNs(), targetRelease))
	h.fails = assert.AnError

	_, err = h.FetchTarget(t.Context(), rollingNs(), installedRelease)

	require.ErrorIs(t, err, apperrors.ErrFetchFailed)
}

func TestFetchTarget_AHostThatNeverAnswers_IsWaitedForTenSeconds(
	t *testing.T,
) {
	read := namedAfter("c2")
	store := &arrowStoreMocks.MockCQRS{
		CachedAtCommitFn: func(context.Context, domain.Namespace, domain.Available) (*domain.Arrow, vault.ManifestFile, bool) {
			return read, vault.ManifestFile{}, true
		},
	}
	silent := &mocks.Manifold{
		ResolveArrowAtCommitFn: func(ctx context.Context, _ domain.Namespace, _, _ string) (*domain.Arrow, []byte, string, error) {
			<-ctx.Done()
			return nil, nil, "", ctx.Err()
		},
	}
	exists := &arrowMocks.AsynxArrow{ExistsFn: func(context.Context, string) (bool, error) { return true, nil }}
	synctest.Test(t, func(t *testing.T) {
		cat := newTestable(store, exists, &mocks.Vault{}, silent)
		asked := time.Now()

		fetched, err := cat.FetchTarget(t.Context(), rollingNs(), targetRelease)

		require.NoError(t, err)
		assert.Same(t, read, fetched.Arrow)
		assert.Equal(t, 10*time.Second, time.Since(asked))
	})
}
