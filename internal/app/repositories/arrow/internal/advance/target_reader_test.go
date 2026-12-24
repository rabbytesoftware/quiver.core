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
	"github.com/rabbytesoftware/quiver.core/internal/app/models/manifest"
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

func TestFetchTarget_AHostThatDoesNotAnswer_WhatIsKnownCounts(
	t *testing.T,
) {
	read := manifest.Fetched{Arrow: namedAfter("c2"), Raw: []byte("read before"), Filename: "ARROW.md", Release: targetRelease}
	cached := manifest.Fetched{Arrow: namedAfter("c1"), Raw: []byte("c1"), Filename: "arrow.yaml", Release: installedRelease}
	testCases := []struct {
		name   string
		target domain.Available
		known  *manifest.Fetched
		want   manifest.Fetched
	}{
		{"what was read before", targetRelease, &read, read},
		{"what is cached", installedRelease, nil, cached},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			h := newGitHost(t)
			h.fails = assert.AnError

			fetched, err := h.FetchTarget(t.Context(), rollingNs(), tc.target, tc.known)

			require.NoError(t, err)
			assert.Equal(t, tc.want, fetched)
			assert.Equal(t, []string{tc.target.Commit}, h.asked, "the host is asked first")
		})
	}
}

func TestFetchTarget_AHostThatAnswers_IsBelieved(
	t *testing.T,
) {
	before := manifest.Fetched{Arrow: namedAfter("c2"), Raw: []byte("read before"), Release: targetRelease}

	fetched, err := newGitHost(t).FetchTarget(t.Context(), rollingNs(), targetRelease, &before)

	require.NoError(t, err)
	assert.Equal(t, []byte("c2"), fetched.Raw)
}

func TestFetchTarget_AFailureThatIsNoSilence_IsAFailure(
	t *testing.T,
) {
	known := &manifest.Fetched{Arrow: namedAfter("c2"), Release: targetRelease}
	testCases := []struct {
		name  string
		known *manifest.Fetched
		fails error
		want  error
	}{
		{"a version that was never read", nil, assert.AnError, apperrors.ErrFetchFailed},
		{"a version that is gone", known, manifoldresolver.ErrNotFound, apperrors.ErrNotFound},
		{"a manifest that is wrong now", known, apperrors.ErrInvalidManifest, apperrors.ErrInvalidManifest},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			h := newGitHost(t)
			h.fails = tc.fails

			_, err := h.FetchTarget(t.Context(), rollingNs(), targetRelease, tc.known)

			require.ErrorIs(t, err, tc.want)
		})
	}
}

func TestFetchTarget_WhoeverAskedIsGone_IsAFailure(
	t *testing.T,
) {
	h := newGitHost(t)
	h.fails = context.Canceled
	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	_, err := h.FetchTarget(ctx, rollingNs(), installedRelease, nil)

	require.ErrorIs(t, err, context.Canceled)
}

func silentHost(
	t *testing.T,
) advance.Advancer {
	t.Helper()
	row := domain.Arrow{Namespace: rollingNs(), SelectorKind: domain.SelectorPointerChannel}
	exists := &arrowMocks.AsynxArrow{
		ExistsFn: func(context.Context, string) (bool, error) { return true, nil },
		GetFn:    func(context.Context, string) (domain.Arrow, error) { return row, nil },
	}
	silent := &mocks.Manifold{
		ResolveArrowAtCommitFn: func(ctx context.Context, _ domain.Namespace, _, _ string) (*domain.Arrow, []byte, string, error) {
			<-ctx.Done()
			return nil, nil, "", ctx.Err()
		},
		SnapshotFn: func(ctx context.Context, _ domain.Namespace) (domain.RefSnapshot, error) {
			<-ctx.Done()
			return domain.RefSnapshot{}, ctx.Err()
		},
	}
	return newTestable(&arrowStoreMocks.MockCQRS{}, exists, &mocks.Vault{}, silent)
}

func TestAHostThatNeverAnswers_IsWaitedForTenSeconds(
	t *testing.T,
) {
	known := manifest.Fetched{Arrow: namedAfter("c2"), Release: targetRelease}
	testCases := []struct {
		name string
		ask  func(ctx context.Context, cat advance.Advancer) error
		want error
	}{
		{"the manifest of a version", func(ctx context.Context, cat advance.Advancer) error {
			_, err := cat.FetchTarget(ctx, rollingNs(), targetRelease, &known)
			return err
		}, nil},
		{"where a version stands", func(ctx context.Context, cat advance.Advancer) error {
			_, err := cat.TargetUnmoved(ctx, rollingNs(), targetRelease)
			return err
		}, apperrors.ErrFetchFailed},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) { checkWaitsTenSeconds(t, tc.ask, tc.want) })
	}
}

func checkWaitsTenSeconds(
	t *testing.T,
	ask func(ctx context.Context, cat advance.Advancer) error,
	want error,
) {
	t.Helper()
	synctest.Test(t, func(t *testing.T) {
		asked := time.Now()

		err := ask(t.Context(), silentHost(t))

		require.ErrorIs(t, err, want)
		assert.Equal(t, 10*time.Second, time.Since(asked))
	})
}
