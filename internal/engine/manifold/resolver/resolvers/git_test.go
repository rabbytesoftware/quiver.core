package resolvers

import (
	"context"
	"errors"
	"os"
	"testing"
	"time"

	"github.com/go-git/go-git/v5/plumbing/transport"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/engine/manifold/resolver/resolvers/internal/repofile"
)

type stubFiles struct {
	url      string
	ref      string
	paths    []string
	deadline time.Duration
	err      error
}

func (s *stubFiles) Read(
	ctx context.Context,
	url string,
	ref string,
	paths []string,
) ([]byte, string, error) {
	s.url, s.ref, s.paths = url, ref, paths
	if at, ok := ctx.Deadline(); ok {
		s.deadline = time.Until(at)
	}
	if s.err != nil {
		return nil, "", s.err
	}
	return []byte("manifest"), paths[0], nil
}

func TestGitFetcher_CanResolve_AnyHost(
	t *testing.T,
) {
	fetcher := NewGit(t.TempDir())

	assert.True(t, fetcher.CanResolve("github.com/user/repo"))
	assert.True(t, fetcher.CanResolve("unknown.example.com/user/repo"))
}

func TestGitFetcher_Fetch_AsksForTheFilesAtTheRef(
	t *testing.T,
) {
	files := &stubFiles{}

	content, path, err := (&gitFetcher{files: files}).Fetch(
		context.Background(), "example.org/user/repo@v1.0.0", []string{"ARROW.md", "arrow.yaml"}, time.Hour,
	)

	require.NoError(t, err)
	assert.Equal(t, "manifest", string(content))
	assert.Equal(t, "ARROW.md", path)
	assert.Equal(t, "https://example.org/user/repo", files.url)
	assert.Equal(t, "v1.0.0", files.ref)
	assert.Equal(t, []string{"ARROW.md", "arrow.yaml"}, files.paths)
	assert.Positive(t, files.deadline)
	assert.LessOrEqual(t, files.deadline, time.Hour)
}

func TestGitFetcher_Fetch_Failures(
	t *testing.T,
) {
	testCases := []struct {
		name    string
		err     error
		want    error
		wantNot error
	}{
		{name: "no file is absence", err: repofile.ErrNoFile, want: ErrNotFound, wantNot: ErrFetchFailed},
		{name: "no repository is absence", err: transport.ErrRepositoryNotFound, want: ErrNotFound, wantNot: ErrFetchFailed},
		{name: "too large says so", err: repofile.ErrTooLarge, want: ErrRepositoryTooLarge, wantNot: ErrNotFound},
		{name: "too large is a failed fetch", err: repofile.ErrTooLarge, want: ErrFetchFailed, wantNot: ErrNotFound},
		{name: "a commit is no tag or branch", err: repofile.ErrNoRef, want: ErrFetchFailed, wantNot: ErrNotFound},
		{name: "anything else", err: errors.New("connection refused"), want: ErrFetchFailed, wantNot: ErrNotFound},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(
			t *testing.T,
		) {
			_, _, err := (&gitFetcher{files: &stubFiles{err: tc.err}}).Fetch(
				context.Background(), "example.org/user/repo", []string{"ARROW.md"}, time.Hour,
			)

			require.ErrorIs(t, err, tc.want)
			require.ErrorIs(t, err, tc.err)
			assert.NotErrorIs(t, err, tc.wantNot)
		})
	}
}

func TestGitFetcher_Fetch_NobodyThere_LeavesNothingBehind(
	t *testing.T,
) {
	folder := t.TempDir()

	_, _, err := NewGit(folder).Fetch(
		context.Background(), domain.Namespace("127.0.0.1:1/user/repo"), []string{"ARROW.md"}, time.Hour,
	)

	require.ErrorIs(t, err, ErrFetchFailed)
	left, err := os.ReadDir(folder)
	require.NoError(t, err)
	assert.Empty(t, left)
}
