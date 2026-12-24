package published_test

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/engine/manifold/internal/published"
	"github.com/rabbytesoftware/quiver.core/internal/engine/manifold/models"
	"github.com/rabbytesoftware/quiver.core/internal/engine/manifold/versioning"
)

type stubSnapshots struct {
	snap domain.RefSnapshot
	err  error
}

func (s *stubSnapshots) Snapshot(
	_ context.Context,
	_ domain.Namespace,
) (domain.RefSnapshot, error) {
	return s.snap, s.err
}

func (s *stubSnapshots) FreshSnapshot(
	_ context.Context,
	_ domain.Namespace,
) (domain.RefSnapshot, error) {
	return s.snap, s.err
}

func TestPublished(
	t *testing.T,
) {
	snap := domain.RefSnapshot{
		Tags:     map[string]string{"v1.0.0": "c100", "v2.0.0": "c200", "v3.0.0-rc1": "c3rc"},
		Branches: map[string]string{"main": "cmain"},
		Head:     "main",
	}
	boom := errors.New("ls-remote failed")

	testCases := []struct {
		name       string
		snap       domain.RefSnapshot
		snapErr    error
		wantStable string
		stableErr  error
		wantBranch string
		wantHash   string
		branchErr  error
	}{
		{name: "tagged repository", snap: snap, wantStable: "v2.0.0", wantBranch: "main", wantHash: "cmain"},
		{
			name:       "no stable release",
			snap:       domain.RefSnapshot{Tags: map[string]string{"v3.0.0-rc1": "c3rc"}, Branches: map[string]string{"main": "cmain"}, Head: "main"},
			stableErr:  models.ErrNoLatestStable,
			wantBranch: "main",
			wantHash:   "cmain",
		},
		{
			name:       "no head branch",
			snap:       domain.RefSnapshot{Tags: map[string]string{"v1.0.0": "c100"}},
			wantStable: "v1.0.0",
			branchErr:  versioning.ErrUnknownSelector,
		},
		{name: "unreachable remote", snapErr: boom, stableErr: boom, branchErr: boom},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			answers := published.New(&stubSnapshots{snap: tc.snap, err: tc.snapErr})
			ns := domain.Namespace("github.com/acme/tool")

			stable, err := answers.LatestStable(context.Background(), ns)
			if tc.stableErr != nil {
				require.ErrorIs(t, err, tc.stableErr)
			} else {
				require.NoError(t, err)
				assert.Equal(t, tc.wantStable, stable)
			}

			branch, hash, err := answers.DefaultBranch(context.Background(), ns)
			if tc.branchErr != nil {
				require.ErrorIs(t, err, tc.branchErr)
			} else {
				require.NoError(t, err)
				assert.Equal(t, tc.wantBranch, branch)
				assert.Equal(t, tc.wantHash, hash)
			}
		})
	}
}
